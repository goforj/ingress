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

type capacityOptions struct {
	Output   string
	Clients  int
	Duration time.Duration
	Procs    int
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

// prepare rejects invalid inputs and protects existing results before starting any subprocess.
func (o capacityOptions) prepare() error {
	if o.Output == "" || o.Clients < 1 || o.Clients > 2048 || o.Duration <= 0 || o.Procs < 1 {
		return errors.New("provide capacity-output, 1 to 2048 clients, a positive duration and at least one processor")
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

// TestNativeCapacityProfile saves profiles only when explicitly requested by the developer.
func TestNativeCapacityProfile(t *testing.T) {
	if *capacityOutput == "" {
		t.Skip("set -capacity-output to collect local persistent TLS profiles")
	}
	runCapacityProfile(t, capacityOptions{*capacityOutput, *capacityClients, *capacityDuration, *capacityProcs})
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
	addr, cfg := capacityProxy(t, os.Getenv("INGRESS_CAPACITY_ORIGIN"))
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
		case "heap":
			runtime.GC()
			var m runtime.MemStats
			runtime.ReadMemStats(&m)
			heap, err := os.Create(filepath.Join(output, "heap.pprof"))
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
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, body) }))
	t.Cleanup(origin.Close)
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), options.Duration+45*time.Second)
	t.Cleanup(cancel)
	cmd := exec.CommandContext(ctx, binary, "-test.run=^TestNativeCapacityProxy$", "-test.timeout=0")
	encoded, err := json.Marshal(options)
	if err != nil {
		t.Fatal(err)
	}
	cmd.Env = append(os.Environ(), "INGRESS_ENGINE=go", "INGRESS_ACME_DIRECTORY="+defaultIssuer, "INGRESS_CAPACITY_CHILD="+options.Output, "INGRESS_CAPACITY_OPTIONS="+string(encoded), "INGRESS_CAPACITY_ORIGIN="+origin.Listener.Addr().String())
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
				c.SetDeadline(time.Now().Add(5 * time.Second))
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
		Variant    string `json:"variant"`
		Go         string `json:"go"`
		OS         string `json:"os"`
		Arch       string `json:"arch"`
		Clients    int    `json:"clients"`
		Processors int    `json:"processors"`
		Duration   string `json:"duration"`
		Verified   uint64 `json:"verified"`
		Errors     uint64 `json:"errors"`
		Commit     string `json:"commit"`
		Dirty      *bool  `json:"dirty"`
	}{capacityMemory: memory, Variant: capacityVariant, Go: runtime.Version(), OS: runtime.GOOS, Arch: runtime.GOARCH, Clients: options.Clients, Processors: options.Procs, Duration: options.Duration.String(), Verified: verified.Load(), Errors: failures.Load()}
	result.Commit, result.Dirty = capacitySource()
	data, err := json.MarshalIndent(result, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(options.Output, "result.json"), append(data, '\n'), 0600); err != nil {
		t.Fatal(err)
	}
	t.Logf("%s: %d persistent TLS clients, %d verified replies, heap %.2f MiB, stacks %.2f MiB", capacityVariant, options.Clients, verified.Load(), float64(memory.HeapAlloc)/(1<<20), float64(memory.StackInuse)/(1<<20))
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
	runCapacityProfile(t, capacityOptions{output, 2, 25 * time.Millisecond, 2})
	for _, name := range []string{"cpu.pprof", "heap.pprof"} {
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
		Variant  string `json:"variant"`
		Clients  int    `json:"clients"`
		Verified uint64 `json:"verified"`
		Errors   uint64 `json:"errors"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		t.Fatal(err)
	}
	if result.Variant != capacityVariant || result.Clients != 2 || result.Verified < 2 || result.Errors != 0 || result.HeapAlloc == 0 || result.StackInuse == 0 || result.RuntimeBytes < result.HeapInuse {
		t.Fatal(string(data))
	}
}

// TestNativeCapacityOptions rejects accidental overwrites and invalid load sizes before collection.
func TestNativeCapacityOptions(t *testing.T) {
	valid := capacityOptions{t.TempDir(), 2, time.Millisecond, 2}
	for _, options := range []capacityOptions{
		{"", 2, time.Millisecond, 2},
		{valid.Output, 0, time.Millisecond, 2},
		{valid.Output, 2049, time.Millisecond, 2},
		{valid.Output, 2, 0, 2},
		{valid.Output, 2, time.Millisecond, 0},
	} {
		if err := options.prepare(); err == nil {
			t.Fatal("invalid options accepted", options)
		}
	}
	if err := valid.prepare(); err != nil {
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
