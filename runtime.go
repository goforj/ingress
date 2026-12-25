package main

import (
	"bytes"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"
)

// acquire releases the lock automatically even if the management command exits unexpectedly.
func acquire() (*os.File, error) {
	f, err := os.OpenFile("/data/ingress.lock", os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}

// readRoutes rejects damaged state instead of replacing it with an empty deployment.
func readRoutes(first bool) ([]route, error) {
	data, err := os.ReadFile(configPath)
	if first && os.IsNotExist(err) {
		return []route{}, nil
	}
	if err != nil {
		return nil, err
	}
	return decodeRoutes(data)
}

// decodeRoutes reads only the data comment, never executable NGINX directives.
func decodeRoutes(data []byte) ([]route, error) {
	line, _, ok := bytes.Cut(data, []byte("\n"))
	raw, found := bytes.CutPrefix(line, []byte("# routes "))
	var routes []route
	if !ok || !found || json.Unmarshal(raw, &routes) != nil || routes == nil {
		return nil, errors.New("invalid route snapshot")
	}
	if _, _, err := render(routes); err != nil {
		return nil, err
	}
	return routes, nil
}

// install validates the candidate on the same filesystem before atomic replacement.
func install(data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(configPath), ".candidate-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, w := f.Write(data)
	if err := errors.Join(w, f.Sync(), f.Close()); err != nil {
		return err
	}
	if native() {
		return os.Rename(f.Name(), configPath)
	}
	if out, err := exec.Command("nginx", "-t", "-c", f.Name()).CombinedOutput(); err != nil {
		return fmt.Errorf("validate NGINX: %w: %s", err, out)
	}
	return os.Rename(f.Name(), configPath)
}

// serve releases the startup lock before handing signal handling to the selected server.
func serve() error {
	if err := os.MkdirAll("/data/acme", 0700); err != nil {
		return err
	}
	if !native() {
		if err := os.Chown("/data/acme", 101, 101); err != nil {
			return err
		}
	}
	lock, err := acquire()
	if err != nil {
		return err
	}
	defer lock.Close()
	routes, err := readRoutes(true)
	if err != nil {
		return err
	}
	data, _, err := render(routes)
	if err != nil {
		return err
	}
	if err := install(data); err != nil {
		return err
	}
	if native() {
		lock.Close()
		return serveNative(routes)
	}
	return syscall.Exec("/usr/sbin/nginx", []string{"nginx", "-c", configPath, "-g", "daemon off;"}, os.Environ())
}

// healthy checks the active workers over loopback without exposing a control API.
func healthy(version string) error {
	client := http.Client{Timeout: 500 * time.Millisecond, Transport: &http.Transport{DisableKeepAlives: true}}
	resp, err := client.Get("http://127.0.0.1:18081/")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 128))
	if err != nil {
		return err
	}
	if resp.StatusCode != 200 || len(body) != 64 || (version != "" && string(body) != version) {
		return errors.New("ingress has not activated the requested configuration")
	}
	return nil
}

// reload requires the new workers to acknowledge a change before reporting success.
func reload(version string) error {
	if native() {
		return reloadNative(version)
	}
	if out, err := exec.Command("nginx", "-s", "reload", "-c", configPath).CombinedOutput(); err != nil {
		return fmt.Errorf("reload NGINX: %w: %s", err, out)
	}
	deadline := time.Now().Add(8 * time.Second)
	for {
		err := healthy(version)
		if err == nil || time.Now().After(deadline) {
			return err
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// apply preserves the previous snapshot when a syntactically valid reload fails.
func apply(routes []route) error {
	old, err := os.ReadFile(configPath)
	if err != nil {
		return err
	}
	data, version, err := render(routes)
	if err != nil {
		return err
	}
	if bytes.Equal(old, data) && healthy(version) == nil {
		return nil
	}
	if err := install(data); err != nil {
		return err
	}
	if err := reload(version); err != nil {
		if restore := install(old); restore != nil {
			return errors.Join(err, restore)
		}
		return errors.Join(err, reload(""))
	}
	return nil
}

// status checks the live certificate so stale cache files cannot mask failed issuance.
func status(host string) error {
	if !domain(host) {
		return errors.New("expected --domain")
	}
	cfg := &tls.Config{ServerName: host}
	if pem, err := os.ReadFile("/etc/ingress/ca.pem"); err == nil {
		cfg.RootCAs = x509.NewCertPool()
		if !cfg.RootCAs.AppendCertsFromPEM(pem) {
			return errors.New("invalid lab CA")
		}
	}
	c, err := tls.DialWithDialer(&net.Dialer{Timeout: 3 * time.Second}, "tcp", "127.0.0.1:443", cfg)
	if err != nil {
		return fmt.Errorf("certificate unavailable for %s: %w", host, err)
	}
	defer c.Close()
	leaf := c.ConnectionState().PeerCertificates[0]
	return json.NewEncoder(os.Stdout).Encode(map[string]any{"domain": host, "expires": leaf.NotAfter, "issuer": leaf.Issuer.CommonName})
}
