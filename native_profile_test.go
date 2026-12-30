package main

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/pprof"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

var capacityOutput = flag.String("capacity-output", "", "empty directory for an opt-in persistent TLS diagnostic")
var capacityClients = flag.Int("capacity-clients", 512, "persistent HTTP/1.1 TLS clients (1 to 2048)")
var capacityDuration = flag.Duration("capacity-duration", 6*time.Second, "profile duration after every client receives a valid response")
var capacityProcs = flag.Int("capacity-procs", 2, "Go processors in the isolated proxy process")
var capacityIdleConns = flag.Int("capacity-idle-conns", 0, "isolate the standard transport with an idle origin limit (0 profiles Ingress)")
var capacityIdleWait = flag.Duration("capacity-idle-wait", 0, "optional idle interval after closing the load clients")

// capacityOriginBudget bounds connection churn on a shared developer workstation.
const capacityOriginBudget = 4096

type capacityOptions struct {
	Output    string
	Clients   int
	Duration  time.Duration
	Procs     int
	IdleConns int
	IdleWait  time.Duration
}

type capacityEndpoint struct {
	Address     string
	Certificate []byte
}

type capacityMemory struct {
	HeapAlloc    uint64 `json:"heap_alloc"`
	HeapInuse    uint64 `json:"heap_inuse"`
	StackInuse   uint64 `json:"stack_inuse"`
	RuntimeBytes uint64 `json:"runtime_bytes"`
}

type capacityOriginStats struct {
	total  atomic.Int64
	open   atomic.Int64
	budget int64
	cancel context.CancelFunc
}

// observe stops churn-heavy diagnostics at an explicit local connection budget.
func (s *capacityOriginStats) observe(_ net.Conn, state http.ConnState) {
	switch state {
	case http.StateNew:
		s.open.Add(1)
		if s.total.Add(1) == s.budget+1 {
			s.cancel()
		}
	case http.StateClosed:
		s.open.Add(-1)
	}
}

type capacityHistogram [500001]atomic.Uint64

// record uses the benchmark driver's microsecond buckets and half-second cap.
func (h *capacityHistogram) record(d time.Duration) {
	h[min(d.Microseconds(), 500000)].Add(1)
}

// p99 returns the nearest-rank latency across all verified round trips.
func (h *capacityHistogram) p99(total uint64) int {
	var count uint64
	for i := range h {
		count += h[i].Load()
		if count*100 >= total*99 {
			return i
		}
	}
	return len(h) - 1
}

// prepare rejects invalid inputs and protects existing results before starting any subprocess.
func (o capacityOptions) prepare() error {
	if o.Output == "" || o.Clients < 1 || o.Clients > 2048 || o.Duration <= 0 || o.Procs < 1 {
		return errors.New("provide capacity-output, 1 to 2048 clients, a positive duration and at least one processor")
	}
	if o.IdleConns < 0 || o.IdleConns > 2048 || o.IdleWait < 0 {
		return errors.New("use 0 to 2048 idle connections and a nonnegative wait")
	}
	if err := os.MkdirAll(o.Output, 0750); err != nil {
		return err
	}
	files, err := os.ReadDir(o.Output)
	if err != nil {
		return err
	}
	if len(files) != 0 {
		return errors.New("capacity-output must be empty")
	}
	return nil
}

// referenceProxy measures the standard transport in isolation when comparing idle limits.
func referenceProxy(t *testing.T, origin string, idleConns int) (string, *tls.Config) {
	t.Helper()
	e := new(edge)
	if err := e.publish([]route{{Project: "app", Domain: "example.com", Upstream: "origin:7000"}}); err != nil {
		t.Fatal(err)
	}
	p := e.current.Load().hosts["example.com"]
	transport := p.Transport.(*http.Transport)
	transport.MaxIdleConns = idleConns
	transport.MaxIdleConnsPerHost = idleConns
	transport.DialContext = func(ctx context.Context, network, _ string) (net.Conn, error) {
		return new(net.Dialer).DialContext(ctx, network, origin)
	}
	t.Cleanup(p.closeIdle)
	s := httptest.NewUnstartedServer(e)
	s.Config.ReadHeaderTimeout = 10 * time.Second
	s.Config.IdleTimeout = time.Minute
	s.StartTLS()
	t.Cleanup(s.Close)
	cfg := s.Client().Transport.(*http.Transport).TLSClientConfig.Clone()
	cfg.ServerName = "example.com"
	return s.Listener.Addr().String(), cfg
}

