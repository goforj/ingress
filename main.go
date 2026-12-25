// Package main manages a shared ingress proxy from short-lived Docker exec commands.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const configPath = "/data/nginx.conf"
const defaultIssuer = "https://acme-v02.api.letsencrypt.org/directory"

// route binds a Project hostname or transport listener to a private Docker alias.
type route struct {
	Project  string `json:"project"`
	Domain   string `json:"domain,omitempty"`
	Upstream string `json:"upstream"`
	Listen   string `json:"listen,omitempty"`
	Managed  bool   `json:"managed,omitempty"`
}

var label = regexp.MustCompile("^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$")
var name = regexp.MustCompile("^[a-z0-9][a-z0-9_-]{0,127}$")
var issuerURL = regexp.MustCompile("^https://[A-Za-z0-9.-]+(:[0-9]+)?/[A-Za-z0-9._/-]+$")

// domain rejects ambiguous hostnames before they reach the NGINX configuration.
func domain(s string) bool {
	if len(s) > 253 || !strings.Contains(s, ".") || net.ParseIP(s) != nil {
		return false
	}
	for _, part := range strings.Split(s, ".") {
		if !label.MatchString(part) {
			return false
		}
	}
	return true
}

// validateKey applies the same ownership checks to registration and removal.
func (r route) validateKey() error {
	if !name.MatchString(r.Project) {
		return errors.New("provide a lowercase --project name")
	}
	if r.Listen != "" {
		if !native() {
			return errors.New("--listen requires native Go ingress")
		}
		proto, port, _ := strings.Cut(r.Listen, ":")
		n, err := strconv.Atoi(port)
		if r.Domain != "" || (proto != "tcp" && proto != "udp") || err != nil || n < 1 || n > 65535 || strconv.Itoa(n) != port {
			return errors.New("use either --domain NAME or --listen tcp:PORT or udp:PORT")
		}
		if proto == "tcp" && (n == 80 || n == 443 || n == 18081) {
			return fmt.Errorf("%s is reserved by ingress", r.Listen)
		}
		return nil
	}
	if !domain(r.Domain) {
		return errors.New("provide a DNS name with --domain")
	}
	return nil
}

// validate restricts destinations to Docker aliases with a canonical port.
func (r route) validate() error {
	if err := r.validateKey(); err != nil {
		return err
	}
	host, port, err := net.SplitHostPort(r.Upstream)
	n, e := strconv.Atoi(port)
	if err != nil || e != nil || n < 1 || n > 65535 || strconv.Itoa(n) != port || !name.MatchString(host) || host == "localhost" {
		return errors.New("expected --upstream service:port")
	}
	return nil
}

// issuer limits the optional private CA override to a literal HTTPS directory URL.
func issuer() (string, error) {
	raw := os.Getenv("INGRESS_ACME_DIRECTORY")
	if raw == "" {
		return defaultIssuer, nil
	}
	u, err := url.Parse(raw)
	if err != nil || !issuerURL.MatchString(raw) || u.Hostname() == "" {
		return "", errors.New("invalid INGRESS_ACME_DIRECTORY")
	}
	return raw, nil
}

// key distinguishes a public hostname from each protocol and port pair.
func (r route) key() string {
	if r.Listen != "" {
		return r.Listen
	}
	return r.Domain
}

// change keeps one hostname per Project and reserves each transport listener independently.
func change(routes []route, r route, remove bool) ([]route, error) {
	if remove {
		if err := r.validateKey(); err != nil {
			return nil, err
		}
	} else if err := r.validate(); err != nil {
		return nil, err
	}
	next := make([]route, 0, len(routes)+1)
	for _, old := range routes {
		if old.Listen != r.Listen {
			next = append(next, old)
			continue
		}
		if old.Project != r.Project {
			if old.Domain == r.Domain {
				return nil, fmt.Errorf("%s is already routed by %s", r.key(), old.Project)
			}
			next = append(next, old)
			continue
		}
		if remove && old.Domain != r.Domain {
			return nil, fmt.Errorf("current domain for %s is %s", old.Project, old.Domain)
		}
	}
	if !remove {
		next = append(next, r)
	}
	return next, nil
}

