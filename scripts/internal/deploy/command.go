package deploy

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/goforj/ingress/scripts/internal/lab"
	"goforj.dev/command"
)

// Command runs deployment workloads on an explicitly selected isolated Docker host.
type Command struct {
	Host      string
	Variant   string
	Image     string
	Bootstrap bool
	Output    string
	Cases     []string
	Controls  bool
}

// Define documents the deployment workload options and case names.
func (c *Command) Define(cmd *command.Command) {
	cmd.Name("deploy").Summary("Exercise two disposable Apps on a dedicated Docker host")
	cmd.Description("Deploy two test Apps on a dedicated Docker host. Choose --bootstrap or --image and a new --output directory.")
	cmd.Example("Test the CLI-selected proxy", "./bench/run deploy --host docker@lab --bootstrap --output /tmp/deploy-run --cases smoke")
	cmd.Example("Compare static controls", "./bench/run deploy --host docker@lab --image forj-ingress:dev --output /tmp/deploy-comparison --controls")
	cmd.Flag(&c.Host).Placeholder("user@host").Required().Help("Dedicated user@host with Linux Docker and Compose")
	cmd.Flag(&c.Variant).Placeholder("family").Default("go").In("go", "release").Help("Managed Go proxy or historical NGINX image family")
	cmd.Flag(&c.Image).Placeholder("image").Validate(lab.NonEmpty).Help("Trusted image already installed on the remote Docker daemon")
	cmd.Flag(&c.Bootstrap).Help("Let forj select and build its default Go proxy on a fresh host")
	cmd.Flag(&c.Output).Placeholder("dir").Required().Validate(lab.NonEmpty).Help("New directory for workload evidence and environment metadata")
	cmd.Flag(&c.Cases).Placeholder("case...").Default([]string{"ramp", "switch", "pressure"}).Help("Choose smoke, ramp, switch, drain, rollback-drain, pressure, burst, sqlite, postgres, sqlite-drain or postgres-drain")
	cmd.Flag(&c.Controls).Help("Also run static cases on Traefik, Caddy and NGINX")
}

// validate rejects incompatible cases before starting any external process.
func (c *Command) validate() error {
	if (c.Image != "") == c.Bootstrap {
		return lab.Usagef("choose exactly one of --image or --bootstrap")
	}
	if c.Bootstrap && c.Variant == "release" {
		return lab.Usagef("--bootstrap requires --variant go")
	}
	if c.Host == "" || c.Output == "" {
		return lab.Usagef("--host and --output are required")
	}
	if c.Variant != "go" && c.Variant != "release" {
		return lab.Usagef("invalid variant %q", c.Variant)
	}
	if !regexp.MustCompile(`^(?:[A-Za-z0-9_][A-Za-z0-9_.-]*@)?(?:[A-Za-z0-9_][A-Za-z0-9_.-]*|\[[0-9A-Fa-f:]+\])(?::[0-9]{1,5})?$`).MatchString(c.Host) {
		return lab.Usagef("--host must be an SSH host, optionally user@host and :port")
	}
	if c.Image != "" && (strings.HasPrefix(c.Image, "-") || strings.ContainsAny(c.Image, " \t\r\n\x00")) {
		return lab.Usagef("invalid Docker image reference")
	}
	if _, e := os.Lstat(c.Output); e == nil {
		return lab.Usagef("choose a new output directory and distinct cases")
	} else if !os.IsNotExist(e) {
		return e
	}
	seen := map[string]bool{}
	if len(c.Cases) == 0 {
		return lab.Usagef("choose at least one case")
	}
	for _, name := range c.Cases {
		if _, ok := plans[name]; !ok {
			return lab.Usagef("unknown deployment case %q", name)
		}
		if seen[name] {
			return lab.Usagef("choose a new output directory and distinct cases")
		}
		seen[name] = true
		if isDrain(name) && (len(c.Cases) != 1 || c.Controls || c.Variant != "go") {
			return lab.Usagef("run %s alone with --variant go and without --controls", name)
		}
		if database(name) != "" && (len(c.Cases) != 1 || c.Controls) {
			return lab.Usagef("run one database case at a time without --controls")
		}
	}
	if c.Controls && len(c.Cases) == 1 && c.Cases[0] == "switch" {
		return lab.Usagef("only managed GoForj images support the deployment case")
	}
	return nil
}

