package main

import (
	"bufio"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"slices"
	"strconv"
	"sync"
	"time"
)

// serveSoakBackend exposes two versions of the same fixture so a client can
// distinguish a successful route switch from a successful control command.
func serveSoakBackend() {
	go echoUDP()
	serve := func(port, version string) {
		mux := http.NewServeMux()
		mux.HandleFunc("/origin", func(w http.ResponseWriter, r *http.Request) {
			io.WriteString(w, version)
		})
		mux.HandleFunc("/", fixture)
		log.Fatal(http.ListenAndServe(port, mux))
	}
	go serve(":7001", "green")
	serve(":7000", "blue")
}

type soakSample struct {
	mode    string
	latency time.Duration
	err     error
}

type soakStat struct {
	Verified   int    `json:"verified"`
	Errors     int    `json:"errors"`
	FirstError string `json:"first_error,omitempty"`
	P99        int64  `json:"p99_us"`
	Max        int64  `json:"max_us"`
	times      []int64
}

// soakMinute keeps only the current minute in memory and retains failures even
// when a replacement connection succeeds on the next tick.
func soakMinute(samples <-chan soakSample, tick <-chan time.Time) map[string]*soakStat {
	stats := make(map[string]*soakStat)
loop:
	for {
		select {
		case s, ok := <-samples:
			if !ok {
				break loop
			}
			m := stats[s.mode]
			if m == nil {
				m = &soakStat{}
				stats[s.mode] = m
			}
			if s.err != nil {
				m.Errors++
				if m.FirstError == "" {
					m.FirstError = s.err.Error()
				}
				continue
			}
			m.Verified++
			m.times = append(m.times, s.latency.Microseconds())
		case <-tick:
			break loop
		}
	}
	for _, m := range stats {
		if n := len(m.times); n != 0 {
			slices.Sort(m.times)
			m.P99, m.Max = m.times[(n*99-1)/100], m.times[n-1]
		}
	}
	return stats
}

// soakExchange shares the benchmark's exact payload, framing and UDP sequence checks.
func soakExchange(c *client, mode, ip string, conf *tls.Config, step int) error {
	if c.conn == nil {
		d := net.Dialer{Timeout: 4 * time.Second}
		var err error
		switch mode {
		case "tcp":
			c.conn, err = d.Dial("tcp4", ip+":9000")
		case "udp":
			c.conn, err = d.Dial("udp4", ip+":9000")
		case "redirect", "redirect301":
			c.conn, err = d.Dial("tcp4", ip+":80")
		default:
			conn, dialErr := tls.DialWithDialer(&d, "tcp4", ip+":443", conf)
			if dialErr != nil {
				return dialErr
			}
			if conn.ConnectionState().Version != tls.VersionTLS13 {
				conn.Close()
				return fmt.Errorf("expected TLS 1.3")
			}
			c.conn = conn
		}
		if err != nil {
			return err
		}
		c.reader.Reset(c.conn)
	}
	work := operations(mode)
	_, err := c.exchange(work[step%len(work)], mode)
	return err
}

// soakStream paces each socket independently. A slow reply skips ticks rather
// than building a queue that would overload a shared machine on recovery.
func soakStream(ctx context.Context, mode string, period time.Duration, id int, ip string, conf *tls.Config, out chan<- soakSample) {
	c := client{id: uint64(id), reader: bufio.NewReader(nil), buf: make([]byte, 2048)}
	closeSocket := func() {
		if c.conn != nil {
			c.conn.Close()
			c.conn = nil
		}
	}
	defer closeSocket()
	ticker := time.NewTicker(period)
	defer ticker.Stop()
	for i := id; ; i++ {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			start := time.Now()
			err := soakExchange(&c, mode, ip, conf, i)
			out <- soakSample{mode, time.Since(start), err}
			if err != nil || mode == "fresh" {
				closeSocket()
			}
		}
	}
}

