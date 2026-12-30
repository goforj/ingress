package lab

import (
	"errors"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// TestRoot checks discovery in package tests, launchers and bare worker folders.
func TestRoot(t *testing.T) {
	t.Setenv("INGRESS_ROOT", "")
	repo := Root()
	if _, err := os.Stat(filepath.Join(Bench(), "go.mod")); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	t.Chdir(dir)
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if Root() != wd {
		t.Fatalf("scratch root = %q", Root())
	}
	t.Setenv("INGRESS_ROOT", repo)
	if Root() != repo {
		t.Fatal("launcher lost the checkout")
	}
}

// TestDriverEnv preserves each developer's isolated build cache and Docker host.
func TestDriverEnv(t *testing.T) {
	const cache = "GOCACHE=/custom/cache"
	const host = "DOCKER_HOST=ssh://lab"
	base := []string{"GOOS=darwin", "GOARCH=amd64", "CGO_ENABLED=1", "GOWORK=auto", cache, host}
	got := DriverEnv(base, "arm64")
	want := []string{cache, host, "GOOS=linux", "GOARCH=arm64", "CGO_ENABLED=0", "GOWORK=off"}
	if !slices.Equal(got, want) || base[0] != "GOOS=darwin" {
		t.Fatalf("build environment = %q, original = %q", got, base)
	}
}

// TestRecordPath protects both existing records and dangling symlinks from promotion.
func TestRecordPath(t *testing.T) {
	root := t.TempDir()
	for _, bad := range []string{"", ".", "..", "../run", "a/b", "a\\b", "a b", "a\n", "_foo", "-a", "x.md"} {
		if _, err := RecordPath(root, bad); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
	const name = "Run_1-test"
	dest, err := RecordPath(root, name)
	if err != nil || dest != filepath.Join(root, name) {
		t.Fatalf("dest = %q, %v", dest, err)
	}
	if err := os.Mkdir(dest, 0755); err != nil {
		t.Fatal(err)
	}
	if _, err := RecordPath(root, name); err == nil {
		t.Fatal("accepted existing record")
	}
	if err := os.Symlink("missing", filepath.Join(root, "broken")); err != nil {
		t.Fatal(err)
	}
	if _, err := RecordPath(root, "broken"); err == nil {
		t.Fatal("accepted dangling symlink")
	}
	path := filepath.Join(root, "file")
	if err := os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := RecordPath(path, "run"); err == nil {
		t.Fatal("ignored inaccessible parent")
	}
}

// TestStatistics checks rounding, separators and non-mutating trial aggregation.
func TestStatistics(t *testing.T) {
	for _, tc := range []struct {
		n      float64
		places int
		want   string
	}{
		{0, 2, "0.00"}, {999.5, 0, "1,000"}, {2000.5, 0, "2,000"},
		{-1234.25, 2, "-1,234.25"}, {111222333, 0, "111,222,333"}, {0.125, 2, "0.12"},
	} {
		if got := Number(tc.n, tc.places); got != tc.want {
			t.Errorf("Number(%v,%d) = %q", tc.n, tc.places, got)
		}
	}
	v := []float64{4, 1, 3, 2}
	if Median(v) != 2.5 || Median(v[:3]) != 3 || !math.IsNaN(Median(nil)) || v[0] != 4 {
		t.Fatalf("bad median for %v", v)
	}
}

// TestUsageError distinguishes invalid settings from a failed benchmark.
func TestUsageError(t *testing.T) {
	err := Usagef("invalid count %d", 0)
	var usage *UsageError
	if !errors.As(err, &usage) || usage.Error() != "invalid count 0" || errors.Is(err, ErrFailed) {
		t.Fatal(err)
	}
}

// TestControls checks the HTTPS redirect and the standalone HTTP fixture separately.
func TestControls(t *testing.T) {
	for _, mode := range []string{"tcp", "udp", "hold", "hold50k"} {
		if !slices.Equal(Engines(mode), []string{"go", "traefik", "nginx"}) {
			t.Errorf("unexpected %s controls", mode)
		}
	}
	for i, key := range Engines("api") {
		if Label(key) != []string{"GoForj", "Traefik", "Caddy", "NGINX"}[i] {
			t.Errorf("unexpected label for %s", key)
		}
	}
	if Label("historical") != "historical" {
		t.Fatal("lost old engine name")
	}
	for _, pin := range []string{Traefik, Caddy, Nginx} {
		if !regexp.MustCompile(`^[a-z]+:[a-z0-9.-]+@sha256:[a-f0-9]{64}$`).MatchString(pin) {
			t.Errorf("unusable control image %q", pin)
		}
	}
	for _, native := range []bool{false, true} {
		http, https := "8080", "8443"
		if native {
			http, https = "80", "443"
		}
		file, body, args := Control("caddy", native)
		if file != "Caddyfile" || !strings.Contains(body, "http://:"+http+" {") || !strings.Contains(body, "https://:"+https+" {") || strings.Contains(body, "redir ") != native || !slices.Contains(args, "/Caddyfile") {
			t.Fatalf("Caddy settings: %s, %s, %v", file, body, args)
		}
		file, body, args = Control("traefik", native)
		if file != "routes.yml" || !strings.Contains(body, "Host(`fixture.test`)") || !slices.Contains(args, "--entrypoints.secure.address=:"+https) || strings.Contains(strings.Join(args, " "), "redirections") != native {
			t.Fatalf("Traefik settings: %s, %s, %v", file, body, args)
		}
	}
}
