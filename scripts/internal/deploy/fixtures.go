package deploy

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/goforj/ingress/scripts/internal/lab"
)

const caPath = "/data/caddy/pki/authorities/local/root.crt"

var aliases = []string{"--network-alias", "shop.lab.test", "--network-alias", "ledger.lab.test"}
var limits = []string{"--cpus", "2", "--memory", "256m", "--memory-swap", "256m"}

// unique creates collision-resistant names without reusing existing project resources.
func unique(n int) (string, error) {
	b := make([]byte, n)
	if _, e := rand.Read(b); e != nil {
		return "", e
	}
	return hex.EncodeToString(b), nil
}

// proxyOptions applies the same private routing and resource limits to all managed runs.
func proxyOptions(net string) []string {
	args := append([]string{}, limits...)
	args = append(args, "--network", net)
	args = append(args, aliases...)
	return append(args, "-e", "INGRESS_ACME_DIRECTORY=https://issuer.lab.test/acme/local/directory")
}

// fixture generates an App using the installed CLI and recognized controller scaffolds.
func (r *runner) fixture(root, name, project, db string, stream bool) error {
	components := "cli,web_api,docker"
	if db == "sqlite" {
		components = "cli,web_api,database_sqlite"
	} else if db == "postgres" {
		components = "cli,web_api,database_postgres,docker"
	}
	if _, e := r.run(
		root, nil, "forj", "new", "--name", project, "--module", "example.com/"+project, "--path",
		name, "--components", components, "--atlas", "skip", "--no-global", "--no-interaction",
	); e != nil {
		return e
	}
	shop := filepath.Join(root, name)
	controller := filepath.Join(shop, controllerPath)
	if db != "" {
		if e := r.initializeReceipts(shop, controller, project); e != nil {
			return e
		}
	} else {
		text, e := read(controller)
		if e != nil {
			return e
		}
		original := `web.NewRoute(http.MethodGet, "/hello", c.Hello),`
		if !strings.Contains(text, original) || !strings.Contains(text, "// Hello is") {
			return fmt.Errorf("unexpected generated controller")
		}
		text = strings.ReplaceAll(text, `"net/http"`, "\"net/http\"\n\"io\"\n\"strings\"\n\"time\"")
		text = strings.ReplaceAll(text, original, original+"\nweb.NewRoute(http.MethodPost, \"/hello\", c.Hello),\nweb.NewRoute(http.MethodGet, \"/slow\", c.Hello),")
		handler, e := template("hello.go.tmpl")
		if e != nil {
			return e
		}
		if e = write(controller, strings.Split(text, "// Hello is")[0]+strings.ReplaceAll(handler, "APP-v1", name+"-v1")); e != nil {
			return e
		}
	}
	if stream {
		if e := addStream(controller, name); e != nil {
			return e
		}
	}
	_, e := r.run("", nil, "gofmt", "-w", controller)
	return e
}

// addStream retains one time import across both generated controller variants.
func addStream(controller, name string) error {
	text, e := read(controller)
	if e != nil {
		return e
	}
	hello := `web.NewRoute(http.MethodGet, "/hello", c.Hello),`
	if !strings.Contains(text, hello) {
		return fmt.Errorf("missing hello route")
	}
	imports := `"fmt"`
	if !strings.Contains(text, `"time"`) {
		imports += "\n\"time\""
	}
	text = strings.ReplaceAll(text, `"net/http"`, "\"net/http\"\n"+imports)
	text = strings.ReplaceAll(text, hello, hello+"\nweb.NewRoute(http.MethodGet, \"/stream\", c.Stream),")
	handler, e := template("stream.go.tmpl")
	if e != nil {
		return e
	}
	return write(controller, text+"\n"+strings.ReplaceAll(handler, "APP-v1", name+"-v1"))
}