// variant labels isolated Go transport measurements separately from the production server.
func (o capacityOptions) variant() string {
	if o.IdleConns > 0 {
		return "transport-reference"
	}
	return "ingress"
}

// capacityProxy uses the shipping TLS server unless a test specifically measures idle limits.
func capacityProxy(t *testing.T, origin string, idleConns int) (string, *tls.Config) {
	t.Helper()
	if idleConns != 0 {
		return referenceProxy(t, origin, idleConns)
	}
	e, addr, cfg, _ := testTLSEdge(t)
	publishFixture(t, e, "origin", origin)
	t.Cleanup(e.current.Load().hosts["example.com"].closeIdle)
	return addr, cfg
}

// TestNativeCapacityProfile saves profiles only when explicitly requested by the developer.
func TestNativeCapacityProfile(t *testing.T) {
	if *capacityOutput == "" {
		t.Skip("set -capacity-output to collect local persistent TLS profiles")
	}
	runCapacityProfile(t, capacityOptions{*capacityOutput, *capacityClients, *capacityDuration, *capacityProcs, *capacityIdleConns, *capacityIdleWait})
}

// TestNativeCapacityProxy keeps all profiling instrumentation outside production builds.
func TestNativeCapacityProxy(t *testing.T) {
	output := os.Getenv("INGRESS_CAPACITY_CHILD")
	if output == "" {
		t.Skip("isolated profiling subprocess")
	}
	var options capacityOptions
	if err := json.Unmarshal([]byte(os.Getenv("INGRESS_CAPACITY_OPTIONS")), &options); err != nil {
		t.Fatal(err)
	}
	runtime.GOMAXPROCS(options.Procs)
	runtime.MemProfileRate = 4096
	addr, cfg := capacityProxy(t, os.Getenv("INGRESS_CAPACITY_ORIGIN"), options.IdleConns)
	c, err := tls.Dial("tcp4", addr, cfg)
	if err != nil {
		t.Fatal(err)
	}
	endpoint := capacityEndpoint{addr, c.ConnectionState().PeerCertificates[0].Raw}
	c.Close()
	replies := json.NewEncoder(os.Stdout)
	if err := replies.Encode(endpoint); err != nil {
		t.Fatal(err)
	}
	commands := bufio.NewScanner(os.Stdin)
	for commands.Scan() {
		switch commands.Text() {
		case "start":
			cpu, err := os.Create(filepath.Join(output, "cpu.pprof"))
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				pprof.StopCPUProfile()
				if err := cpu.Close(); err != nil {
					t.Error(err)
				}
			})
			if err := pprof.StartCPUProfile(cpu); err != nil {
				t.Fatal(err)
			}
			if err := replies.Encode(capacityMemory{}); err != nil {
				t.Fatal(err)
			}
		case "heap", "heap-after-load", "heap-after-idle":
			runtime.GC()
			var m runtime.MemStats
			runtime.ReadMemStats(&m)
			heap, err := os.Create(filepath.Join(output, commands.Text()+".pprof"))
			if err != nil {
				t.Fatal(err)
			}
			err = errors.Join(pprof.WriteHeapProfile(heap), heap.Close())
			if err != nil {
				t.Fatal(err)
			}
			if err := replies.Encode(capacityMemory{m.HeapAlloc, m.HeapInuse, m.StackInuse, m.Sys - m.HeapReleased}); err != nil {
				t.Fatal(err)
			}
		case "stop":
			return
		default:
			t.Fatal("unknown profiling command")
		}
	}
	if err := commands.Err(); err != nil {
		t.Fatal(err)
	}
}

