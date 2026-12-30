package deploy

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
)

// IsDockerAdapter identifies only the private bootstrap helper invocation.
func IsDockerAdapter() bool {
	return os.Getenv("INGRESS_DEPLOY_ADAPTER") == "1" && filepath.Base(os.Args[0]) == "docker"
}

// DockerAdapter intercepts the exact managed proxy launch and rejects unexpected variants.
func DockerAdapter(ctx context.Context, args []string) error {
	folder := os.Getenv("LAB_BOOTSTRAP")
	if !IsDockerAdapter() || folder == "" {
		return fmt.Errorf("Docker adapter guard missing")
	}
	r := runner{ctx: ctx, env: os.Environ(), out: os.Stdout}
	return adapterLaunch(&r, args, folder, os.Getenv("LAB_DOCKER"), os.Getenv("LAB_HOST"), os.Getenv("LAB_OPTIONS"))
}

// bootstrapEnvironment installs an executable symlink only for the first CLI subprocess.
func bootstrapEnvironment(root, host string, options []string, base []string) ([]string, error) {
	folder := filepath.Join(root, "bootstrap")
	if e := os.Mkdir(folder, 0700); e != nil {
		return nil, e
	}
	executable, e := os.Executable()
	if e != nil {
		return nil, e
	}
	docker, e := exec.LookPath("docker")
	if e != nil {
		return nil, e
	}
	docker, e = filepath.Abs(docker)
	if e != nil {
		return nil, e
	}
	if e = os.Symlink(executable, filepath.Join(folder, "docker")); e != nil {
		return nil, e
	}
	encoded, e := json.Marshal(options)
	if e != nil {
		return nil, e
	}
	path := ""
	for _, item := range base {
		if strings.HasPrefix(item, "PATH=") {
			path = strings.TrimPrefix(item, "PATH=")
		}
	}
	return environment(
		base,
		map[string]string{
			"PATH":                   folder + string(os.PathListSeparator) + path,
			"LAB_DOCKER":             docker,
			"LAB_HOST":               "ssh://" + host,
			"LAB_OPTIONS":            string(encoded),
			"LAB_BOOTSTRAP":          folder,
			"INGRESS_DEPLOY_ADAPTER": "1",
		},
	), nil
}

// adapterLaunch never publishes ports or mounts persistent host state in the lab.
func adapterLaunch(r *runner, args []string, folder, docker, host, options string) error {
	intercept := false
	for _, arg := range args {
		if strings.Contains(arg, "forj-ingress") || strings.HasPrefix(arg, "-p") || strings.HasPrefix(arg, "--publish") {
			intercept = true
		}
	}
	if !slices.Contains(args, "run") || !intercept {
		cmd := exec.CommandContext(r.ctx, docker, args...)
		cmd.Env = r.env
		cmd.Stdin = os.Stdin
		cmd.Stdout = r.out
		cmd.Stderr = os.Stderr
		return cmd.Run()
	}
	target := []string{"--host", host}
	expected := append(
		append([]string{}, target...), "run", "-d", "--pull=never", "--name", "forj-ingress",
		"--label", "dev.goforj.proxy=go-v1", "--restart", "unless-stopped", "-p", "80:80", "-p",
		"443:443", "-v", "forj-ingress-data:/data", "-v", "/etc/forj:/etc/forj:ro", "--stop-timeout",
		"35",
	)
	if len(args) != len(expected)+1 || !reflect.DeepEqual(args[:len(args)-1], expected) || !regexp.MustCompile(`^sha256:[0-9a-f]{64}$`).MatchString(args[len(args)-1]) {
		return fmt.Errorf("unexpected managed proxy launch, check the CLI and lab adapter")
	}
	var opts []string
	if e := json.Unmarshal([]byte(options), &opts); e != nil {
		return e
	}
	if e := writeJSON(filepath.Join(folder, "launch.json"), args[len(target):]); e != nil {
		return e
	}
	call := func(command ...string) (string, error) {
		return r.run("", nil, append(append([]string{docker}, target...), command...)...)
	}
	create := []string{"create", "--pull=never", "--name", "forj-ingress", "--label", "dev.goforj.proxy=go-v1", "--stop-timeout", "35", "-v", "/data"}
	create = append(create, opts...)
	create = append(create, args[len(args)-1])
	edge, e := call(create...)
	if e != nil {
		return e
	}
	if e = write(filepath.Join(folder, "edge.id"), edge); e != nil {
		_, cleanupErr := call("rm", "-fv", edge)
		return fmt.Errorf("record created proxy: %w (cleanup: %v)", e, cleanupErr)
	}
	if _, e = call("cp", filepath.Join(filepath.Dir(folder), "ingress"), edge+":/etc/"); e != nil {
		return e
	}
	if _, e = call("start", edge); e != nil {
		return e
	}
	_, e = fmt.Fprintln(r.out, edge)
	return e
}
