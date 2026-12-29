// Package main checks two generated Apps through an isolated GoForj Ingress.
package main

import (
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptrace"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

var reads = strings.Repeat("r", 1024)
var writes = strings.Repeat("w", 1024)

type stage struct {
	name    string
	seconds int
	rates   [3]int
}

type lane struct {
	name    string
	url     string
	fast    bool
	limit   chan struct{}
	clients [2]*http.Client
}

type sample struct {
	stage, stream, second int
	outcome, detail       string
	elapsed, late         int
	h2, post              bool
	retries               int
}

type stats struct {
	Name            string         `json:"phase"`
	Lane            string         `json:"stream"`
	Second          int            `json:"second"`
	Counts          map[string]int `json:"counts"`
	Details         map[string]int `json:"details,omitempty"`
	Offered         int            `json:"offered"`
	H2              int            `json:"http2"`
	Post            int            `json:"post"`
	Retries         int            `json:"retries"`
	Latency         []int          `json:"us"`
	Lateness        []int          `json:"dispatch_us"`
	latencies, late []int
}

// parsePlan bounds the work and keeps the three fixed destinations independent.
func parsePlan(s string) ([]stage, error) {
	var plan []stage
	seen := make(map[string]bool)
	total := 0
	for _, spec := range strings.Split(s, ",") {
		f := strings.Split(spec, ":")
		if len(f) != 5 || f[0] == "" || seen[f[0]] {
			return nil, errors.New("expected phase:seconds:shop:ledger:slow")
		}
		seen[f[0]] = true
		p := stage{name: f[0]}
		for i, dst := range []*int{&p.seconds, &p.rates[0], &p.rates[1], &p.rates[2]} {
			n, err := strconv.Atoi(f[i+1])
			if err != nil || n < 0 || n > 60000 {
				return nil, fmt.Errorf("invalid plan field %q", f[i+1])
			}
			*dst = n
		}
		rate := p.rates[0] + p.rates[1] + p.rates[2]
		if p.seconds < 1 || p.seconds > 600 || rate == 0 || rate > 60000 || p.rates[2] > 5000 {
			return nil, fmt.Errorf("invalid duration or rate in %s", spec)
		}
		total += rate * p.seconds
		if total > 4000000 {
			return nil, errors.New("limit each run to four million requests")
		}
		plan = append(plan, p)
	}
	return plan, nil
}

// newLane keeps separate connection pools for each protocol and workload.
func newLane(name string, roots *x509.CertPool, burst bool) lane {
	host, path := "shop", "hello"
	connections := [2]int{64, 16}
	inFlight := 4096
	if name == "ledger" {
		host = "ledger"
	}
	if name == "slow" {
		path = "slow"
		connections[0] = 1550
	}
	if burst {
		// Reproduce the first ramp where a full connection pool skipped new arrivals.
		inFlight = 512
		if name == "slow" {
			inFlight = 1800
		}
		connections = [2]int{inFlight, inFlight}
	}
	l := lane{
		name: name, fast: name != "slow",
		url:   "https://" + host + ".lab.test/api/v1/" + path,
		limit: make(chan struct{}, inFlight),
	}
	for i, slots := range connections {
		proto := new(http.Protocols)
		proto.SetHTTP1(i == 0)
		proto.SetHTTP2(i == 1)
		transport := &http.Transport{
			Protocols:          proto,
			TLSClientConfig:    &tls.Config{RootCAs: roots},
			DisableCompression: true,
			MaxConnsPerHost:    slots, MaxIdleConns: slots, MaxIdleConnsPerHost: slots,
			IdleConnTimeout: 30 * time.Second,
		}
		l.clients[i] = &http.Client{
			Transport: transport, Timeout: 3 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		}
	}
	return l
}

// request checks the revision, request identity, payload and negotiated protocol.
func (l *lane) request(s *sample, id string) string {
	method := http.MethodGet
	var payload io.Reader
	body := reads
	if s.post {
		method = http.MethodPost
		body = id + writes[len(id):]
		payload = strings.NewReader(body)
	}
	req, err := http.NewRequest(method, l.url, payload)
	if err != nil {
		return "request"
	}
	req.Header.Set("X-Check", id)
	proto := 1
	if s.h2 {
		proto = 2
	}
	var conns atomic.Int32
	var reused atomic.Bool
	trace := &httptrace.ClientTrace{GotConn: func(info httptrace.GotConnInfo) {
		reused.Store(info.Reused)
		conns.Add(1)
	}}
	resp, err := l.clients[proto-1].Do(req.WithContext(httptrace.WithClientTrace(req.Context(), trace)))
	s.retries = max(int(conns.Load())-1, 0)
	if err != nil {
		s.detail = transportDetail(method, proto, conns.Load(), reused.Load(), err)
		var ne net.Error
		if errors.As(err, &ne) && ne.Timeout() {
			return "timeout"
		}
		return "connection"
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 2048))
	if err != nil {
		s.detail = transportDetail(method, proto, conns.Load(), reused.Load(), err)
		return "read"
	}
	if resp.StatusCode != 200 {
		return "http_" + strconv.Itoa(resp.StatusCode)
	}
	if resp.ProtoMajor != proto {
		return "protocol"
	}
	version, echo, ok := strings.Cut(string(data), "/")
	if !ok || echo != id+"/"+body {
		return "corrupt"
	}
	if l.name == "ledger" && version == "ledger-v1" || l.name != "ledger" && (version == "shop-v1" || version == "shop-v2") {
		return version
	}
	return "wrong_route"
}