// Run owns the temporary fixture and reports cleanup failures alongside trial errors.
func (c *Command) Run(cmd *command.Command) (err error) {
	if err = c.validate(); err != nil {
		return err
	}
	if err = reserveOutput(c.Output); err != nil {
		return err
	}
	fmt.Fprintln(cmd.Stdout(), "Recording", c.Output)
	root, err := os.MkdirTemp("/tmp", "forj-traffic-")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(root)) }()
	r := runner{
		ctx: cmd.Context(),
		out: cmd.Stdout(),
		env: environment(os.Environ(), map[string]string{"DOCKER_HOST": "ssh://" + c.Host}, "DOCKER_CONTEXT", "FORJ_INGRESS_IMAGE"),
	}
	stack := &cleanup{}
	defer func() { err = errors.Join(err, stack.close()) }()
	passed, err := r.execute(c, root, stack)
	if err != nil {
		return err
	}
	if !passed {
		return lab.ErrFailed
	}
	return nil
}

// execute records build provenance and registers every owned fixture before proceeding.
func (r *runner) execute(c *Command, root string, stack *cleanup) (bool, error) {
	device, e := r.docker("version", "--format", "{{.Server.Os}}/{{.Server.Arch}} {{.Server.Version}}")
	if e != nil {
		return false, e
	}
	fields := strings.Fields(device)
	if len(fields) == 0 || fields[0] != "linux/amd64" && fields[0] != "linux/arm64" {
		return false, fmt.Errorf("expected a Linux Docker host")
	}
	existing, e := r.docker("ps", "-aq", "--filter", "name=^/forj-(ingress|proxy)$")
	if e != nil {
		return false, e
	}
	if existing != "" {
		return false, fmt.Errorf("use an isolated Docker host without forj-ingress or forj-proxy")
	}
	image := ""
	if !c.Bootstrap {
		image, e = r.docker("image", "inspect", "--format", "{{.Id}}", "--", c.Image)
		if e != nil {
			return false, e
		}
		family, e := r.docker("image", "inspect", "--format", `{{index .Config.Labels "dev.goforj.ingress"}}`, image)
		if e != nil {
			return false, e
		}
		if (family == "go-v1") != (c.Variant != "release") {
			return false, fmt.Errorf("wrong ingress image family")
		}
	}
	fmt.Fprintln(r.out, "Preparing Shop and Ledger for", fields[0])
	binary := filepath.Join(root, "check")
	env := lab.DriverEnv(r.env, strings.Split(fields[0], "/")[1])
	if _, e = r.run(filepath.Join(lab.Bench(), "deploy"), env, "go", "build", "-mod=readonly", "-trimpath", "-o", binary, "."); e != nil {
		return false, e
	}
	report := map[string]any{"docker": device, "variant": c.Variant, "image": image}
	for _, item := range []struct {
		key, dir string
		args     []string
	}{{"cli", root, []string{"forj", "--version"}}, {"go", "", []string{"go", "version"}}, {"source", lab.Root(), []string{"git", "rev-parse", "HEAD"}}} {
		v, e := r.run(item.dir, nil, item.args...)
		if e != nil {
			return false, e
		}
		report[item.key] = v
	}
	dirty, e := r.run(lab.Root(), nil, "git", "status", "--porcelain")
	if e != nil {
		return false, e
	}
	report["dirty"] = dirty != ""
	b, e := os.ReadFile(binary)
	if e != nil {
		return false, e
	}
	digest := sha256.Sum256(b)
	report["driver"] = hex.EncodeToString(digest[:])
	projects := map[string]string{}
	for _, name := range []string{"shop", "ledger"} {
		suffix, e := unique(5)
		if e != nil {
			return false, e
		}
		slug := name + suffix[:9]
		project := slug + "-production"
		label := "label=com.docker.compose.project=" + project
		checks := [][]string{
			{"ps", "-aq", "--filter", label},
			{"image", "ls", "-aq", "--filter", label},
			{"volume", "ls", "-q", "--filter", label},
			{"network", "ls", "-q", "--filter", label},
			{"network", "ls", "-q", "--filter", "label=dev.goforj.proxy=" + project},
		}
		for _, args := range checks {
			v, e := r.docker(args...)
			if e != nil {
				return false, e
			}
			if v != "" {
				return false, fmt.Errorf("test project already exists")
			}
		}
		db := ""
		if name == "shop" {
			db = database(c.Cases[0])
		}
		if e = r.fixture(root, name, slug, db, name == "shop" && isDrain(c.Cases[0])); e != nil {
			return false, e
		}
		projects[name] = project
		path := filepath.Join(root, name)
		stack.add(func() error {
			copy := *r
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
			defer cancel()
			copy.ctx = ctx
			return copy.removeApp(path, project)
		})
	}
	net, e := r.network(stack, projects["shop"]+"-edge")
	if e != nil {
		return false, e
	}
	issuer, edge, cert, e := r.serve(stack, root, net, image, c.Variant)
	if e != nil {
		return false, e
	}
	fmt.Fprintln(r.out, "Deploying Shop behind GoForj Ingress")
	if c.Bootstrap {
		edge, image, e = r.firstDeployment(stack, root, net, c)
		report["image"] = image
	} else {
		_, e = r.deployApp(c.Host, root, "shop", nil)
	}
	if e != nil {
		return false, e
	}
	if e = writeJSON(filepath.Join(c.Output, "environment.json"), report); e != nil {
		return false, e
	}
	if e = r.probe(issuer, "shop", 1); e != nil {
		return false, e
	}
	fmt.Fprintln(r.out, "Deploying Ledger behind the same proxy")
	if _, e = r.deployApp(c.Host, root, "ledger", nil); e != nil {
		return false, e
	}
	if e = r.probe(issuer, "ledger", 1); e != nil {
		return false, e
	}
	current, e := r.docker("inspect", "--format", "{{.Id}}", "forj-ingress")
	if e != nil {
		return false, e
	}
	if current != edge {
		return false, fmt.Errorf("proxy was replaced")
	}
	passed := true
	for _, name := range c.Cases {
		ok, e := r.trial(root, filepath.Join(c.Output, c.Variant), routing{net, edge, cert}, projects, issuer, name)
		if e != nil {
			return false, e
		}
		passed = passed && ok
	}
	if c.Controls {
		for _, engine := range controls {
			for _, name := range c.Cases {
				if name == "switch" {
					continue
				}
				ok, e := r.controlTrial(root, c.Output, projects, issuer, engine, name)
				if e != nil {
					return false, e
				}
				passed = passed && ok
			}
		}
	}
	return passed, nil
}

// controlTrial gives each static control an independent lifetime and cleanup stack.
func (r *runner) controlTrial(root, output string, projects map[string]string, issuer, engine, name string) (passed bool, err error) {
	temp, err := os.MkdirTemp(root, "control-")
	if err != nil {
		return false, err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(temp)) }()
	stack := &cleanup{}
	defer func() { err = errors.Join(err, stack.close()) }()
	route, err := r.staticProxy(stack, temp, projects, engine)
	if err != nil {
		return false, err
	}
	return r.trial(root, filepath.Join(output, engine), route, projects, issuer, name)
}

// reserveOutput atomically claims a new evidence directory before any lab operation.
func reserveOutput(path string) error {
	if e := lab.CreateOutput(path); e != nil {
		if os.IsExist(e) {
			return lab.Usagef("choose a new output directory and distinct cases")
		}
		return e
	}
	return nil
}