// serve uses a private short-lived issuer and optionally starts the selected proxy.
func (r *runner) serve(stack *cleanup, root, net, image, variant string) (string, string, string, error) {
	issuer, e := r.create(stack, "--network", net, "--network-alias", "issuer.lab.test", "--cpus", "0.5", "--memory", "128m", lab.Caddy)
	if e != nil {
		return "", "", "", e
	}
	config := filepath.Join(root, "Caddyfile")
	if e = write(config, "issuer.lab.test {\n tls internal\n acme_server\n}\n"); e != nil {
		return "", "", "", e
	}
	if _, e = r.docker("cp", config, issuer+":/etc/caddy/Caddyfile"); e != nil {
		return "", "", "", e
	}
	if _, e = r.docker("start", issuer); e != nil {
		return "", "", "", e
	}
	cert := filepath.Join(root, "ingress/ca.pem")
	if e = os.Mkdir(filepath.Dir(cert), 0700); e != nil {
		return "", "", "", e
	}
	for i := 0; i < 30; i++ {
		if _, e = r.docker("cp", issuer+":"+caPath, cert); e == nil {
			break
		}
		select {
		case <-r.ctx.Done():
			return "", "", "", r.ctx.Err()
		case <-time.After(200 * time.Millisecond):
		}
	}
	if _, e = os.Stat(cert); e != nil {
		return "", "", "", fmt.Errorf("issuer failed to start: %w", e)
	}
	if image == "" {
		return issuer, "", cert, nil
	}
	owner := "go-v1"
	if variant == "release" {
		owner = "nginx-v1"
	}
	args := []string{"--name", "forj-ingress", "--label", "dev.goforj.proxy=" + owner}
	args = append(args, proxyOptions(net)...)
	args = append(args, image)
	edge, e := r.create(stack, args...)
	if e != nil {
		return "", "", "", e
	}
	if _, e = r.docker("cp", filepath.Dir(cert), edge+":/etc/"); e != nil {
		return "", "", "", e
	}
	if _, e = r.docker("start", edge); e != nil {
		return "", "", "", e
	}
	return issuer, edge, cert, nil
}

// deployApp preserves CLI JSON output and limits bootstrap environment to one subprocess.
func (r *runner) deployApp(host, root, name string, env []string) (string, error) {
	return r.run(filepath.Join(root, name), env, "forj", "deploy", "--host", host, "--domain", name+".lab.test", "--no-interaction", "--json")
}

// firstDeployment records cleanup ownership even if the CLI fails after creation.
func (r *runner) firstDeployment(stack *cleanup, root, net string, c *Command) (string, string, error) {
	env, e := bootstrapEnvironment(root, c.Host, proxyOptions(net), r.env)
	if e != nil {
		return "", "", e
	}
	folder := filepath.Join(root, "bootstrap")
	result, deployErr := r.deployApp(c.Host, root, "shop", env)
	edge, e := read(filepath.Join(folder, "edge.id"))
	if e == nil {
		stack.add(func() error { return r.cleanupDocker("rm", "-fv", edge) })
	} else if !os.IsNotExist(e) {
		return "", "", e
	}
	if deployErr != nil {
		return "", "", deployErr
	}
	if edge == "" {
		return "", "", fmt.Errorf("CLI did not create the managed proxy")
	}
	var response map[string]any
	if e = jsonDecode(result, &response); e != nil {
		return "", "", e
	}
	if response["proxy"] != "GoForj Ingress" {
		return "", "", fmt.Errorf("expected GoForj Ingress")
	}
	launch, e := read(filepath.Join(folder, "launch.json"))
	if e != nil {
		return "", "", e
	}
	var args []string
	if e = jsonDecode(launch, &args); e != nil {
		return "", "", e
	}
	image, e := r.docker("inspect", "-f", "{{.Image}}", edge)
	if e != nil {
		return "", "", e
	}
	if len(args) == 0 || image != args[len(args)-1] {
		return "", "", fmt.Errorf("running image differs from CLI selection")
	}
	if e = write(filepath.Join(c.Output, "launch.json"), launch); e != nil {
		return "", "", e
	}
	return edge, image, nil
}

// tagged restricts lookups to exact Compose project labels.
func (r *runner) tagged(project string, filters ...string) (string, error) {
	args := []string{"ps", "-aq", "--filter", "label=com.docker.compose.project=" + project}
	for _, filter := range filters {
		args = append(args, "--filter", filter)
	}
	return r.docker(args...)
}

// identity detects any replacement or restart of a supposedly unaffected App.
func (r *runner) identity(project string) (string, error) {
	id, e := r.tagged(project, "label=com.docker.compose.service=app", "label=com.docker.compose.oneoff=False", "health=healthy")
	if e != nil {
		return "", e
	}
	return r.docker("inspect", "--format", "{{.Id}} {{.State.StartedAt}} {{.RestartCount}}", id)
}

// probe requires an exact App revision through verified HTTPS.
func (r *runner) probe(issuer, name string, version int) error {
	body, e := r.docker("exec", issuer, "curl", "-fsS", "--max-time", "5", "--cacert", caPath, "https://"+name+".lab.test/api/v1/hello")
	if e != nil {
		return e
	}
	if body != fmt.Sprintf("%s-v%d", name, version) {
		return fmt.Errorf("wrong %s revision", name)
	}
	return nil
}
