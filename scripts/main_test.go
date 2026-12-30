package main

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/goforj/ingress/scripts/internal/lab"
)

// invoke captures both streams so diagnostics cannot contaminate piped reports.
func invoke(t *testing.T, code int, args ...string) (string, string) {
	t.Helper()
	var out, stderr bytes.Buffer
	if got := run(t.Context(), args, &out, &stderr); got != code {
		t.Fatalf("%v: exit %d, want %d\nstdout: %s\nstderr: %s", args, got, code, out.String(), stderr.String())
	}
	return out.String(), stderr.String()
}

// TestHelp registers the complete command tree and requires no Docker or SSH access.
func TestHelp(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	root, errOut := invoke(t, 0, "--help")
	if errOut != "" || !strings.Contains(root, "./bench/run --report") {
		t.Fatal("missing offline quick start")
	}
	for _, name := range []string{"benchmark", "soak", "soak-report", "deploy", "deploy-report", "charts", "verify-release"} {
		if !strings.Contains(root, name+" ") {
			t.Errorf("missing command %s", name)
		}
		text, stderr := invoke(t, 0, name, "--help")
		if !strings.Contains(text, "./bench/run "+name) || strings.Contains(text, "<value>") || !strings.Contains(text, "Examples:") || stderr != "" {
			t.Errorf("%s help %q %q", name, text, stderr)
		}
	}
}

// TestExpandCases protects old command lines and positional data after a literal separator.
func TestExpandCases(t *testing.T) {
	for _, tc := range []struct{ args, want string }{
		{"--cases http tls api --seconds 2", "--cases http --cases tls --cases api --seconds 2"},
		{"deploy --cases smoke switch --bootstrap", "deploy --cases smoke --cases switch --bootstrap"},
		{"--cases tls --cases api", "--cases tls --cases api"},
		{"--cases --repeat 2", "--cases --repeat 2"},
		{"--cases=tls,api", "--cases=tls,api"},
		{"-- --cases alpha beta", "-- --cases alpha beta"},
	} {
		input := strings.Fields(tc.args)
		got := expandCases(input)
		if !slices.Equal(got, strings.Fields(tc.want)) || !slices.Equal(input, strings.Fields(tc.args)) {
			t.Errorf("expanded %q to %q", tc.args, got)
		}
	}
}

// TestUsageErrors ensures mistyped offline commands can never start a local trial.
func TestUsageErrors(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	for _, args := range [][]string{
		{"--report="}, {"--host="}, {"--compare="}, {"--report", "  "}, {"--unknown"},
		{"--cases", "api", "tls", "--clients", "5"}, {"--cases", "http", "http"},
		{"--cases", "api", "--report", "folder"}, {"--report", "folder", "--heap"},
		{"soak", "--minutes", "0"}, {"soak", "--image="}, {"soak", "--output="}, {"soak", "--driver="},
		{"soak-report", "  "}, {"soak-report", "missing", "--progress", "--record", "name"}, {"soak-report", "missing"},
		{"deploy", "--host", "lab", "--output", "  ", "--bootstrap"},
		{"deploy", "--host", "lab", "--output", "out", "--bootstrap", "--image="},
		{"deploy", "--host", "lab", "--output", "out", "--bootstrap", "--cases", "smoke", "smoke"},
		{"deploy-report"}, {"charts", "--not-a-flag"},
	} {
		out, errOut := invoke(t, 2, args...)
		if out != "" || !strings.Contains(errOut, "--help") {
			t.Errorf("diagnostics for %v: %q, %q", args, out, errOut)
		}
	}
}

// TestReplayExitCodes verifies the default operation, failed trials, and bad inputs
// from outside the checkout, including caller-relative paths.
func TestReplayExitCodes(t *testing.T) {
	root := lab.Root()
	t.Setenv("INGRESS_ROOT", root)
	t.Setenv("PATH", t.TempDir())
	scratch := t.TempDir()
	t.Chdir(scratch)
	for _, tc := range []struct {
		source, dest string
		code         int
	}{
		{"records/unified", "passed", 0}, {"observations/unified-workloads", "failed", 1},
	} {
		dir := filepath.Join(root, "bench", tc.source)
		if err := os.CopyFS(tc.dest, os.DirFS(dir)); err != nil {
			t.Fatal(err)
		}
		out, errOut := invoke(t, tc.code, "--report", tc.dest)
		if !strings.Contains(out, "Report "+tc.dest+"/report.md") || !strings.Contains(out, "Traefik") || errOut != "" {
			t.Fatalf("out=%q, err=%q", out, errOut)
		}
		if strings.Contains(out, "FAIL") != (tc.code == 1) {
			t.Error("failed workload marker does not match exit status")
		}
		for _, name := range []string{"results.csv", "report.md"} {
			want, err := os.ReadFile(filepath.Join(dir, name))
			if err != nil {
				t.Fatal(err)
			}
			got, err := os.ReadFile(filepath.Join(tc.dest, name))
			if err != nil || !bytes.Equal(want, got) {
				t.Errorf("replay changed %s: %v", name, err)
			}
		}
	}
	out, errOut := invoke(t, 1, "--report", "missing")
	if out != "" || !strings.Contains(errOut, "plan.json") {
		t.Errorf("missing plan diagnostic %q %q", out, errOut)
	}
}

// TestChartsCheck keeps the command read-only even when a derived file is stale.
func TestChartsCheck(t *testing.T) {
	root := lab.Root()
	clone := t.TempDir()
	for _, name := range []string{"bench", "docs", "docs/images"} {
		if err := os.Mkdir(filepath.Join(clone, name), 0700); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"bench/records", "bench/soaks", "bench/observations"} {
		if err := os.Symlink(filepath.Join(root, name), filepath.Join(clone, name)); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"bench/README.md", "BENCHMARKS.md"} {
		content, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(clone, name), content, 0600); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("INGRESS_ROOT", clone)
	out, errOut := invoke(t, 1, "charts", "--check")
	if out != "" || !strings.Contains(errOut, "Stale docs/images/throughput.svg") {
		t.Errorf("unexpected diff %q, %q", out, errOut)
	}
	if _, err := os.Stat(filepath.Join(clone, "docs/images/throughput.svg")); !os.IsNotExist(err) {
		t.Fatal("check wrote the missing chart")
	}
}
