package main

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/net/dns/dnsmessage"
)

// listenerResolver keeps Docker-style aliases inside the local test process.
func listenerResolver(t *testing.T) {
	t.Helper()
	old := net.DefaultResolver
	net.DefaultResolver = &net.Resolver{PreferGo: true, Dial: func(context.Context, string, string) (net.Conn, error) {
		client, server := net.Pipe()
		go func() {
			defer server.Close()
			var size [2]byte
			if _, err := io.ReadFull(server, size[:]); err != nil {
				return
			}
			data := make([]byte, binary.BigEndian.Uint16(size[:]))
			if _, err := io.ReadFull(server, data); err != nil {
				return
			}
			var query dnsmessage.Message
			if query.Unpack(data) != nil {
				return
			}
			answer := dnsmessage.Message{Header: dnsmessage.Header{ID: query.ID, Response: true, RecursionAvailable: true}, Questions: query.Questions}
			for _, q := range query.Questions {
				if q.Name.String() != "origin." {
					answer.RCode = dnsmessage.RCodeNameError
				} else if q.Type == dnsmessage.TypeA {
					answer.Answers = append(answer.Answers, dnsmessage.Resource{Header: dnsmessage.ResourceHeader{Name: q.Name, Type: q.Type, Class: q.Class, TTL: 60}, Body: &dnsmessage.AResource{A: [4]byte{127, 0, 0, 1}}})
				}
			}
			data, err := answer.Pack()
			if err != nil {
				return
			}
			binary.BigEndian.PutUint16(size[:], uint16(len(data)))
			server.Write(append(size[:], data...))
		}()
		return client, nil
	}}
	t.Cleanup(func() { net.DefaultResolver = old })
}

// listenerBackends provide byte-for-byte TCP and UDP echoes without Docker or external DNS.
func listenerBackends(t *testing.T) (*net.TCPListener, *net.UDPConn) {
	t.Helper()
	tcp, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	udp, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		tcp.Close()
		t.Fatal(err)
	}
	var workers sync.WaitGroup
	workers.Go(func() {
		for {
			c, err := tcp.AcceptTCP()
			if err != nil {
				return
			}
			workers.Go(func() { defer c.Close(); io.Copy(c, c) })
		}
	})
	workers.Go(func() {
		var packet [256]byte
		for {
			n, from, err := udp.ReadFromUDP(packet[:])
			if err != nil {
				return
			}
			udp.WriteToUDP(packet[:n], from)
		}
	})
	t.Cleanup(func() { tcp.Close(); udp.Close(); workers.Wait() })
	return tcp, udp
}

// TestListenerServeOptions rejects partial opt-ins before they can enter the shared state path.
func TestListenerServeOptions(t *testing.T) {
	t.Setenv("INGRESS_ENGINE", "go")
	t.Setenv("INGRESS_ACME_DIRECTORY", "invalid")
	for _, args := range [][]string{
		{"--project", "shop"}, {"--listeners", ""}, {"--listeners", "{}"},
		{"--project", "BAD", "--listeners", "{}"},
		{"--project", "shop", "--listeners", "null"},
		{"--project", "shop", "--listeners", "[]"},
		{"--project", "shop", "--listeners", "{"},
		{"--project", "shop", "--listeners", `{"tcp:80":"origin:7000"}`},
		{"--project", "shop", "--listeners", `{"udp:9000":"localhost:7000"}`},
		{"--project", "shop", "--listeners", "{}", "--domain", "shop.test"},
		{"--project", "shop", "--listeners", "{}", "--listen", "tcp:9000"},
		{"--project", "shop", "--listeners", "{}", "--upstream", "origin:7000"},
		{"--project", "shop", "--listeners", "{}", "--domain", ""},
		{"--project", "shop", "--listeners", "{}", "--upstream", ""},
	} {
		if err := run(append([]string{"serve"}, args...)); err == nil || strings.Contains(err.Error(), "ACME_DIRECTORY") {
			t.Fatalf("%v: %v", args, err)
		}
	}
	t.Setenv("INGRESS_ENGINE", "nginx")
	if err := run([]string{"serve", "--project", "shop", "--listeners", "{}"}); err == nil {
		t.Fatal("NGINX accepted isolated transports")
	}
}

