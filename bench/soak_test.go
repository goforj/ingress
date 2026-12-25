package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// TestSoakMinute measures successes and failures separately so a retry cannot hide a reset.
func TestSoakMinute(t *testing.T) {
	samples := make(chan soakSample, 105)
	for i := 100; i > 0; i-- {
		samples <- soakSample{mode: "api", latency: time.Duration(i) * time.Microsecond}
	}
	samples <- soakSample{mode: "api", err: errors.New("first reset")}
	samples <- soakSample{mode: "api", err: errors.New("second reset")}
	samples <- soakSample{mode: "udp", err: errors.New("timeout")}
	samples <- soakSample{mode: "events", latency: 605 * time.Millisecond}
	close(samples)
	result := soakMinute(samples, nil)
	if len(result) != 3 {
		t.Fatalf("unexpected modes: %v", result)
	}
	api := result["api"]
	if api.Verified != 100 || api.Errors != 2 || api.FirstError != "first reset" || api.P99 != 99 || api.Max != 100 {
		t.Fatalf("incorrect API minute: %+v", api)
	}
	udp := result["udp"]
	if udp.Verified != 0 || udp.Errors != 1 || udp.P99 != 0 || udp.Max != 0 {
		t.Fatalf("incorrect UDP minute: %+v", udp)
	}
	events := result["events"]
	if events.P99 != 605000 || events.Max != 605000 {
		t.Fatalf("long-tail latency was capped: %+v", events)
	}
	encoded, err := json.Marshal(api)
	if err != nil || !bytes.Equal(encoded, []byte(`{"verified":100,"errors":2,"first_error":"first reset","p99_us":99,"max_us":100}`)) {
		t.Fatalf("unexpected public counters: %s, %v", encoded, err)
	}
}

// TestSoakBoundary leaves a quiet minute empty instead of carrying over old samples.
func TestSoakBoundary(t *testing.T) {
	tick := make(chan time.Time, 1)
	tick <- time.Now()
	if got := soakMinute(nil, tick); len(got) != 0 {
		t.Fatalf("unexpected events: %v", got)
	}
}

// TestSoakExchange exercises consecutive cycles on a single connection across API operations.
func TestSoakExchange(t *testing.T) {
	backend := httptest.NewServer(http.HandlerFunc(fixture))
	defer backend.Close()
	conn, err := net.Dial("tcp4", backend.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	c := client{conn: conn, reader: bufio.NewReader(conn), buf: make([]byte, 2048)}
	for step := range 2 * len(mix) {
		if err := soakExchange(&c, "api", "", nil, step); err != nil {
			t.Fatalf("request %d: %v", step, err)
		}
	}
	if err := soakExchange(&c, "redirect", "", nil, 0); err == nil {
		t.Fatal("accepted a regular response as a redirect")
	}
}

// TestSoakDialFailure keeps malformed endpoints out of the connection reuse path.
func TestSoakDialFailure(t *testing.T) {
	for _, mode := range []string{"tcp", "udp", "redirect", "redirect301", "fresh"} {
		c := client{}
		if err := soakExchange(&c, mode, "invalid:ip:address", &tls.Config{}, 0); err == nil || c.conn != nil {
			t.Fatalf("%s retained a failed connection: %v", mode, err)
		}
	}
}

// TestSoakWorkersStop allows shutdown before the first request or a new burst.
func TestSoakWorkersStop(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	soakStream(ctx, "tcp", time.Hour, 0, "", nil, nil)
	observeOrigin(ctx, nil, nil)
}

// TestSoakCommand rejects invalid schedules before trying to reach Docker's private DNS.
func TestSoakCommand(t *testing.T) {
	if args, ok := os.LookupEnv("INGRESS_TEST_SOAK_ARGS"); ok {
		os.Args = append([]string{"app", "soak"}, strings.Fields(args)...)
		runSoak()
		return
	}
	for _, tc := range []struct{ args, want string }{
		{"", "expected engine"},
		{"pooled now 4", "invalid syntax"},
		{"pooled 1 4", "expected a future start"},
		{"native 2100000000 none", "1 to 1440 minutes"},
		{"native 2100000000 0", "1 to 1440 minutes"},
		{"native 2100000000 1441", "1 to 1440 minutes"},
	} {
		cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestSoakCommand$")
		cmd.Env = append(os.Environ(), "INGRESS_TEST_SOAK_ARGS="+tc.args)
		out, err := cmd.CombinedOutput()
		if err == nil || !strings.Contains(string(out), tc.want) {
			t.Fatalf("soak %q: %s, %v", tc.args, out, err)
		}
	}
}