// runCapacityProfile separates the proxy from both the load driver and the origin.
func runCapacityProfile(t *testing.T, options capacityOptions) {
	t.Helper()
	if err := options.prepare(); err != nil {
		t.Fatal(err)
	}
	body := strings.Repeat("x", 1024)
	ctx, cancel := context.WithTimeout(t.Context(), options.Duration+options.IdleWait+45*time.Second)
	t.Cleanup(cancel)
	origins := &capacityOriginStats{budget: capacityOriginBudget, cancel: func() {
		t.Logf("stopping after %d origin connections to protect local ports", capacityOriginBudget)
		cancel()
	}}
	origin := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, body) }))
	origin.Config.ConnState = origins.observe
	origin.Start()
	t.Cleanup(origin.Close)
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(ctx, binary, "-test.run=^TestNativeCapacityProxy$", "-test.timeout=0")
	encoded, err := json.Marshal(options)
	if err != nil {
		t.Fatal(err)
	}
	cmd.Env = append(os.Environ(), "INGRESS_ACME_DIRECTORY="+defaultIssuer, "INGRESS_CAPACITY_CHILD="+options.Output, "INGRESS_CAPACITY_OPTIONS="+string(encoded), "INGRESS_CAPACITY_ORIGIN="+origin.Listener.Addr().String())
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	input, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	output, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		input.Close()
		if cmd.ProcessState == nil {
			cmd.Process.Kill()
			cmd.Wait()
		}
	})
	replies := json.NewDecoder(output)
	var endpoint capacityEndpoint
	if err := replies.Decode(&endpoint); err != nil {
		t.Fatal("proxy startup:", err)
	}
	certificate, err := x509.ParseCertificate(endpoint.Certificate)
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	roots.AddCert(certificate)
	cfg := &tls.Config{RootCAs: roots, ServerName: "example.com", MinVersion: tls.VersionTLS13, MaxVersion: tls.VersionTLS13, NextProtos: []string{"http/1.1"}}
	var ready, workers sync.WaitGroup
	var stopped atomic.Bool
	var verified, failures atomic.Uint64
	var latency capacityHistogram
	firstError := make(chan error, 1)
	gate := make(chan struct{}, 32)
	ready.Add(options.Clients)
	for range options.Clients {
		workers.Go(func() {
			first := true
			defer func() {
				if first {
					ready.Done()
				}
			}()
			fail := func(err error) {
				failures.Add(1)
				select {
				case firstError <- err:
				default:
				}
			}
			select {
			case gate <- struct{}{}:
			case <-ctx.Done():
				fail(ctx.Err())
				return
			}
			c, err := tls.DialWithDialer(&net.Dialer{Timeout: 10 * time.Second}, "tcp4", endpoint.Address, cfg)
			<-gate
			if err != nil {
				fail(err)
				return
			}
			defer c.Close()
			r := bufio.NewReader(c)
			for !stopped.Load() {
				started := time.Now()
				c.SetDeadline(started.Add(5 * time.Second))
				if _, err := io.WriteString(c, "GET / HTTP/1.1\r\nHost: example.com\r\n\r\n"); err != nil {
					fail(err)
					return
				}
				response, err := http.ReadResponse(r, nil)
				if err != nil {
					fail(err)
					return
				}
				payload, err := io.ReadAll(response.Body)
				response.Body.Close()
				if err != nil || response.StatusCode != 200 || string(payload) != body {
					fail(fmt.Errorf("invalid response: status=%d bytes=%d error=%v", response.StatusCode, len(payload), err))
					return
				}
				latency.record(time.Since(started))
				verified.Add(1)
				if first {
					first = false
					ready.Done()
				}
			}
		})
	}
	stop := func() { stopped.Store(true); workers.Wait() }
	t.Cleanup(stop)
	ready.Wait()
	if failures.Load() != 0 {
		t.Fatal("warmup failed:", <-firstError)
	}
	if _, err := io.WriteString(input, "start\n"); err != nil {
		t.Fatal(err)
	}
	var memory capacityMemory
	if err := replies.Decode(&memory); err != nil {
		t.Fatal(err)
	}
	timer := time.NewTimer(options.Duration)
	defer timer.Stop()
	select {
	case <-timer.C:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	if _, err := io.WriteString(input, "heap\n"); err != nil {
		t.Fatal(err)
	}
	if err := replies.Decode(&memory); err != nil {
		t.Fatal(err)
	}
	stop()
	time.Sleep(100 * time.Millisecond)
	if _, err := io.WriteString(input, "heap-after-load\n"); err != nil {
		t.Fatal(err)
	}
	var afterLoad capacityMemory
	if err := replies.Decode(&afterLoad); err != nil {
		t.Fatal(err)
	}
	openAfterLoad := origins.open.Load()
	var afterIdle *capacityMemory
	var openAfterIdle *int64
	if options.IdleWait > 0 {
		idle := time.NewTimer(options.IdleWait)
		defer idle.Stop()
		select {
		case <-idle.C:
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
		if _, err := io.WriteString(input, "heap-after-idle\n"); err != nil {
			t.Fatal(err)
		}
		afterIdle = new(capacityMemory)
		if err := replies.Decode(afterIdle); err != nil {
			t.Fatal(err)
		}
		open := origins.open.Load()
		openAfterIdle = &open
	}
	if _, err := io.WriteString(input, "stop\n"); err != nil {
		t.Fatal(err)
	}
	input.Close()
	if err := cmd.Wait(); err != nil {
		t.Fatal(err, stderr.String())
	}
	if failures.Load() != 0 {
		t.Fatal("verification failed:", <-firstError)
	}
	result := struct {
		capacityMemory
		Variant             string          `json:"variant"`
		Go                  string          `json:"go"`
		OS                  string          `json:"os"`
		Arch                string          `json:"arch"`
		Clients             int             `json:"clients"`
		Processors          int             `json:"processors"`
		Duration            string          `json:"duration"`
		Verified            uint64          `json:"verified"`
		Errors              uint64          `json:"errors"`
		Commit              string          `json:"commit"`
		Dirty               *bool           `json:"dirty"`
		P99                 int             `json:"p99_us"`
		OriginConnections   int64           `json:"origin_connections"`
		OriginIdleOverride  int             `json:"origin_idle_override"`
		OriginOpenAfterLoad int64           `json:"origin_open_after_load"`
		OriginOpenAfterIdle *int64          `json:"origin_open_after_idle,omitempty"`
		AfterLoad           capacityMemory  `json:"after_load"`
		AfterIdle           *capacityMemory `json:"after_idle,omitempty"`
		CPUUser             int64           `json:"cpu_user_ns"`
		CPUSystem           int64           `json:"cpu_system_ns"`
	}{
		capacityMemory:      memory,
		Variant:             options.variant(),
		Go:                  runtime.Version(),
		OS:                  runtime.GOOS,
		Arch:                runtime.GOARCH,
		Clients:             options.Clients,
		Processors:          options.Procs,
		Duration:            options.Duration.String(),
		Verified:            verified.Load(),
		Errors:              failures.Load(),
		P99:                 latency.p99(verified.Load()),
		OriginConnections:   origins.total.Load(),
		OriginIdleOverride:  options.IdleConns,
		OriginOpenAfterLoad: openAfterLoad,
		OriginOpenAfterIdle: openAfterIdle,
		AfterLoad:           afterLoad,
		AfterIdle:           afterIdle,
		CPUUser:             cmd.ProcessState.UserTime().Nanoseconds(),
		CPUSystem:           cmd.ProcessState.SystemTime().Nanoseconds(),
	}
	result.Commit, result.Dirty = capacitySource()
	data, err := json.MarshalIndent(result, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(options.Output, "result.json"), append(data, '\n'), 0600); err != nil {
		t.Fatal(err)
	}
	t.Logf("%s: %d persistent TLS clients, %d verified replies, heap %.2f MiB, stacks %.2f MiB", options.variant(), options.Clients, verified.Load(), float64(memory.HeapAlloc)/(1<<20), float64(memory.StackInuse)/(1<<20))
}

// capacitySource records unavailable Git metadata explicitly when testing a source archive.
func capacitySource() (string, *bool) {
	commit, err := exec.Command("git", "rev-parse", "HEAD").Output()
	if err != nil {
		return "unknown", nil
	}
	status, err := exec.Command("git", "status", "--porcelain").Output()
	if err != nil {
		return strings.TrimSpace(string(commit)), nil
	}
	dirty := len(status) != 0
	return strings.TrimSpace(string(commit)), &dirty
}

// TestNativeCapacityProfileSmoke verifies isolated collection with two clients in ordinary module checks.
func TestNativeCapacityProfileSmoke(t *testing.T) {
	output := t.TempDir()
	runCapacityProfile(t, capacityOptions{output, 2, 25 * time.Millisecond, 2, 0, time.Millisecond})
	for _, name := range []string{"cpu.pprof", "heap.pprof", "heap-after-load.pprof", "heap-after-idle.pprof"} {
		f, err := os.Open(filepath.Join(output, name))
		if err != nil {
			t.Fatal(err)
		}
		profile, err := gzip.NewReader(f)
		if err != nil {
			f.Close()
			t.Fatal(err)
		}
		n, err := io.Copy(io.Discard, profile)
		err = errors.Join(err, profile.Close(), f.Close())
		if err != nil || n == 0 {
			t.Fatal("invalid profile", name, n, err)
		}
	}
	data, err := os.ReadFile(filepath.Join(output, "result.json"))
	if err != nil {
		t.Fatal(err)
	}
	var result struct {
		capacityMemory
		Variant   string          `json:"variant"`
		Clients   int             `json:"clients"`
		Verified  uint64          `json:"verified"`
		Errors    uint64          `json:"errors"`
		P99       int             `json:"p99_us"`
		AfterLoad capacityMemory  `json:"after_load"`
		AfterIdle *capacityMemory `json:"after_idle"`
		Origins   int64           `json:"origin_connections"`
		Open      int64           `json:"origin_open_after_load"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		t.Fatal(err)
	}
	if result.Variant != "ingress" || result.Clients != 2 || result.Verified < 2 || result.Errors != 0 || result.HeapAlloc == 0 || result.StackInuse == 0 || result.RuntimeBytes < result.HeapInuse || result.P99 <= 0 || result.P99 > 500000 {
		t.Fatal(string(data))
	}
	if result.AfterLoad.HeapAlloc == 0 || result.AfterIdle == nil || result.AfterIdle.HeapAlloc == 0 || result.Origins < 1 || result.Open < 0 || result.Open > result.Origins {
		t.Fatal("invalid idle snapshot", string(data))
	}
}

// TestNativeCapacityOriginBudget bounds diagnostics without opening thousands of real sockets.
func TestNativeCapacityOriginBudget(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	stats := capacityOriginStats{budget: 2, cancel: cancel}
	stats.observe(nil, http.StateNew)
	stats.observe(nil, http.StateActive)
	stats.observe(nil, http.StateIdle)
	stats.observe(nil, http.StateNew)
	if ctx.Err() != nil || stats.open.Load() != 2 || stats.total.Load() != 2 {
		t.Fatal("stopped below the origin budget")
	}
	stats.observe(nil, http.StateNew)
	if ctx.Err() == nil || stats.open.Load() != 3 || stats.total.Load() != 3 {
		t.Fatal("origin budget not enforced")
	}
	for range 3 {
		stats.observe(nil, http.StateClosed)
	}
	if stats.open.Load() != 0 || stats.total.Load() != 3 {
		t.Fatal("origin accounting changed on closure")
	}
}

// TestNativeCapacityLatency checks nearest-rank selection and the driver's overflow bucket.
func TestNativeCapacityLatency(t *testing.T) {
	var latency capacityHistogram
	if got := latency.p99(0); got != 0 {
		t.Fatal("empty histogram", got)
	}
	for range 99 {
		latency.record(10 * time.Microsecond)
	}
	latency.record(20 * time.Microsecond)
	if got := latency.p99(100); got != 10 {
		t.Fatal("nearest rank", got)
	}
	latency.record(time.Second)
	if got := latency.p99(101); got != 20 {
		t.Fatal("rounded rank", got)
	}
	if latency[500000].Load() != 1 {
		t.Fatal("overflow bucket")
	}
}

// TestNativeCapacityOptions rejects accidental overwrites and invalid load sizes before collection.
func TestNativeCapacityOptions(t *testing.T) {
	valid := capacityOptions{t.TempDir(), 2, time.Millisecond, 2, 0, 0}
	for _, options := range []capacityOptions{
		{"", 2, time.Millisecond, 2, 0, 0},
		{valid.Output, 0, time.Millisecond, 2, 0, 0},
		{valid.Output, 2049, time.Millisecond, 2, 0, 0},
		{valid.Output, 2, 0, 2, 0, 0},
		{valid.Output, 2, time.Millisecond, 0, 0, 0},
		{valid.Output, 2, time.Millisecond, 2, -1, 0},
		{valid.Output, 2, time.Millisecond, 2, 2049, 0},
		{valid.Output, 2, time.Millisecond, 2, 0, -1},
	} {
		if err := options.prepare(); err == nil {
			t.Fatal("invalid options accepted", options)
		}
	}
	if err := valid.prepare(); err != nil {
		t.Fatal(err)
	}
	withIdle := valid
	withIdle.IdleConns = 128
	if err := withIdle.prepare(); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(valid.Output, "existing")
	if err := os.WriteFile(path, []byte("preserve"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := valid.prepare(); err == nil {
		t.Fatal("accepted existing results")
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "preserve" {
		t.Fatal(string(data), err)
	}
	valid.Output = path
	if err := valid.prepare(); err == nil {
		t.Fatal("accepted an output file")
	}
}
