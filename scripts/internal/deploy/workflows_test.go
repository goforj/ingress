package deploy

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"goforj.dev/command"
)

// TestCommandValidation checks every incompatible combination without lab operations.
func TestCommandValidation(t *testing.T) {
	base := func() Command {
		return Command{Host: "docker@lab", Variant: "go", Image: "local", Output: filepath.Join(t.TempDir(), "out"), Cases: []string{"ramp", "switch", "pressure"}}
	}
	tests := []struct {
		name string
		edit func(*Command)
		want string
	}{
		{"source required", func(c *Command) { c.Image = "" }, "exactly one"},
		{"source exclusive", func(c *Command) { c.Bootstrap = true }, "exactly one"},
		{"bootstrap go", func(c *Command) { c.Image = ""; c.Bootstrap = true; c.Variant = "release" }, "requires --variant go"},
		{"host required", func(c *Command) { c.Host = "" }, "required"},
		{"output required", func(c *Command) { c.Output = "" }, "required"},
		{"variant", func(c *Command) { c.Variant = "pooled" }, "invalid variant"},
		{"existing output", func(c *Command) { c.Output = filepath.Dir(c.Output) }, "new output"},
		{"duplicate", func(c *Command) { c.Cases = []string{"ramp", "ramp"} }, "distinct cases"},
		{"no cases", func(c *Command) { c.Cases = nil }, "at least one"},
		{"unknown case", func(c *Command) { c.Cases = []string{"unknown"} }, "unknown deployment case"},
		{"database alone", func(c *Command) { c.Cases = []string{"sqlite", "ramp"} }, "one database"},
		{"database controls", func(c *Command) { c.Cases = []string{"postgres"}; c.Controls = true }, "one database"},
		{"switch controls", func(c *Command) { c.Cases = []string{"switch"}; c.Controls = true }, "only managed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := base()
			tt.edit(&c)
			e := c.validate()
			if e == nil || !strings.Contains(e.Error(), tt.want) {
				t.Fatalf("got %v, want %s", e, tt.want)
			}
		})
	}
	for _, name := range []string{"drain", "rollback-drain", "sqlite-drain", "postgres-drain"} {
		for _, mode := range []string{"release", "controls", "multiple"} {
			t.Run(name+mode, func(t *testing.T) {
				c := base()
				c.Cases = []string{name}
				switch mode {
				case "release":
					c.Variant = "release"
				case "controls":
					c.Controls = true
				case "multiple":
					c.Cases = append(c.Cases, "ramp")
				}
				if e := c.validate(); e == nil || !strings.Contains(e.Error(), "run "+name+" alone") {
					t.Fatal(e)
				}
			})
		}
	}
	for _, host := range []string{"--help", "ssh://lab", "docker@lab/path", "docker@lab?x=y", "docker@lab\n-oProxyCommand=bad", "docker@lab;bad"} {
		c := base()
		c.Host = host
		if e := c.validate(); e == nil {
			t.Fatalf("accepted host %q", host)
		}
	}
	for _, host := range []string{"docker@lab", "lab", "docker@10.10.0.1:2222", "docker@[::1]:22"} {
		c := base()
		c.Host = host
		if e := c.validate(); e != nil {
			t.Fatalf("rejected host %q: %v", host, e)
		}
	}
	for _, image := range []string{"--help", "local image", "local\nimage"} {
		c := base()
		c.Image = image
		if e := c.validate(); e == nil {
			t.Fatalf("accepted image %q", image)
		}
	}
}

// TestReserveOutput prevents concurrent invocations from sharing evidence directories.
func TestReserveOutput(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "output")
	if e := reserveOutput(path); e != nil {
		t.Fatal(e)
	}
	marker := filepath.Join(path, "keep")
	if e := write(marker, "original"); e != nil {
		t.Fatal(e)
	}
	if e := reserveOutput(path); e == nil {
		t.Fatal("reused an existing directory")
	}
	text, e := read(marker)
	if e != nil || text != "original" {
		t.Fatal(text, e)
	}
	link := filepath.Join(t.TempDir(), "link")
	if e = os.Symlink(filepath.Join(t.TempDir(), "missing"), link); e != nil {
		t.Fatal(e)
	}
	if e = reserveOutput(link); e == nil {
		t.Fatal("reused a dangling symlink")
	}
}

