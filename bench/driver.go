package main

import (
	"bufio"
	"bytes"
	"crypto/tls"
	"crypto/x509"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"runtime"
	"strconv"
	"sync"
	"sync/atomic"
	"time"
)

type request struct {
	header, body, want []byte
	status             int
}

// operation precomputes the immutable wire data so client formatting stays outside the timed path.
func operation(method, path string, size, want, code int) request {
	header := fmt.Sprintf("%s %s HTTP/1.1\r\nHost: fixture.test\r\n", method, path)
	if size > 0 {
		header += fmt.Sprintf("Content-Length: %d\r\n", size)
	}
	return request{[]byte(header + "\r\n"), payload[:size], payload[:want], code}
}

var get = operation("GET", "/", 0, 1024, 200)
var mix = []request{get, operation("POST", "/submit", 4096, 64, 201), get, operation("GET", "/missing", 0, 128, 404)}

// operations keeps traffic proportions independent of client scheduling.
func operations(mode string) []request {
	switch mode {
	case "api":
		return mix
	case "upload":
		return []request{operation("PUT", "/upload", len(payload), 64, 201)}
	case "download":
		return []request{operation("GET", "/download", 0, len(payload), 200)}
	case "events":
		return []request{operation("GET", "/events", 0, 0, 200)}
	default:
		return []request{get}
	}
}

type client struct {
	conn    net.Conn
	reader  *bufio.Reader
	id, seq uint64
	buf     []byte
}

// disconnect retires the current socket so only the next scheduled request dials again.
func (c *client) disconnect() {
	if c.conn != nil {
		c.conn.Close()
		c.conn = nil
	}
}

// resume requires idle trials to finish on the socket they opened during warmup.
func (c *client) resume(hold bool, dial func(*client) error) error {
	if c.conn != nil {
		return nil
	}
	if hold {
		return fmt.Errorf("idle connection closed during warmup")
	}
	return dial(c)
}

// datagram rejects delayed replies and cross-client mixups.
func (c *client) datagram() error {
	c.seq++
	binary.BigEndian.PutUint64(c.buf, c.id)
	binary.BigEndian.PutUint64(c.buf[8:], c.seq)
	if _, err := c.conn.Write(c.buf[:64]); err != nil {
		return err
	}
	for {
		n, err := c.conn.Read(c.buf[64:])
		if err != nil {
			return err
		}
		if bytes.Equal(c.buf[:64], c.buf[64:64+n]) {
			return nil
		}
	}
}

// exchange validates response framing and payload before the next reuse of this socket.
func (c *client) exchange(q request, mode string) (time.Duration, error) {
	if mode == "udp" {
		c.conn.SetDeadline(time.Now().Add(250 * time.Millisecond))
		return 0, c.datagram()
	}
	start := time.Now()
	c.conn.SetDeadline(start.Add(5 * time.Second))
	if _, err := c.conn.Write(q.header); err != nil {
		return 0, err
	}
	if len(q.body) > 0 {
		if _, err := c.conn.Write(q.body); err != nil {
			return 0, err
		}
	}
	res, err := http.ReadResponse(c.reader, nil)
	if err != nil {
		return 0, err
	}
	if res.Close {
		defer c.disconnect()
	}
	defer res.Body.Close()
	if mode == "redirect" || mode == "redirect301" {
		expected := http.StatusPermanentRedirect
		if mode == "redirect301" {
			expected = http.StatusMovedPermanently
		}
		if res.StatusCode != expected || res.Header.Get("Location") != "https://fixture.test/" {
			return 0, fmt.Errorf("unexpected redirect %d", res.StatusCode)
		}
		_, err := io.Copy(io.Discard, res.Body)
		return 0, err
	}
	if res.StatusCode != q.status {
		return 0, fmt.Errorf("unexpected HTTP status %d", res.StatusCode)
	}
	verify := func(want []byte) error {
		for len(want) > 0 {
			part := c.buf[:min(len(c.buf), len(want))]
			if _, err := io.ReadFull(res.Body, part); err != nil {
				return err
			}
			if !bytes.Equal(part, want[:len(part)]) {
				return fmt.Errorf("response mismatch")
			}
			want = want[len(part):]
		}
		return nil
	}
	var early time.Duration
	if mode == "events" {
		if err := verify(first); err != nil {
			return 0, err
		}
		early = time.Since(start)
		q.want = last
	}
	if err := verify(q.want); err != nil {
		return 0, err
	}
	if n, err := res.Body.Read(c.buf[:1]); n != 0 || err != io.EOF {
		return 0, fmt.Errorf("invalid response end")
	}
	return early, nil
}

type histogram [500001]atomic.Uint64

// record caps the last latency bucket at half a second.
func (h *histogram) record(d time.Duration) { h[min(d.Microseconds(), 500000)].Add(1) }

// percentile returns the nearest rank in microseconds.
func (h *histogram) percentile(total, p uint64) int {
	var n uint64
	for i := range h {
		n += h[i].Load()
		if n*100 >= total*p {
			return i
		}
	}
	return len(h) - 1
}