// transportDetail groups transport failures without persisting URLs, addresses or response bodies.
func transportDetail(method string, proto int, conns int32, reused bool, err error) string {
	state := "fresh"
	if conns == 0 {
		state = "unassigned"
	} else if reused {
		state = "reused"
	}
	kind := "other"
	var ne net.Error
	switch {
	case errors.As(err, &ne) && ne.Timeout():
		kind = "timeout"
	case errors.Is(err, io.EOF):
		kind = "EOF"
	case errors.Is(err, io.ErrUnexpectedEOF):
		kind = "unexpected EOF"
	case errors.Is(err, syscall.ECONNRESET):
		kind = "connection reset"
	case errors.Is(err, syscall.EPIPE):
		kind = "broken pipe"
	case errors.Is(err, net.ErrClosed):
		kind = "closed"
	}
	return fmt.Sprintf("%s HTTP/%d %s %s", method, proto, state, kind)
}

// run sends requests at scheduled times even when earlier requests are still pending.
func (l *lane) run(plan []stage, index, h2 int, start time.Time, out chan<- sample) {
	var pending sync.WaitGroup
	defer pending.Wait()
	cursor := 0
	for j, p := range plan {
		rate := p.rates[index]
		for sec := 0; sec < p.seconds; sec++ {
			base := start.Add(time.Duration(cursor) * time.Second)
			for k := 0; k < rate; k++ {
				due := base.Add(time.Second * time.Duration(k) / time.Duration(rate))
				if wait := time.Until(due); wait > 0 {
					time.Sleep(wait)
				}
				// A step coprime to 100 interleaves HTTP versions throughout the second.
				s := sample{
					stage: j, stream: index, second: cursor,
					h2: (k*37+cursor)%100 < h2, post: l.fast && (k+cursor)%5 == 0,
				}
				select {
				case l.limit <- struct{}{}:
					pending.Add(1)
					go func(s sample, k int) {
						defer pending.Done()
						s.late = int(time.Since(due).Microseconds())
						s.outcome = l.request(&s, fmt.Sprintf("%d-%d-%d", s.stream, s.second, k))
						s.elapsed = int(time.Since(due).Microseconds())
						<-l.limit
						out <- s
					}(s, k)
				default:
					s.outcome = "skipped"
					out <- s
				}
			}
			cursor++
		}
	}
}