// TestCommandHelp proves both commands expose their runnable entry points without side effects.
func TestCommandHelp(t *testing.T) {
	app := command.New("bench")
	app.Add(&Command{})
	app.Add(&ReplayCommand{})
	for _, args := range [][]string{{"deploy", "--help"}, {"deploy-report", "--help"}} {
		if e := app.Run(context.Background(), args); e != nil {
			t.Fatal(e)
		}
	}
}

// TestPrivateBootstrapLaunch rejects altered targets and records only private Docker creation.
func TestPrivateBootstrapLaunch(t *testing.T) {
	folder := t.TempDir()
	image := "sha256:" + strings.Repeat("a", 64)
	args := []string{
		"--host", "ssh://lab", "run", "-d", "--pull=never", "--name", "forj-ingress", "--label",
		"dev.goforj.proxy=go-v1", "--restart", "unless-stopped", "-p", "80:80", "-p", "443:443", "-v",
		"forj-ingress-data:/data", "-v", "/etc/forj:/etc/forj:ro", "--stop-timeout", "35", image,
	}
	calls := [][]string{}
	r := runner{ctx: context.Background(), out: io.Discard, invoke: func(_ string, _ []string, args ...string) (string, error) {
		calls = append(calls, append([]string{}, args...))
		return "edge", nil
	}}
	options, _ := json.Marshal(proxyOptions("private-network"))
	for _, bad := range [][]string{
		append([]string{"--host", "ssh://other"}, args[2:]...),
		append(append([]string{}, args[:len(args)-1]...), "latest"),
		append(append([]string{}, args[:len(args)-1]...), "-p", "9000:9000", image),
		{"--host", "ssh://lab", "run", "--name=forj-ingress", image},
		append(append([]string{}, args[:len(args)-1]...), "--label", "dev.goforj.ingress.variant=pooled", image),
	} {
		if e := adapterLaunch(&r, bad, folder, "/bin/docker", "ssh://lab", string(options)); e == nil {
			t.Fatal("unexpected managed launch accepted")
		}
		if len(calls) > 0 {
			t.Fatal("invalid launch executed Docker")
		}
	}
	if e := adapterLaunch(&r, args, folder, "/bin/docker", "ssh://lab", string(options)); e != nil {
		t.Fatal(e)
	}
	if len(calls) != 3 || !reflect.DeepEqual(calls[0][:4], []string{"/bin/docker", "--host", "ssh://lab", "create"}) {
		t.Fatal(calls)
	}
	if slices.Contains(calls[0], "-p") || slices.Contains(calls[0], "forj-ingress-data:/data") || !slices.Contains(calls[0], "/data") || !slices.Contains(calls[0], "private-network") {
		t.Fatal(calls[0])
	}
	if !reflect.DeepEqual(calls[1], []string{"/bin/docker", "--host", "ssh://lab", "cp", filepath.Join(filepath.Dir(folder), "ingress"), "edge:/etc/"}) {
		t.Fatal(calls[1])
	}
	if text, e := read(filepath.Join(folder, "edge.id")); e != nil || text != "edge" {
		t.Fatal(text, e)
	}
	var launch []string
	if e := readJSON(filepath.Join(folder, "launch.json"), &launch); e != nil || !reflect.DeepEqual(launch, args[2:]) {
		t.Fatal(launch, e)
	}
}

