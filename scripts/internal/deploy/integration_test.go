package deploy

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"reflect"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/goforj/ingress/scripts/internal/lab"
)

// TestServeOwnership checks private issuer and proxy lifetimes without Docker or retry delays.
func TestServeOwnership(t *testing.T) {
	failure := errors.New("injected Docker failure")
	for _, mode := range []string{"issuer-only", "go", "release", "issuer-copy", "issuer-start", "edge-copy", "edge-start"} {
		t.Run(mode, func(t *testing.T) {
			root := t.TempDir()
			calls := [][]string{}
			removed := []string{}
			created := 0
			r := runner{ctx: context.Background(), out: io.Discard}
			r.invoke = func(_ string, _ []string, args ...string) (string, error) {
				calls = append(calls, append([]string{}, args...))
				if args[0] != "docker" {
					t.Fatalf("unexpected executable: %v", args)
				}
				switch args[1] {
				case "create":
					created++
					if created == 1 {
						return "issuer-owned", nil
					}
					return "edge-owned", nil
				case "cp":
					if strings.Contains(args[2], "issuer-owned:") {
						return "", write(args[3], "test CA")
					}
					if mode == "issuer-copy" && strings.HasSuffix(args[3], ":/etc/caddy/Caddyfile") {
						return "", failure
					}
					if mode == "edge-copy" && args[3] == "edge-owned:/etc/" {
						return "", failure
					}
				case "start":
					if mode == "issuer-start" && args[2] == "issuer-owned" || mode == "edge-start" && args[2] == "edge-owned" {
						return "", failure
					}
				case "rm":
					removed = append(removed, args[3])
				default:
					t.Fatalf("unexpected Docker operation: %v", args)
				}
				return "", nil
			}
			stack := &cleanup{}
			image, variant := "trusted-image", "go"
			if mode == "issuer-only" {
				image = ""
			}
			if mode == "release" {
				variant = "release"
			}
			issuer, edge, cert, err := r.serve(stack, root, "private-edge", image, variant)
			failed := strings.Contains(mode, "copy") || strings.Contains(mode, "start")
			if failed {
				if !errors.Is(err, failure) {
					t.Fatalf("got %v", err)
				}
			} else {
				if err != nil {
					t.Fatal(err)
				}
				wantEdge := "edge-owned"
				if image == "" {
					wantEdge = ""
				}
				if issuer != "issuer-owned" || edge != wantEdge || cert != filepath.Join(root, "ingress/ca.pem") {
					t.Fatal(issuer, edge, cert)
				}
			}
			if err = stack.close(); err != nil {
				t.Fatal(err)
			}
			wantRemoved := []string{"issuer-owned"}
			if created == 2 {
				wantRemoved = []string{"edge-owned", "issuer-owned"}
			}
			if !reflect.DeepEqual(removed, wantRemoved) {
				t.Fatal(removed, wantRemoved)
			}
			wantIssuer := []string{"docker", "create", "--network", "private-edge", "--network-alias", "issuer.lab.test", "--cpus", "0.5", "--memory", "128m", lab.Caddy}
			if !reflect.DeepEqual(calls[0], wantIssuer) {
				t.Fatal(calls[0])
			}
			for _, args := range calls {
				if args[1] == "create" && slices.Contains(args, "forj-ingress") {
					owner := "go-v1"
					if variant == "release" {
						owner = "nginx-v1"
					}
					expected := []string{"docker", "create", "--name", "forj-ingress", "--label", "dev.goforj.proxy=" + owner}
					expected = append(expected, proxyOptions("private-edge")...)
					expected = append(expected, image)
					if !reflect.DeepEqual(args, expected) {
						t.Fatal(args, expected)
					}
					if slices.Contains(args, "-p") {
						t.Fatal("proxy published host ports")
					}
				}
			}
		})
	}
}

// TestStaticProxyOwnership checks both App networks and reverse cleanup after readiness failure.
func TestStaticProxyOwnership(t *testing.T) {
	for _, engine := range controls {
		for _, ready := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s/ready=%t", engine, ready), func(t *testing.T) {
				root := t.TempDir()
				projects := map[string]string{"shop": "shop-owned", "ledger": "ledger-owned"}
				calls := [][]string{}
				removed := []string{}
				created := 0
				r := runner{ctx: context.Background(), out: io.Discard}
				r.invoke = func(_ string, _ []string, args ...string) (string, error) {
					calls = append(calls, append([]string{}, args...))
					if args[0] == "openssl" {
						return "", nil
					}
					if args[0] != "docker" {
						t.Fatalf("unexpected command %v", args)
					}
					switch args[1] {
					case "network":
						switch args[2] {
						case "create":
							if args[3] != "--internal" {
								t.Fatal(args)
							}
							return "network-owned", nil
						case "connect":
							if args[4] != "edge-owned" {
								t.Fatal(args)
							}
						case "rm":
							removed = append(removed, args[3])
						default:
							t.Fatalf("unexpected network operation %v", args)
						}
					case "create":
						created++
						if created == 1 {
							return "edge-owned", nil
						}
						return "probe-owned", nil
					case "wait":
						if args[2] != "probe-owned" {
							t.Fatal(args)
						}
						if ready {
							return "0", nil
						}
						return "7", nil
					case "rm":
						removed = append(removed, args[3])
					case "cp", "start":
					default:
						t.Fatalf("unexpected Docker operation %v", args)
					}
					return "", nil
				}
				stack := &cleanup{}
				route, err := r.staticProxy(stack, root, projects, engine)
				if ready {
					if err != nil || route.net != "network-owned" || route.edge != "edge-owned" || route.cert != filepath.Join(root, engine, "cert.pem") {
						t.Fatal(route, err)
					}
				} else if err == nil || !strings.Contains(err.Error(), "did not route both Apps") {
					t.Fatal(err)
				}
				if err = stack.close(); err != nil {
					t.Fatal(err)
				}
				if !reflect.DeepEqual(removed, []string{"probe-owned", "edge-owned", "network-owned"}) {
					t.Fatal(removed)
				}
				connections := [][]string{}
				probeCopied, probeStarted := false, false
				for _, args := range calls {
					if args[0] != "docker" {
						continue
					}
					if args[1] == "network" && args[2] == "connect" {
						connections = append(connections, args)
					}
					if args[1] == "create" {
						if !slices.Contains(args, "network-owned") || slices.Contains(args, "-p") {
							t.Fatal(args)
						}
					}
					if args[1] == "cp" && args[3] == "probe-owned:/root.crt" {
						probeCopied = true
					}
					if reflect.DeepEqual(args, []string{"docker", "start", "-a", "probe-owned"}) {
						probeStarted = true
					}
				}
				want := [][]string{
					{"docker", "network", "connect", "shop-owned-ingress", "edge-owned"},
					{"docker", "network", "connect", "ledger-owned-ingress", "edge-owned"},
				}
				if !reflect.DeepEqual(connections, want) || !probeCopied || !probeStarted {
					t.Fatal(connections, probeCopied, probeStarted)
				}
			})
		}
	}
}