// add keeps scheduling delays separate and excludes unsuccessful responses from latency percentiles.
func (s *stats) add(m sample) {
	if s.Counts == nil {
		s.Counts = make(map[string]int)
	}
	s.Offered++
	s.Counts[m.outcome]++
	if m.detail != "" {
		if s.Details == nil {
			s.Details = make(map[string]int)
		}
		s.Details[m.detail]++
	}
	if m.outcome == "skipped" {
		return
	}
	if m.h2 {
		s.H2++
	}
	if m.post {
		s.Post++
	}
	s.Retries += m.retries
	s.late = append(s.late, m.late)
	if m.outcome == "shop-v1" || m.outcome == "shop-v2" || m.outcome == "ledger-v1" {
		s.latencies = append(s.latencies, m.elapsed)
	}
}

// quantiles reports p50, p95, p99, p99.9 and maximum in microseconds.
func quantiles(values []int) []int {
	if len(values) == 0 {
		return nil
	}
	slices.Sort(values)
	var out []int
	for _, n := range []int{500, 950, 990, 999, 1000} {
		out = append(out, values[(n*len(values)+999)/1000-1])
	}
	return out
}

// report emits per-second evidence alongside exact whole-stage percentiles.
func report(out io.Writer, plan []stage, lanes []lane, samples <-chan sample) error {
	type key struct{ phase, lane, sec int }
	buckets := map[key]*stats{}
	var order []key
	for m := range samples {
		for _, sec := range [2]int{m.second, -1} {
			k := key{m.stage, m.stream, sec}
			if buckets[k] == nil {
				buckets[k] = &stats{Name: plan[m.stage].name, Lane: lanes[m.stream].name, Second: sec}
				order = append(order, k)
			}
			buckets[k].add(m)
		}
	}
	slices.SortFunc(order, func(a, b key) int {
		if a.phase != b.phase {
			return a.phase - b.phase
		}
		if a.sec != b.sec {
			return a.sec - b.sec
		}
		return a.lane - b.lane
	})
	enc := json.NewEncoder(out)
	for _, k := range order {
		s := buckets[k]
		s.Latency = quantiles(s.latencies)
		s.Lateness = quantiles(s.late)
		if err := enc.Encode(s); err != nil {
			return err
		}
	}
	return nil
}

// main trusts only the test issuer and connects only to the fixture names.
func main() {
	raw := flag.String("plan", "smoke:5:800:200:0", "comma-separated phase:seconds:shop:ledger:slow")
	h2 := flag.Int("h2", 25, "percentage of requests that require HTTP/2")
	burst := flag.Bool("burst", false, "replay the first client's shared connection and request limit")
	flag.Parse()
	plan, err := parsePlan(*raw)
	if err != nil {
		log.Fatal(err)
	}
	if *h2 < 0 || *h2 > 100 {
		log.Fatal("invalid HTTP/2 percentage")
	}
	ca, err := os.ReadFile("/test-ca.pem")
	if err != nil {
		log.Fatal(err)
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(ca) {
		log.Fatal("invalid test CA")
	}
	lanes := []lane{newLane("shop", roots, *burst), newLane("ledger", roots, *burst), newLane("slow", roots, *burst)}
	samples := make(chan sample, 4096)
	start := time.Now().Add(100 * time.Millisecond)
	log.Printf("start %s plan %s h2 %d", start.UTC().Format(time.RFC3339Nano), *raw, *h2)
	var active sync.WaitGroup
	for i := range lanes {
		active.Add(1)
		go func() { defer active.Done(); lanes[i].run(plan, i, *h2, start, samples) }()
	}
	go func() { active.Wait(); close(samples) }()
	if err := report(os.Stdout, plan, lanes, samples); err != nil {
		log.Fatal(err)
	}
}
