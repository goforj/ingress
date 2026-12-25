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

// route binds a Project to its single public hostname and private Docker alias.
type route struct {
	Project  string `json:"project"`
	Domain   string `json:"domain"`
	Upstream string `json:"upstream"`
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

// validate restricts upstream destinations to a Docker service name and TCP port.
func (r route) validate() error {
	if !name.MatchString(r.Project) {
		return errors.New("provide a lowercase --project name")
	}
	if !domain(r.Domain) {
		return errors.New("provide a DNS name with --domain")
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

// change keeps domain reservations unique and requires both identifiers for removal.
func change(routes []route, r route, remove bool) ([]route, error) {
	if !name.MatchString(r.Project) || !domain(r.Domain) {
		return nil, errors.New("provide --project and --domain")
	}
	if !remove {
		if err := r.validate(); err != nil {
			return nil, err
		}
	}
	next := make([]route, 0, len(routes)+1)
	for _, old := range routes {
		if old.Domain == r.Domain && old.Project != r.Project {
			return nil, fmt.Errorf("%s is already routed by %s", old.Domain, old.Project)
		}
		if old.Project != r.Project {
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
	flags.StringVar(&r.Project, "project", "", "Project that owns the route")
	flags.StringVar(&r.Domain, "domain", "", "public DNS name")
	flags.StringVar(&r.Upstream, "upstream", "", "Docker alias and port")
	if err := flags.Parse(args[1:]); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return errors.New("unexpected positional arguments")
	}
	r.Domain = strings.ToLower(strings.TrimSuffix(r.Domain, "."))
	if action == "health" {
		return healthy("")
	}
	if action == "status" {
		return status(r.Domain)
	}
	if action == "serve" {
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
	next, err := change(routes, r, action == "remove")
	if err != nil {
		return err
	}
	if action == "register" {
		conn, err := net.DialTimeout("tcp", r.Upstream, 3*time.Second)
		if err != nil {
			return fmt.Errorf("upstream unreachable: %w", err)
		}
		conn.Close()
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