// run serializes changes across all Projects sharing the same host.
func run(args []string) error {
	if len(args) == 0 {
		return errors.New("expected serve, health, check, register, remove, list or status")
	}
	action := args[0]
	flags := flag.NewFlagSet(action, flag.ContinueOnError)
	var r route
	listeners := flags.String("listeners", "", "complete deployment listener map (JSON)")
	flags.StringVar(&r.Project, "project", "", "Project that owns the route")
	flags.StringVar(&r.Listen, "listen", "", "native listener, tcp:PORT or udp:PORT")
	flags.StringVar(&r.Domain, "domain", "", "public DNS name")
	flags.StringVar(&r.Upstream, "upstream", "", "Docker alias and port")
	if err := flags.Parse(args[1:]); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return errors.New("unexpected positional arguments")
	}
	r.Domain = strings.ToLower(strings.TrimSuffix(r.Domain, "."))
	if action == "drain" {
		return waitNative(r.Domain)
	}
	if action == "health" {
		return healthy("")
	}
	if action == "status" {
		return status(r.Domain)
	}
	if action == "serve" {
		if flags.NFlag() != 0 {
			if flags.NFlag() != 2 || r.Project == "" || *listeners == "" {
				return errors.New("use serve --project NAME --listeners JSON with native Go ingress")
			}
			return serveListeners(r.Project, *listeners)
		}
		return serve()
	}
	if action != "check" && action != "register" && action != "remove" && action != "list" {
		return fmt.Errorf("unknown command %q", action)
	}
	lock, err := acquire()
	if err != nil {
		return err
	}
	defer lock.Close()
	routes, err := readRoutes(false)
	if err != nil {
		return err
	}
	if action == "list" {
		return json.NewEncoder(os.Stdout).Encode(routes)
	}
	var next []route
	if *listeners != "" {
		if action != "register" && action != "check" || r.Listen != "" || r.Upstream != "" || r.Domain != "" {
			return errors.New("use --listeners with register or check and --project only")
		}
		next, err = syncListeners(routes, r.Project, *listeners, action == "register")
	} else {
		next, err = change(routes, r, action == "remove")
		if err == nil && action == "register" {
			err = r.probe()
		}
	}
	if err != nil {
		return err
	}
	if action != "check" {
		if err := apply(next); err != nil {
			return err
		}
	}
	return json.NewEncoder(os.Stdout).Encode(next)
}

// main returns failures to the caller without mixing diagnostics into JSON.
func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// probe verifies TCP reachability or UDP address resolution before publishing a route.
func (r route) probe() error {
	network := "tcp"
	if r.Listen != "" {
		proto, _, _ := strings.Cut(r.Listen, ":")
		network = proto + "4"
	}
	conn, err := net.DialTimeout(network, r.Upstream, 3*time.Second)
	if err != nil {
		return fmt.Errorf("upstream %s unreachable: %w", r.Upstream, err)
	}
	return conn.Close()
}

// syncListeners reconciles only the listeners declared by this deployment, in one snapshot.
func syncListeners(routes []route, project, raw string, probe bool) ([]route, error) {
	var desired map[string]string
	if !native() || !name.MatchString(project) || json.Unmarshal([]byte(raw), &desired) != nil || desired == nil {
		return nil, errors.New("expected native ingress, a project and a JSON listener map")
	}
	next := make([]route, 0, len(routes)+len(desired))
	for _, r := range routes {
		if r.Project == project && r.Managed && r.Listen != "" {
			continue
		}
		if _, exists := desired[r.Listen]; exists {
			return nil, fmt.Errorf("%s already registered by %s", r.Listen, r.Project)
		}
		next = append(next, r)
	}
	for key, dst := range desired {
		r := route{Project: project, Listen: key, Upstream: dst, Managed: true}
		if err := r.validate(); err != nil {
			return nil, err
		}
		if probe {
			if err := r.probe(); err != nil {
				return nil, err
			}
		}
		next = append(next, r)
	}
	return next, nil
}
