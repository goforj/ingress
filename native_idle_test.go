//go:build !pooled && (linux || darwin)

package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

var capacityBursts = flag.Bool("capacity-origin-bursts", false, "run three bounded native origin bursts per idle limit")
var capacityBurstOrder = flag.String("capacity-burst-order", "128,256,512", "up to three idle limits chosen from 128,256,512")
var capacityIdleRoutes = flag.Int("capacity-idle-routes", 0, "opt-in many-route idle footprint diagnostic")

type originBurst struct {
	entered atomic.Int32
	ready   chan struct{}
	release chan struct{}
}

type originBurstResult struct {
	IdleLimit   int   `json:"idle_limit"`
	Round       int   `json:"round"`
	Connections int64 `json:"origin_connections"`
	P99         int   `json:"p99_us"`
}

// originBurstLimits bounds the finite comparison before opening local sockets.
func originBurstLimits(clients int, raw string) ([]int, error) {
	if clients < 1 || clients > 512 {
		return nil, errors.New("use 1 to 512 clients")
	}
	order := strings.Split(raw, ",")
	if len(order) > 3 {
		return nil, errors.New("compare at most three idle limits per run")
	}
	var limits []int
	for _, text := range order {
		limit, err := strconv.Atoi(text)
		if err != nil || (limit != 128 && limit != 256 && limit != 512) {
			return nil, errors.New("choose idle limits from 128,256,512")
		}
		limits = append(limits, limit)
	}
	return limits, nil
}

// originFootprintLimits bounds the complete multi-route diagnostic without overflowing size arithmetic.
func originFootprintLimits(routes, clients int, raw string) ([]int, error) {
	limits, err := originBurstLimits(clients, raw)
	if err != nil {
		return nil, err
	}
	if routes < 1 || routes > capacityOriginBudget/(len(limits)*clients) {
		return nil, errors.New("keep the complete diagnostic within 4096 origin connections")
	}
	return limits, nil
}

// writeOriginReport keeps source and platform metadata beside finite diagnostic results.
func writeOriginReport(t *testing.T, name string, results any) {
	t.Helper()
	if *capacityOutput == "" || t.Failed() {
		return
	}
	commit, dirty := capacitySource()
	result := struct {
		Commit  string `json:"commit"`
		Dirty   *bool  `json:"dirty"`
		Go      string `json:"go"`
		OS      string `json:"os"`
		Arch    string `json:"arch"`
		Clients int    `json:"clients"`
		Results any    `json:"results"`
	}{commit, dirty, runtime.Version(), runtime.GOOS, runtime.GOARCH, *capacityClients, results}
	data, err := json.MarshalIndent(result, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(*capacityOutput, name), append(data, '\n'), 0600); err != nil {
		t.Fatal(err)
	}
}

// originBurstFDs checks capacity without changing the workstation's descriptor limits.
func originBurstFDs(t *testing.T, clients int) bool {
	t.Helper()
	var limit unix.Rlimit
	if err := unix.Getrlimit(unix.RLIMIT_NOFILE, &limit); err != nil {
		t.Fatal(err)
	}
	return limit.Cur >= uint64(4*clients+128)
}

