package main

import (
	"bytes"
	"context"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"
)

// TestPlan rejects ambiguous or unbounded runs before contacting a fixture.
func TestPlan(t *testing.T) {
	for _, plan := range []string{"", "blank:1:2", ":2:1:2:3", "same:1:1:0:0,same:2:3:0:0", "a:1:x:0:0", "a:1:-1:0:0", "a:0:1:2:3", "a:601:1:0:0", "a:1:0:0:0", "a:1:60001:0:0", "a:1:31000:30000:0", "a:1:0:0:5001", "a:600:10000:0:0", "a:400:10000:0:0,b:1:1:0:0"} {
		if _, err := parsePlan(plan); err == nil {
			t.Errorf("accepted %q", plan)
		}
	}
	got, err := parsePlan("warm:5:800:200:0,deploy:210:3900:1000:100")
	if err != nil || len(got) != 2 || got[1] != (stage{"deploy", 210, [3]int{3900, 1000, 100}}) {
		t.Fatalf("unexpected stages %v, %v", got, err)
	}
}

// TestRequest verifies payload identity, routing, TLS negotiation and failure classification.
func TestRequest(t *testing.T) {
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get("X-Check")
		switch id {
		case "bad":
			io.WriteString(w, "shop-v1/wrong/"+reads)
			return
		case "redirect":
			http.Redirect(w, r, "/unwanted", 302)
			return
		case "busy":
			http.Error(w, "busy", 502)
			return
		case "broken":
			w.Header().Set("Content-Length", "30")
			io.WriteString(w, "short")
			return
		}
		data := reads
		if r.Method == "POST" {
			b, err := io.ReadAll(r.Body)
			if err != nil {
				t.Error(err)
			}
			data = string(b)
		}
		fmt.Fprintf(w, "%s/%s/%s", id, id, data)
	}))
	server.EnableHTTP2 = true
	server.StartTLS()
	defer server.Close()
	roots := x509.NewCertPool()
	roots.AddCert(server.Certificate())
	l := newLane("shop", roots, false)
	l.url = server.URL
	for _, h2 := range []bool{false, true} {
		for _, post := range []bool{false, true} {
			for id, want := range map[string]string{"shop-v1": "shop-v1", "shop-v2": "shop-v2", "ledger-v1": "wrong_route", "bad": "corrupt", "redirect": "http_302", "busy": "http_502", "broken": "read"} {
				s := sample{h2: h2, post: post}
				if got := l.request(&s, id); got != want {
					t.Errorf("HTTP/2=%v POST=%v %s got %s want %s", h2, post, id, got, want)
				}
			}
		}
	}
	ledger := newLane("ledger", roots, false)
	ledger.url = server.URL
	if got := ledger.request(&sample{}, "ledger-v1"); got != "ledger-v1" {
		t.Fatal(got)
	}
	if got := ledger.request(&sample{}, "shop-v1"); got != "wrong_route" {
		t.Fatal(got)
	}
	l.clients[1] = l.clients[0]
	if got := l.request(&sample{h2: true}, "shop-v1"); got != "protocol" {
		t.Fatal(got)
	}
	l.url = "://"
	if got := l.request(&sample{}, "shop-v1"); got != "request" {
		t.Fatal(got)
	}
	l.url = server.URL
	server.Close()
	if got := l.request(&sample{}, "shop-v1"); got != "connection" {
		t.Fatal(got)
	}
}

// TestScheduledSkips counts every arrival even when a client has no room to queue.
func TestScheduledSkips(t *testing.T) {
	l := newLane("slow", nil, true)
	if l.fast || cap(l.limit) != 1800 || cap(newLane("shop", nil, true).limit) != 512 {
		t.Fatal("incorrect burst profile")
	}
	l.limit = make(chan struct{})
	out := make(chan sample, 10)
	l.run([]stage{{"load", 1, [3]int{0, 0, 10}}}, 2, 25, time.Now().Add(-time.Second), out)
	if len(out) != 10 {
		t.Fatal(len(out))
	}
	close(out)
	for s := range out {
		if s.outcome != "skipped" || s.post {
			t.Fatal(s)
		}
	}
}