// runClient confines the driver to the proxy alias in the disposable network.
func runClient() {
	native := len(os.Args) == 6 && os.Args[5] == "native"
	if len(os.Args) != 5 && !native {
		log.Fatal("expected workload, clients and duration")
	}
	mode := os.Args[2]
	n, _ := strconv.Atoi(os.Args[3])
	seconds, _ := strconv.Atoi(os.Args[4])
	if n < 1 || n > 50000 || seconds < 1 || seconds > 300 {
		log.Fatal("invalid benchmark dimensions")
	}
	cert, err := os.ReadFile("/lab/cert.pem")
	if err != nil {
		log.Fatal(err)
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(cert) {
		log.Fatal("invalid lab certificate")
	}
	conf := &tls.Config{ServerName: "fixture.test", RootCAs: roots, MinVersion: tls.VersionTLS13, NextProtos: []string{"http/1.1"}}
	ips, err := net.LookupIP("proxy")
	if err != nil {
		log.Fatal(err)
	}
	ip := ips[0].String()
	httpPort, tlsPort := ":8080", ":8443"
	if native {
		// Offer TLS 1.2 suites so autocert recognizes ECDSA support. Require TLS 1.3 below.
		conf.MinVersion = tls.VersionTLS12
		httpPort, tlsPort = ":80", ":443"
		if mode == "http" {
			mode = "redirect"
		}
	}
	dial := func(c *client) error {
		d := net.Dialer{Timeout: 5 * time.Second}
		var err error
		switch mode {
		case "udp":
			c.conn, err = d.Dial("udp4", ip+":9000")
		case "tcp", "hold", "hold50k":
			c.conn, err = d.Dial("tcp4", ip+":9000")
		case "http", "redirect", "redirect301":
			c.conn, err = d.Dial("tcp4", ip+httpPort)
		default:
			c.conn, err = tls.DialWithDialer(&d, "tcp4", ip+tlsPort, conf)
		}
		if err == nil {
			if tc, ok := c.conn.(*tls.Conn); ok && tc.ConnectionState().Version != tls.VersionTLS13 {
				c.conn.Close()
				return fmt.Errorf("expected TLS 1.3")
			}
			c.reader.Reset(c.conn)
		}
		return err
	}
	clients := make([]client, n)
	work := operations(mode)
	var wg sync.WaitGroup
	var latency, firstEvent histogram
	var verified, failed atomic.Uint64
	warm := time.Now()
	for worker := range min(128, n) {
		wg.Go(func() {
			for i := worker; i < n; i += 128 {
				c := &clients[i]
				*c = client{reader: bufio.NewReader(nil), id: uint64(i), buf: make([]byte, 2048)}
				if mode == "download" {
					c.buf = make([]byte, 32768)
				}
				if err := dial(c); err != nil {
					log.Fatal(err)
				}
				if _, err := c.exchange(work[i%len(work)], mode); err != nil {
					log.Fatal(err)
				}
				if mode == "churn" {
					c.disconnect()
				}
			}
		})
	}
	wg.Wait()
	warmSeconds := time.Since(warm).Seconds()
	fmt.Println("ready")
	var probe net.Conn
	if os.Getenv("INGRESS_PROFILE") == "1" {
		conn, err := net.Dial("unix", "/measure/probe")
		if err != nil {
			log.Fatal(err)
		}
		probe = conn
		defer probe.Close()
		if _, err = io.ReadFull(probe, make([]byte, 1)); err != nil {
			log.Fatal(err)
		}
	}
	start := time.Now()
	end := start.Add(time.Duration(seconds) * time.Second)
	hold := mode == "hold" || mode == "hold50k"
	if hold {
		time.Sleep(time.Duration(seconds) * time.Second)
	}
	for i := range clients {
		wg.Go(func() {
			c := &clients[i]
			for j := 0; ; j++ {
				switch {
				case hold:
					if j != 0 {
						return
					}
				case mode == "churn":
					if i+j*n >= 15000 {
						return
					}
				default:
					if !time.Now().Before(end) {
						return
					}
				}
				t := time.Now()
				if err := c.resume(hold, dial); err != nil {
					failed.Add(1)
					return
				}
				early, err := c.exchange(work[(i+j)%len(work)], mode)
				if mode == "churn" {
					c.disconnect()
				}
				if err != nil {
					failed.Add(1)
					if mode == "udp" {
						continue
					}
					return
				}
				latency.record(time.Since(t))
				if early > 0 {
					firstEvent.record(early)
				}
				verified.Add(1)
			}
		})
	}
	wg.Wait()
	elapsed := time.Since(start).Seconds()
	count := verified.Load()
	result := map[string]any{
		"verified": count, "errors": failed.Load(), "elapsed": elapsed, "warm_seconds": warmSeconds,
		"rate":   float64(count) / elapsed,
		"p50_us": latency.percentile(count, 50),
		"p99_us": latency.percentile(count, 99),
	}
	if mode == "events" {
		result["first_p99_us"] = firstEvent.percentile(count, 99)
	}
	if probe != nil {
		if _, err := probe.Write([]byte{1}); err != nil {
			log.Fatal(err)
		}
		if err := json.NewDecoder(probe).Decode(&result); err != nil {
			log.Fatal(err)
		}
		runtime.KeepAlive(clients)
	}
	if err := json.NewEncoder(os.Stdout).Encode(result); err != nil {
		log.Fatal(err)
	}
}