// TestListenerTargets probes TCP readiness and UDP DNS without using the ACME configuration.
func TestListenerTargets(t *testing.T) {
	t.Setenv("INGRESS_ENGINE", "go")
	t.Setenv("INGRESS_ACME_DIRECTORY", "invalid")
	listenerResolver(t)
	tcp, udp := listenerBackends(t)
	want := map[string]string{
		"tcp:9000": net.JoinHostPort("origin", strconv.Itoa(tcp.Addr().(*net.TCPAddr).Port)),
		"udp:9000": net.JoinHostPort("origin", strconv.Itoa(udp.LocalAddr().(*net.UDPAddr).Port)),
	}
	raw, err := json.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	got, err := listenerTargets("shop", string(raw))
	if err != nil || len(got) != 2 || got["tcp:9000"] != want["tcp:9000"] || got["udp:9000"] != want["udp:9000"] {
		t.Fatal(got, err)
	}
	if empty, err := listenerTargets("shop", "{}"); err != nil || empty == nil || len(empty) != 0 {
		t.Fatal(empty, err)
	}
	tcp.Close()
	for _, raw := range []string{`{"tcp:9000":"` + want["tcp:9000"] + `"}`, `{"udp:9000":"missing:7000"}`} {
		if _, err := listenerTargets("shop", raw); err == nil || !strings.Contains(err.Error(), "unreachable") {
			t.Fatal(raw, err)
		}
	}
}

// TestManagedListenerEmptySet preserves manual and unrelated routes when a deployment removes its last listener.
func TestManagedListenerEmptySet(t *testing.T) {
	t.Setenv("INGRESS_ENGINE", "go")
	routes := []route{
		{Project: "shop", Domain: "shop.test", Upstream: "origin:7000"},
		{Project: "shop", Listen: "tcp:9001", Upstream: "origin:7000"},
		{Project: "other", Listen: "udp:9000", Upstream: "origin:7000", Managed: true},
		{Project: "shop", Listen: "tcp:9000", Upstream: "origin:7000", Managed: true},
	}
	next, err := syncListeners(routes, "shop", "{}", false)
	if err != nil || !slices.Equal(next, routes[:3]) {
		t.Fatal(next, err)
	}
	for _, raw := range []string{`{"tcp:9001":"origin:7001"}`, `{"udp:9000":"origin:7001"}`} {
		if _, err := syncListeners(routes, "shop", raw, false); err == nil {
			t.Fatal("replaced a protected listener", raw)
		}
	}
	next, err = syncListeners(routes[3:], "shop", "{}", false)
	if err != nil {
		t.Fatal(err)
	}
	data, _, err := render(next)
	if err != nil || string(data) != "# routes []\n" {
		t.Fatal(string(data), err)
	}
	if decoded, err := decodeRoutes(data); err != nil || decoded == nil || len(decoded) != 0 {
		t.Fatal(decoded, err)
	}
}