// runOriginBursts forces simultaneous origin requests, then verifies reuse and route cleanup.
func runOriginBursts(t *testing.T, clients, idleLimit int) []originBurstResult {
	t.Helper()
	body := strings.Repeat("x", 1024)
	var accepts, open atomic.Int64
	var wave atomic.Pointer[originBurst]
	origin := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		phase := wave.Load()
		if phase.entered.Add(1) == int32(clients) {
			close(phase.ready)
		}
		select {
		case <-phase.release:
		case <-r.Context().Done():
			return
		}
		io.WriteString(w, body)
	}))
	origin.Config.ConnState = func(_ net.Conn, state http.ConnState) {
		if state == http.StateNew {
			accepts.Add(1)
			open.Add(1)
		} else if state == http.StateClosed {
			open.Add(-1)
		}
	}
	origin.Start()
	t.Cleanup(origin.Close)
	e := new(edge)
	if err := e.publish([]route{{Project: "app", Domain: "example.com", Upstream: "origin:7000"}}); err != nil {
		t.Fatal(err)
	}
	p := e.current.Load().hosts["example.com"]
	transport := p.Transport.(*http.Transport)
	transport.DialContext = func(ctx context.Context, network, _ string) (net.Conn, error) {
		return new(net.Dialer).DialContext(ctx, network, origin.Listener.Addr().String())
	}
	if idleLimit > 0 {
		transport.MaxIdleConns = idleLimit
		transport.MaxIdleConnsPerHost = idleLimit
	}
	idleLimit = transport.MaxIdleConnsPerHost
	t.Cleanup(transport.CloseIdleConnections)
	front := httptest.NewTLSServer(e)
	t.Cleanup(front.Close)
	client := front.Client()
	client.Timeout = 5 * time.Second
	driver := client.Transport.(*http.Transport)
	driver.MaxIdleConns = clients
	driver.MaxIdleConnsPerHost = clients
	driver.TLSClientConfig.ServerName = "example.com"
	t.Cleanup(driver.CloseIdleConnections)
	var results []originBurstResult
	for round := range 3 {
		phase := &originBurst{ready: make(chan struct{}), release: make(chan struct{})}
		wave.Store(phase)
		var workers sync.WaitGroup
		var latency capacityHistogram
		for range clients {
			workers.Go(func() {
				start := time.Now()
				req, _ := http.NewRequest("GET", front.URL, nil)
				req.Host = "example.com"
				resp, err := client.Do(req)
				if err != nil {
					t.Error(err)
					return
				}
				payload, err := io.ReadAll(resp.Body)
				resp.Body.Close()
				if err != nil || resp.StatusCode != 200 || string(payload) != body {
					t.Errorf("invalid reply: status=%d bytes=%d error=%v", resp.StatusCode, len(payload), err)
				}
				latency.record(time.Since(start))
			})
		}
		select {
		case <-phase.ready:
		case <-time.After(5 * time.Second):
			t.Error("burst did not reach origin")
		}
		close(phase.release)
		workers.Wait()
		result := originBurstResult{idleLimit, round + 1, accepts.Load(), latency.p99(uint64(clients))}
		results = append(results, result)
		t.Logf("idle=%d round=%d origin connections=%d p99=%d us", result.IdleLimit, result.Round, result.Connections, result.P99)
	}
	if err := e.publish([]route{}); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(time.Second)
	for open.Load() != 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if open.Load() != 0 {
		t.Fatal("retiring a route retained idle origin connections", open.Load())
	}
	return results
}