// observeOrigin verifies HTTP/2 across live route changes on both Go images.
func observeOrigin(ctx context.Context, roots *x509.CertPool, out chan<- soakSample) {
	tr := &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots}, ForceAttemptHTTP2: true}
	defer tr.CloseIdleConnections()
	client := &http.Client{Transport: tr, Timeout: 5 * time.Second}
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			begin := time.Now()
			mode := "h2"
			resp, err := client.Get("https://fixture.test/origin")
			if err == nil {
				var b []byte
				b, err = io.ReadAll(io.LimitReader(resp.Body, 32))
				resp.Body.Close()
				if err == nil {
					if resp.StatusCode != 200 || resp.ProtoMajor != 2 || (string(b) != "blue" && string(b) != "green") {
						err = fmt.Errorf("unexpected origin reply over %s, status %d", resp.Proto, resp.StatusCode)
					} else {
						mode += "_" + string(b)
					}
				}
			}
			out <- soakSample{mode, time.Since(begin), err}
		}
	}
}

// runSoak keeps the same sockets alive across minute boundaries, interspersed
// with independent ten-second bursts every five minutes.
func runSoak() {
	if len(os.Args) != 5 {
		log.Fatal("expected engine, start epoch and duration in minutes")
	}
	engine := os.Args[2]
	startUnix, err := strconv.ParseInt(os.Args[3], 10, 64)
	if err != nil {
		log.Fatal(err)
	}
	start := time.Unix(startUnix, 0)
	minutes, err := strconv.Atoi(os.Args[4])
	if err != nil || minutes < 1 || minutes > 1440 || time.Now().After(start) {
		log.Fatal("expected a future start and 1 to 1440 minutes")
	}
	ca, err := os.ReadFile("/lab/cert.pem")
	if err != nil {
		log.Fatal(err)
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(ca) {
		log.Fatal("invalid lab CA")
	}
	conf := &tls.Config{ServerName: "fixture.test", RootCAs: roots, MinVersion: tls.VersionTLS12, NextProtos: []string{"http/1.1"}}
	ips, err := net.LookupIP("proxy")
	if err != nil {
		log.Fatal(err)
	}
	ip := ips[0].String()
	end := start.Add(time.Duration(minutes) * time.Minute)
	time.Sleep(time.Until(start))
	ctx, cancel := context.WithDeadline(context.Background(), end)
	defer cancel()
	out := make(chan soakSample, 2048)
	var wg sync.WaitGroup
	launch := func(parent context.Context, mode string, n int, period time.Duration) {
		for id := range n {
			wg.Go(func() { soakStream(parent, mode, period, id, ip, conf, out) })
		}
	}
	launch(ctx, "api", 4, 100*time.Millisecond)
	launch(ctx, "fresh", 1, 2*time.Second)
	launch(ctx, "events", 1, 2*time.Second)
	if engine == "traefik" {
		launch(ctx, "redirect301", 1, 200*time.Millisecond)
	} else {
		launch(ctx, "redirect", 1, 200*time.Millisecond)
	}
	if engine != "caddy" {
		launch(ctx, "tcp", 1, 200*time.Millisecond)
		launch(ctx, "udp", 1, 200*time.Millisecond)
	}
	if engine == "native" || engine == "pooled" {
		wg.Go(func() { observeOrigin(ctx, roots, out) })
	}
	wg.Go(func() {
		for at := start.Add(20 * time.Second); at.Before(end); at = at.Add(5 * time.Minute) {
			time.Sleep(time.Until(at))
			burst, stop := context.WithDeadline(ctx, at.Add(10*time.Second))
			launch(burst, "burst", 16, 50*time.Millisecond)
			<-burst.Done()
			stop()
		}
	})
	go func() { wg.Wait(); close(out) }()
	enc := json.NewEncoder(os.Stdout)
	for i := 1; i <= minutes; i++ {
		var tick <-chan time.Time
		if i < minutes {
			tick = time.After(time.Until(start.Add(time.Duration(i) * time.Minute)))
		}
		if err := enc.Encode(map[string]any{"minute": i, "traffic": soakMinute(out, tick)}); err != nil {
			log.Fatal(err)
		}
	}
}