// TestAdapterRecordsOwnershipBeforeCopyFailure preserves cleanup evidence on partial bootstrap.
func TestAdapterRecordsOwnershipBeforeCopyFailure(t *testing.T) {
	folder := t.TempDir()
	args := []string{
		"--host", "ssh://lab", "run", "-d", "--pull=never", "--name", "forj-ingress", "--label",
		"dev.goforj.proxy=go-v1", "--restart", "unless-stopped", "-p", "80:80", "-p", "443:443", "-v",
		"forj-ingress-data:/data", "-v", "/etc/forj:/etc/forj:ro", "--stop-timeout", "35",
		"sha256:" + strings.Repeat("b", 64),
	}
	failure := errors.New("copy failed")
	r := runner{ctx: context.Background(), out: io.Discard, invoke: func(_ string, _ []string, args ...string) (string, error) {
		if slices.Contains(args, "cp") {
			return "", failure
		}
		return "edge", nil
	}}
	if e := adapterLaunch(&r, args, folder, "/bin/docker", "ssh://lab", `[]`); !errors.Is(e, failure) {
		t.Fatal(e)
	}
	if text, e := read(filepath.Join(folder, "edge.id")); e != nil || text != "edge" {
		t.Fatal("missing ownership evidence", e)
	}
}

// TestCleanupRemovesOnlyProjectTags protects shared image IDs and unrelated networks.
func TestCleanupRemovesOnlyProjectTags(t *testing.T) {
	root := t.TempDir()
	compose := filepath.Join(root, "deploy/production/compose.yaml")
	if e := os.MkdirAll(filepath.Dir(compose), 0700); e != nil {
		t.Fatal(e)
	}
	if e := write(compose, ""); e != nil {
		t.Fatal(e)
	}
	removed := []string{}
	r := runner{invoke: func(_ string, _ []string, args ...string) (string, error) {
		if args[1] == "image" && args[2] == "ls" {
			if slices.Contains(args, "--format") {
				return "shop-app:latest\nshop-migrate_app:latest\nmanual:latest\nshop-preview:v3", nil
			}
			return "unused\nunused", nil
		}
		if args[1] == "image" && args[2] == "rm" {
			removed = append(removed, args[len(args)-1])
		}
		if args[1] == "network" && args[2] == "ls" {
			return "owned\nother", nil
		}
		if args[1] == "network" && args[2] == "inspect" {
			if args[len(args)-1] == "owned" {
				return "shop-ingress", nil
			}
			return "manual", nil
		}
		if args[1] == "network" && args[2] == "rm" {
			removed = append(removed, args[len(args)-1])
		}
		return "", nil
	}}
	if e := r.removeApp(root, "shop"); e != nil {
		t.Fatal(e)
	}
	if !reflect.DeepEqual(removed, []string{"shop-app:latest", "shop-migrate_app:latest", "unused", "owned"}) {
		t.Fatal(removed)
	}
	order := []int{}
	stack := cleanup{}
	failure := errors.New("cleanup failed")
	stack.add(func() error { order = append(order, 1); return nil })
	stack.add(func() error { order = append(order, 2); return failure })
	if e := stack.close(); !errors.Is(e, failure) || !reflect.DeepEqual(order, []int{2, 1}) {
		t.Fatal(e, order)
	}
}