// TestNativeOriginBursts reproduces cache comparisons with a fixed, finite request budget.
func TestNativeOriginBursts(t *testing.T) {
	if !*capacityBursts {
		t.Skip("set -capacity-origin-bursts for the finite native comparison")
	}
	limits, err := originBurstLimits(*capacityClients, *capacityBurstOrder)
	if err != nil {
		t.Fatal(err)
	}
	if !originBurstFDs(t, *capacityClients) {
		t.Fatal("need four descriptors per client plus 128 spare")
	}
	if *capacityOutput != "" {
		if err := (capacityOptions{Output: *capacityOutput, Clients: *capacityClients, Duration: time.Millisecond, Procs: 2}).prepare(); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("INGRESS_ENGINE", "go")
	t.Setenv("INGRESS_ACME_DIRECTORY", defaultIssuer)
	var results []originBurstResult
	for _, limit := range limits {
		t.Run(strconv.Itoa(limit), func(t *testing.T) { results = append(results, runOriginBursts(t, *capacityClients, limit)...) })
	}
	writeOriginReport(t, "bursts.json", results)
}

// TestNativeOriginLimits rejects unbounded or malformed finite comparison inputs.
func TestNativeOriginLimits(t *testing.T) {
	for _, raw := range []string{"", "0", "1024", "128,nope", "128,256,512,128"} {
		if _, err := originBurstLimits(4, raw); err == nil {
			t.Fatal("invalid order accepted", raw)
		}
	}
	for _, clients := range []int{0, 513} {
		if _, err := originBurstLimits(clients, "128"); err == nil {
			t.Fatal("invalid clients accepted", clients)
		}
	}
	limits, err := originBurstLimits(512, "512,256,128")
	if err != nil || !slices.Equal(limits, []int{512, 256, 128}) {
		t.Fatal(limits, err)
	}
	for _, routes := range []int{-1, 0, 5, int(^uint(0) >> 1)} {
		if _, err := originFootprintLimits(routes, 512, "128,512"); err == nil {
			t.Fatal("unbounded footprint accepted", routes)
		}
	}
	if _, err := originFootprintLimits(1, 0, "128"); err == nil {
		t.Fatal("invalid footprint clients accepted")
	}
	if limits, err := originFootprintLimits(4, 512, "128,512"); err != nil || !slices.Equal(limits, []int{128, 512}) {
		t.Fatal(limits, err)
	}
}

// TestNativeIdleFootprint bounds cumulative socket and Go memory measurements across independent routes.
func TestNativeIdleFootprint(t *testing.T) {
	routeCount, clients := *capacityIdleRoutes, *capacityClients
	if routeCount == 0 {
		t.Skip("set -capacity-idle-routes for cumulative native cache measurements")
	}
	limits, err := originFootprintLimits(routeCount, clients, *capacityBurstOrder)
	if err != nil {
		t.Fatal(err)
	}
	var fdLimit unix.Rlimit
	if err := unix.Getrlimit(unix.RLIMIT_NOFILE, &fdLimit); err != nil {
		t.Fatal(err)
	}
	if fdLimit.Cur < uint64(2*routeCount*clients+128) {
		t.Fatal("insufficient descriptors for both loopback endpoints")
	}
	t.Setenv("INGRESS_ENGINE", "go")
	t.Setenv("INGRESS_ACME_DIRECTORY", defaultIssuer)
	if *capacityOutput != "" {
		if err := (capacityOptions{Output: *capacityOutput, Clients: clients, Duration: time.Millisecond, Procs: 2}).prepare(); err != nil {
			t.Fatal(err)
		}
	}
	type footprint struct {
		Routes     int   `json:"routes"`
		IdleLimit  int   `json:"idle_limit"`
		Origins    int64 `json:"open_origins"`
		HeapDelta  int64 `json:"heap_delta"`
		StackDelta int64 `json:"stack_delta"`
	}
	var results []footprint
	for _, limit := range limits {
		t.Run(strconv.Itoa(limit), func(t *testing.T) {
			var open atomic.Int64
			var phase atomic.Pointer[originBurst]
			origin := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				wave := phase.Load()
				if wave.entered.Add(1) == int32(clients) {
					close(wave.ready)
				}
				select {
				case <-wave.release:
				case <-r.Context().Done():
					return
				}
				io.WriteString(w, "ok")
			}))
			origin.Config.ConnState = func(_ net.Conn, state http.ConnState) {
				if state == http.StateNew {
					open.Add(1)
				} else if state == http.StateClosed {
					open.Add(-1)
				}
			}
			origin.Start()
			t.Cleanup(origin.Close)
			var routes []route
			for i := range routeCount {
				name := "app" + strconv.Itoa(i)
				routes = append(routes, route{Project: name, Domain: name + ".example.com", Upstream: name + ":7000"})
			}
			e := new(edge)
			if err := e.publish(routes); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { e.publish([]route{}) })
			runtime.GC()
			runtime.GC()
			var before, after runtime.MemStats
			runtime.ReadMemStats(&before)
			for _, r := range routes {
				transport := e.current.Load().hosts[r.Domain].Transport.(*http.Transport)
				transport.MaxIdleConns, transport.MaxIdleConnsPerHost = limit, limit
				transport.DialContext = func(ctx context.Context, network, _ string) (net.Conn, error) {
					return new(net.Dialer).DialContext(ctx, network, origin.Listener.Addr().String())
				}
				wave := &originBurst{ready: make(chan struct{}), release: make(chan struct{})}
				phase.Store(wave)
				var workers sync.WaitGroup
				for range clients {
					workers.Go(func() {
						ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
						defer cancel()
						req, _ := http.NewRequestWithContext(ctx, "GET", "http://"+r.Upstream, nil)
						resp, err := transport.RoundTrip(req)
						if err != nil {
							t.Error(err)
							return
						}
						data, err := io.ReadAll(resp.Body)
						resp.Body.Close()
						if err != nil || string(data) != "ok" {
							t.Error("invalid footprint response", string(data), err)
						}
					})
				}
				select {
				case <-wave.ready:
				case <-time.After(5 * time.Second):
					t.Error("footprint wave did not reach origin")
				}
				close(wave.release)
				workers.Wait()
			}
			time.Sleep(100 * time.Millisecond)
			runtime.GC()
			runtime.GC()
			runtime.ReadMemStats(&after)
			want := int64(min(limit, clients) * routeCount)
			if open.Load() != want {
				t.Fatalf("retained %d origins, want %d", open.Load(), want)
			}
			results = append(results, footprint{routeCount, limit, open.Load(), int64(after.HeapAlloc) - int64(before.HeapAlloc), int64(after.StackInuse) - int64(before.StackInuse)})
			t.Logf("%d routes, idle=%d: %d open origins; whole loopback process heap delta %.2f MiB, stack delta %.2f MiB", routeCount, limit, open.Load(), float64(int64(after.HeapAlloc)-int64(before.HeapAlloc))/(1<<20), float64(int64(after.StackInuse)-int64(before.StackInuse))/(1<<20))
			if err := e.publish([]route{}); err != nil {
				t.Fatal(err)
			}
			deadline := time.Now().Add(time.Second)
			for open.Load() != 0 && time.Now().Before(deadline) {
				time.Sleep(time.Millisecond)
			}
			if open.Load() != 0 {
				t.Fatal("retired routes retained origins", open.Load())
			}
		})
	}
	writeOriginReport(t, "footprint.json", results)
}