// TestAuditWritesRestart checks independently captured receipt sets around a production restart.
func TestAuditWritesRestart(t *testing.T) {
	failure := errors.New("down failed")
	for _, mode := range []string{"intact", "changed", "down-failed"} {
		t.Run(mode, func(t *testing.T) {
			root := t.TempDir()
			ids := []string{}
			for id := range expectedIDs() {
				ids = append(ids, id)
			}
			sort.Strings(ids)
			reads := 0
			operations := []string{}
			r := runner{ctx: context.Background(), out: io.Discard}
			r.invoke = func(dir string, _ []string, args ...string) (string, error) {
				if args[0] == "forj" {
					if dir != filepath.Join(root, "shop") || len(args) != 4 || !reflect.DeepEqual(args[:3], []string{"forj", "use", "production"}) {
						t.Fatal(dir, args)
					}
					operations = append(operations, args[3])
					if mode == "down-failed" {
						return "", failure
					}
					return "", nil
				}
				if args[0] != "docker" || args[1] != "exec" || args[2] != "issuer-owned" {
					t.Fatal(args)
				}
				url := args[len(args)-1]
				if strings.HasSuffix(url, "/hello") {
					operations = append(operations, "probe")
					return "shop-v1", nil
				}
				want := []string{"docker", "exec", "issuer-owned", "curl", "-fsS", "--max-time", "10", "--cacert", caPath, "https://shop.lab.test/api/v1/receipts"}
				if !reflect.DeepEqual(args, want) {
					t.Fatal(args)
				}
				reads++
				operations = append(operations, "receipts")
				if mode == "changed" && reads == 2 {
					return strings.Join(append(append([]string{}, ids[1:]...), ids[1], "unexpected"), "\n"), nil
				}
				return strings.Join(ids, "\n"), nil
			}
			records, err := r.auditWrites(root, "issuer-owned")
			if mode == "down-failed" {
				if !errors.Is(err, failure) || reads != 1 || !reflect.DeepEqual(operations, []string{"receipts", "down"}) {
					t.Fatal(records, err, operations)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(operations, []string{"receipts", "down", "up", "probe", "receipts"}) {
				t.Fatal(operations)
			}
			if !reflect.DeepEqual(records["deployed"], reconcile(ids)) {
				t.Fatal(records)
			}
			if mode == "intact" {
				if !verified(records) {
					t.Fatal(records)
				}
			} else {
				after := records["recreated"]
				if verified(records) || after.Duplicates != 1 || !reflect.DeepEqual(after.Missing, []string{ids[0]}) || !reflect.DeepEqual(after.Unexpected, []string{"unexpected"}) {
					t.Fatal(records)
				}
			}
		})
	}
}

// TestDeployAppInvocation keeps bootstrap environment and caller paths confined to one CLI call.
func TestDeployAppInvocation(t *testing.T) {
	for _, explicit := range []bool{false, true} {
		t.Run(fmt.Sprint(explicit), func(t *testing.T) {
			root := filepath.Join("caller-relative", "fixture")
			var env []string
			if explicit {
				env = []string{"PATH=private-helper", "LAB_HOST=ssh://docker@lab"}
			}
			calls := 0
			r := runner{ctx: context.Background(), env: []string{"DOCKER_HOST=ssh://docker@lab"}, out: io.Discard}
			r.invoke = func(dir string, gotEnv []string, args ...string) (string, error) {
				calls++
				if dir != filepath.Join(root, "shop") || !reflect.DeepEqual(gotEnv, env) || !reflect.DeepEqual(
					args,
					[]string{"forj", "deploy", "--host", "docker@lab", "--domain", "shop.lab.test", "--no-interaction", "--json"},
				) {
					t.Fatal(dir, gotEnv, args)
				}
				return `{"proxy":"GoForj Ingress"}`, nil
			}
			result, err := r.deployApp("docker@lab", root, "shop", env)
			if err != nil || result != `{"proxy":"GoForj Ingress"}` || calls != 1 {
				t.Fatal(result, err, calls)
			}
			if !reflect.DeepEqual(r.env, []string{"DOCKER_HOST=ssh://docker@lab"}) {
				t.Fatal("runner environment changed")
			}
		})
	}
}