// TestReceiptScaffoldAndStreaming checks generation against both checked-in handler templates.
func TestReceiptScaffoldAndStreaming(t *testing.T) {
	root := t.TempDir()
	folder := filepath.Join(root, "migrations/app/default")
	if e := os.MkdirAll(folder, 0700); e != nil {
		t.Fatal(e)
	}
	r := runner{invoke: func(_ string, _ []string, args ...string) (string, error) {
		if args[0] == "forj" {
			return "", write(filepath.Join(folder, "1_"+args[2]+".go"), "Up {\n// New table\n}\n// Down reverses\nDown {\n// New table\n}")
		}
		return "", nil
	}}
	controller := filepath.Join(root, "controller.go")
	if e := r.initializeReceipts(root, controller, "shop1"); e != nil {
		t.Fatal(e)
	}
	if e := r.expandReceipts(root); e != nil {
		t.Fatal(e)
	}
	text, e := read(controller)
	if e != nil || !strings.Contains(text, "example.com/shop1/internal/resources/database") {
		t.Fatal(text, e)
	}
	for _, name := range []string{"create_receipts", "add_note"} {
		text, e := read(filepath.Join(folder, "1_"+name+".go"))
		if e != nil || strings.Contains(text, "// New table") {
			t.Fatal(text, e)
		}
	}
	sources := []string{`"net/http"` + "\n" + `"time"` + "\n" + `web.NewRoute(http.MethodGet, "/hello", c.Hello),`, text}
	for _, source := range sources {
		if e = write(controller, source); e != nil {
			t.Fatal(e)
		}
		if e = addStream(controller, "shop"); e != nil {
			t.Fatal(e)
		}
		text, e = read(controller)
		if e != nil || strings.Count(text, `"time"`) != 1 || strings.Count(text, `"fmt"`) != 1 || !strings.Contains(text, `"/stream", c.Stream`) || !strings.Contains(text, `const version = "shop-v1"`) {
			t.Fatal(text, e)
		}
	}
	if e = write(controller, "changed layout"); e != nil {
		t.Fatal(e)
	}
	if e = addStream(controller, "shop"); e == nil {
		t.Fatal("unexpected controller accepted")
	}
	if e = write(filepath.Join(folder, "1_add_note.go"), "changed layout"); e != nil {
		t.Fatal(e)
	}
	r.invoke = func(string, []string, ...string) (string, error) { return "", nil }
	if e = r.expandReceipts(root); e == nil || !strings.Contains(e.Error(), "unexpected migration scaffold") {
		t.Fatal(e)
	}
}

// TestDeadlineDiagnostics requires destination and retry hints for current draining cases.
func TestDeadlineDiagnostics(t *testing.T) {
	deadline := "requests still active on shop.lab.test"
	destination := "HTTPS for shop.lab.test points to shop-production-handoff."
	guidance := "Leave both containers in place and retry the same command"
	failure := fmt.Errorf("exit 1")
	if e := checkDeadline("", deadline, failure, "shop-production", "drain"); e != nil {
		t.Fatal(e)
	}
	for _, text := range []string{deadline, deadline + destination, deadline + guidance} {
		if e := checkDeadline("", text, failure, "shop-production", "sqlite-drain"); e == nil {
			t.Fatal("missing guidance accepted")
		}
	}
	for _, name := range []string{"postgres-drain", "rollback-drain"} {
		stdout := ""
		if name == "rollback-drain" {
			stdout = "Restoring shop\n"
		}
		retry, wrong := "forj deploy", "forj deploy:rollback"
		if name == "rollback-drain" {
			retry, wrong = wrong, retry
		}
		for _, hint := range []string{guidance, "Leave both containers in place and retry " + retry + " after active requests finish"} {
			if e := checkDeadline(stdout, deadline+"\n"+destination+" "+hint, failure, "shop-production", name); e != nil {
				t.Fatal(e)
			}
		}
		if e := checkDeadline(stdout, deadline+"\n"+destination+" retry "+wrong+" after active requests finish", failure, "shop-production", name); e == nil {
			t.Errorf("%s allowed an unsafe retry with %s", name, wrong)
		}
	}
	if e := checkDeadline("", deadline+destination+guidance, nil, "shop-production", "postgres-drain"); e == nil {
		t.Fatal("successful attempt accepted as deadline")
	}
}

// TestControlConfigurations preserves HTTP/2, unbuffered proxying, and both App upstreams.
func TestControlConfigurations(t *testing.T) {
	projects := map[string]string{"shop": "shop-test", "ledger": "ledger-test"}
	for _, engine := range controls {
		text, _, args, e := controlConfig(projects, engine)
		if e != nil {
			t.Fatal(e)
		}
		for _, project := range projects {
			if !strings.Contains(text, project+"-web:3000") {
				t.Fatal(text)
			}
		}
		if slices.Contains(args, "-p") {
			t.Fatal("control publishes host ports")
		}
		if engine == "nginx" && (!strings.Contains(text, "http2 on;") || !strings.Contains(text, "proxy_buffering off;")) {
			t.Fatal(text)
		}
	}
	if _, _, _, e := controlConfig(projects, "unexpected"); e == nil {
		t.Fatal("unknown engine accepted")
	}
}