// TestListenerLifecycle restarts stateless maps, protects health from mutations and drains TCP streams.
func TestListenerLifecycle(t *testing.T) {
	t.Setenv("INGRESS_ACME_DIRECTORY", "invalid")
	tcp, udp := listenerBackends(t)
	var versions []string
	for range 2 {
		e := new(edge)
		ctx, cancel := context.WithCancel(t.Context())
		t.Cleanup(cancel)
		ready := make(chan string, 1)
		health := &http.Server{Addr: "127.0.0.1:0", BaseContext: func(l net.Listener) context.Context { ready <- l.Addr().String(); return ctx }}
		done := make(chan error, 1)
		go func() {
			done <- e.runListeners(ctx, map[string]string{"tcp:0": tcp.Addr().String(), "udp:0": udp.LocalAddr().String()}, health)
		}()
		var addr string
		select {
		case addr = <-ready:
		case err := <-done:
			t.Fatal(err)
		case <-time.After(3 * time.Second):
			t.Fatal("health did not start")
		}
		client := &http.Client{Timeout: time.Second}
		for _, request := range [][2]string{{"GET", "/"}, {"POST", "/reload"}, {"GET", "/drain?domain=shop.test"}, {"POST", "/"}} {
			req, _ := http.NewRequest(request[0], "http://"+addr+request[1], nil)
			resp, err := client.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			body, err := io.ReadAll(resp.Body)
			resp.Body.Close()
			if err != nil {
				t.Fatal(err)
			}
			if request[1] == "/" && request[0] == "GET" {
				if resp.StatusCode != 200 || len(body) != 64 {
					t.Fatal(resp.StatusCode, string(body))
				}
				versions = append(versions, string(body))
			} else if resp.StatusCode != 404 {
				t.Fatal("mutable control exposed", resp.StatusCode)
			}
		}
		var stream net.Conn
		for key, b := range e.ports.active {
			var c net.Conn
			var err error
			if strings.HasPrefix(key, "tcp") {
				c, err = net.Dial("tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(b.socket.(*net.TCPListener).Addr().(*net.TCPAddr).Port)))
			} else {
				c, err = net.Dial("udp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(b.socket.(*net.UDPConn).LocalAddr().(*net.UDPAddr).Port)))
			}
			if err != nil {
				t.Fatal(err)
			}
			c.SetDeadline(time.Now().Add(3 * time.Second))
			c.Write([]byte("echo"))
			var reply [4]byte
			if _, err := io.ReadFull(c, reply[:]); err != nil || string(reply[:]) != "echo" {
				c.Close()
				t.Fatal(key, string(reply[:]), err)
			}
			if strings.HasPrefix(key, "tcp") {
				stream = c
			} else {
				c.Close()
			}
		}
		cancel()
		select {
		case err := <-done:
			stream.Close()
			t.Fatalf("active TCP stream was not drained: %v", err)
		case <-time.After(30 * time.Millisecond):
		}
		stream.Write([]byte("last"))
		var last [4]byte
		_, err := io.ReadFull(stream, last[:])
		stream.Close()
		if err != nil || string(last[:]) != "last" {
			t.Fatal("TCP stream interrupted during shutdown", string(last[:]), err)
		}
		select {
		case err := <-done:
			if err != nil {
				t.Fatal(err)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("listeners did not stop")
		}
		if len(e.ports.active) != 0 || !e.ports.stopped {
			t.Fatal("listeners retained after shutdown")
		}
	}
	if !slices.Equal(versions[:1], versions[1:]) {
		t.Fatal("restart changed the listener version", versions)
	}
}

// TestListenerEmptySet keeps health available without state, certificates or public listeners.
func TestListenerEmptySet(t *testing.T) {
	t.Setenv("INGRESS_ENGINE", "go")
	t.Setenv("INGRESS_ACME_DIRECTORY", "invalid")
	want, err := listenerTargets("shop", "{}")
	if err != nil {
		t.Fatal(err)
	}
	e := new(edge)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	ready := make(chan string, 1)
	health := &http.Server{Addr: "127.0.0.1:0", BaseContext: func(l net.Listener) context.Context { ready <- l.Addr().String(); return ctx }}
	done := make(chan error, 1)
	go func() { done <- e.runListeners(ctx, want, health) }()
	select {
	case addr := <-ready:
		client := &http.Client{Timeout: time.Second}
		resp, err := client.Get("http://" + addr)
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil || resp.StatusCode != 200 || len(body) != 64 || len(e.ports.active) != 0 {
			t.Fatal("empty set was not healthy", string(body), err)
		}
	case err := <-done:
		t.Fatal(err)
	case <-time.After(3 * time.Second):
		t.Fatal("empty-set health did not start")
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("empty set did not stop")
	}
}

// TestListenerStartupFailures releases transport reservations when health cannot bind.
func TestListenerStartupFailures(t *testing.T) {
	busy, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer busy.Close()
	e := new(edge)
	if err := e.runListeners(t.Context(), map[string]string{"tcp:0": "127.0.0.1:1", "udp:0": "127.0.0.1:1"}, &http.Server{Addr: busy.Addr().String()}); err == nil {
		t.Fatal("occupied health socket accepted")
	}
	if len(e.ports.active) != 0 || !e.ports.stopped {
		t.Fatal("startup failure retained transports")
	}
	e = new(edge)
	occupied, err := net.Listen("tcp4", ":0")
	if err != nil {
		t.Fatal(err)
	}
	defer occupied.Close()
	key := "tcp:" + strconv.Itoa(occupied.Addr().(*net.TCPAddr).Port)
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	if err := e.runListeners(ctx, map[string]string{key: "127.0.0.1:1"}, &http.Server{Addr: "127.0.0.1:0"}); err == nil || len(e.ports.active) != 0 {
		t.Fatal("occupied transport socket accepted", err)
	}
}