// TestReport keeps errors visible and excludes them from successful latency.
func TestReport(t *testing.T) {
	if got := quantiles(nil); got != nil {
		t.Fatal(got)
	}
	values := make([]int, 1000)
	for i := range values {
		values[i] = 1000 - i
	}
	if got := quantiles(values); !slices.Equal(got, []int{500, 950, 990, 999, 1000}) {
		t.Fatal(got)
	}
	ch := make(chan sample, 4)
	ch <- sample{outcome: "shop-v1", second: 1, elapsed: 400, late: 7, post: true}
	ch <- sample{outcome: "shop-v2", elapsed: 100, late: 10, h2: true}
	ch <- sample{outcome: "http_502", elapsed: 900, late: 20, retries: 1}
	ch <- sample{outcome: "skipped", post: true}
	close(ch)
	var buf bytes.Buffer
	if err := report(&buf, []stage{{name: "test"}}, []lane{{name: "shop"}}, ch); err != nil {
		t.Fatal(err)
	}
	dec := json.NewDecoder(&buf)
	for _, sec := range []int{-1, 0, 1} {
		var got stats
		if err := dec.Decode(&got); err != nil || got.Second != sec {
			t.Fatalf("second %d: %v %v", sec, got, err)
		}
		if sec == -1 && (got.Offered != 4 || got.H2 != 1 || got.Post != 1 || got.Retries != 1 || got.Counts["skipped"] != 1 || got.Counts["http_502"] != 1 || got.Latency[2] != 400 || got.Lateness[2] != 20) {
			t.Fatal(got)
		}
	}
	if dec.More() {
		t.Fatal("unexpected extra row")
	}
}

// fakeTransport provides a repeatable timeout without relying on a slow network.
type fakeTransport func(*http.Request) (*http.Response, error)

// RoundTrip implements the test transport without changing the scheduling code.
func (f fakeTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

// TestScheduledRequests verifies the workload mix and accounts for queue time.
func TestScheduledRequests(t *testing.T) {
	shop := newLane("shop", nil, false)
	for i, c := range shop.clients {
		c.Transport = fakeTransport(func(r *http.Request) (*http.Response, error) {
			id := r.Header.Get("X-Check")
			body := reads
			if r.Method == http.MethodPost {
				payload, err := io.ReadAll(r.Body)
				if err != nil {
					return nil, err
				}
				body = string(payload)
			}
			return &http.Response{StatusCode: 200, ProtoMajor: i + 1, Body: io.NopCloser(strings.NewReader("shop-v1/" + id + "/" + body))}, nil
		})
	}
	out := make(chan sample, 101)
	plan := []stage{{"load", 1, [3]int{100, 0, 0}}, {"last", 1, [3]int{1, 0, 0}}}
	shop.run(plan, 0, 25, time.Now().Add(-999*time.Millisecond), out)
	close(out)
	var counts [2]stats
	for s := range out {
		if s.elapsed < s.late || s.late < 0 || s.outcome != "shop-v1" || s.stage != s.second {
			t.Fatal(s)
		}
		counts[s.stage].add(s)
	}
	if counts[0].Offered != 100 || counts[0].H2 != 25 || counts[0].Post != 20 || counts[1].Offered != 1 {
		t.Fatal(counts)
	}
	shop.clients[0].Transport = fakeTransport(func(*http.Request) (*http.Response, error) {
		return nil, context.DeadlineExceeded
	})
	if got := shop.request(&sample{}, "timeout"); got != "timeout" {
		t.Fatal(got)
	}
}

// TestIncompleteOutput rejects a broken writer even if the requests succeeded.
func TestIncompleteOutput(t *testing.T) {
	reader, writer := io.Pipe()
	reader.Close()
	defer writer.Close()
	in := make(chan sample, 3)
	in <- sample{stage: 1, stream: 0, outcome: "shop-v1"}
	in <- sample{stage: 0, stream: 1, outcome: "ledger-v1"}
	in <- sample{stage: 0, stream: 0, outcome: "shop-v1"}
	close(in)
	if err := report(writer, []stage{{name: "warm"}, {name: "steady"}}, []lane{{name: "shop"}, {name: "ledger"}}, in); !errors.Is(err, io.ErrClosedPipe) {
		t.Fatal(err)
	}
}

// TestTransportDetail ensures failed requests can be separated from retries at an HTTPS switch.
func TestTransportDetail(t *testing.T) {
	for _, tc := range []struct {
		err  error
		kind string
	}{
		{io.EOF, "EOF"}, {io.ErrUnexpectedEOF, "unexpected EOF"}, {syscall.ECONNRESET, "connection reset"},
		{syscall.EPIPE, "broken pipe"}, {net.ErrClosed, "closed"}, {context.DeadlineExceeded, "timeout"},
		{errors.New("example.test"), "other"},
	} {
		err := fmt.Errorf("request to example.test: %w", tc.err)
		got := transportDetail("POST", 1, 1, true, err)
		if got != "POST HTTP/1 reused "+tc.kind {
			t.Fatal(got)
		}
		var group stats
		for range 2 {
			group.add(sample{outcome: "connection", detail: got})
		}
		if group.Counts["connection"] != 2 || group.Details[got] != 2 {
			t.Fatal(group)
		}
	}
	if got := transportDetail("GET", 2, 0, false, io.EOF); got != "GET HTTP/2 unassigned EOF" {
		t.Fatal(got)
	}
	if got := transportDetail("GET", 1, 1, false, io.EOF); got != "GET HTTP/1 fresh EOF" {
		t.Fatal(got)
	}
}
