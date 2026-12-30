package deploy

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// checkDeadline requires explicit safe recovery guidance for newer draining cases.
func checkDeadline(stdout, stderr string, attemptErr error, project, name string) error {
	rollback := name == "rollback-drain"
	message := stderr
	if rollback {
		message += stdout
	}
	if attemptErr == nil || !rollback && stdout != "" || !strings.Contains(message, "requests still active on shop.lab.test") {
		return fmt.Errorf("expected the native drain deadline")
	}
	if errors.Is(attemptErr, context.DeadlineExceeded) || errors.Is(attemptErr, context.Canceled) {
		return attemptErr
	}
	if rollback || database(name) != "" {
		if !strings.Contains(message, "HTTPS for shop.lab.test points to "+project+"-handoff.") {
			return fmt.Errorf("the drain response did not identify the active destination %s-handoff", project)
		}
		retry := "forj deploy"
		if rollback {
			retry = "forj deploy:rollback"
		}
		// Older CLIs referred to the same command. Newer ones name it, and a
		// rollback must never be resumed with a forward deployment.
		if !strings.Contains(message, "retry "+retry+" after active requests finish") && !strings.Contains(message, "retry the same command") {
			return fmt.Errorf("the drain response did not advise retrying %s after active requests finish", retry)
		}
	}
	return nil
}

// drainAndRetry proves the old stream completes before replacement and safe retry.
func (r *runner) drainAndRetry(shop, project, issuer, result string, mark func(string)) error {
	rollback := filepath.Base(result) == "rollback-drain"
	args := []string{"forj", "deploy", "--json"}
	version := 1
	if rollback {
		args = []string{"forj", "deploy:rollback"}
		version = 2
	}
	serving, e := r.identity(project)
	if e != nil {
		return e
	}
	ctx, cancel := context.WithTimeout(r.ctx, 110*time.Second)
	defer cancel()
	stream := exec.CommandContext(
		ctx, "docker", "exec", issuer, "curl", "-fsSN", "--http1.1", "--max-time", "100", "--cacert",
		caPath, "https://shop.lab.test/api/v1/stream",
	)
	stream.Env = r.env
	pipe, e := stream.StdoutPipe()
	if e != nil {
		return e
	}
	stream.Stderr = os.Stderr
	if e = stream.Start(); e != nil {
		return e
	}
	waited := false
	defer func() {
		if !waited {
			cancel()
			_ = stream.Wait()
		}
	}()
	reader := bufio.NewReader(pipe)
	first, e := reader.ReadString('\n')
	if e != nil {
		return e
	}
	if first != fmt.Sprintf("data: shop-v%d 0\n", version) {
		return fmt.Errorf("old stream did not start")
	}
	type streamResult struct {
		data []byte
		err  error
	}
	remainder := make(chan streamResult, 1)
	go func() { data, err := io.ReadAll(reader); remainder <- streamResult{data, err} }()
	mark("stream")
	stdout, stderr, attemptErr := r.attempt(shop, 100*time.Second, args...)
	if e = checkDeadline(stdout, stderr, attemptErr, project, filepath.Base(result)); e != nil {
		return e
	}
	mark("deadline")
	newVersion := 2
	if rollback {
		newVersion = 1
	}
	if e = r.probe(issuer, "shop", newVersion); e != nil {
		return e
	}
	if e = r.probe(issuer, "ledger", 1); e != nil {
		return e
	}
	if rollback {
		status, e := r.run(shop, nil, "forj", "deploy:status")
		if e != nil {
			return e
		}
		if !strings.Contains(status, project+"-handoff:3000") || !strings.Contains(status, "forj deploy:rollback") || strings.Contains(status, "Repair ") {
			return fmt.Errorf("status did not offer to resume the rollback")
		}
		mark("resume")
	}
	current, e := r.identity(project)
	if e != nil {
		return e
	}
	if current != serving {
		return fmt.Errorf("replaced the App before its stream finished")
	}
	select {
	case <-remainder:
		return fmt.Errorf("stream ended before the new route served traffic")
	default:
	}
	remaining := <-remainder
	if remaining.err != nil {
		return remaining.err
	}
	rest := remaining.data
	if e = stream.Wait(); e != nil {
		return fmt.Errorf("stream request failed: %w", e)
	}
	waited = true
	if e = write(filepath.Join(result, "stream.txt"), first+string(rest)); e != nil {
		return e
	}
	if e = verifyStream(result); e != nil {
		return e
	}
	mark("retry")
	_, e = r.run(shop, nil, args...)
	return e
}

// switchApp exercises upgrade, rejected startup and rollback while Ledger remains stable.
func (r *runner) switchApp(root string, projects map[string]string, issuer, driver, result string) (events json.RawMessage, err error) {
	name := filepath.Base(result)
	db := database(name) != ""
	shop := filepath.Join(root, "shop")
	file := filepath.Join(shop, controllerPath)
	launcher := filepath.Join(shop, "internal/cmd/run_cmd.go")
	controller, e := read(file)
	if e != nil {
		return nil, e
	}
	original, e := read(launcher)
	if e != nil {
		return nil, e
	}
	defer func() { err = errors.Join(err, write(file, controller), write(launcher, original)) }()
	ledger, e := r.identity(projects["ledger"])
	if e != nil {
		return nil, e
	}
	keys := []string{}
	timestamps := map[string]string{}
	mark := func(action string) {
		keys = append(keys, action)
		timestamps[action] = time.Now().UTC().Format(time.RFC3339)
		fmt.Fprintln(r.out, timestamps[action], action)
	}
	defer func() {
		if err == nil {
			var b strings.Builder
			b.WriteByte('{')
			for i, key := range keys {
				if i > 0 {
					b.WriteByte(',')
				}
				k, _ := json.Marshal(key)
				v, _ := json.Marshal(timestamps[key])
				b.Write(k)
				b.WriteByte(':')
				b.Write(v)
			}
			b.WriteByte('}')
			events = json.RawMessage(b.String())
		}
	}()
	verify := func(version int) error {
		running, e := r.docker("inspect", "--format", "{{.State.Running}}", driver)
		if e != nil {
			return e
		}
		if running != "true" {
			return fmt.Errorf("traffic ended early")
		}
		if e = r.probe(issuer, "shop", version); e != nil {
			return e
		}
		if e = r.probe(issuer, "ledger", 1); e != nil {
			return e
		}
		current, e := r.identity(projects["ledger"])
		if e != nil {
			return e
		}
		if current != ledger {
			return fmt.Errorf("Ledger changed")
		}
		handoffs, e := r.docker("ps", "-aq", "--filter", "label=dev.goforj.handoff="+projects["shop"])
		if e != nil {
			return e
		}
		if handoffs != "" {
			return fmt.Errorf("handoff container remains")
		}
		return nil
	}
	handoff := func(args ...string) error {
		_, stderr, e := r.attempt(shop, 5*time.Minute, append([]string{"forj"}, args...)...)
		if e != nil {
			return fmt.Errorf("expected a live handoff during %s: %w: %s", args[0], e, stderr)
		}
		if !strings.Contains(stderr, "Checking replacement for shop.lab.test") {
			return fmt.Errorf("expected a live handoff during %s", args[0])
		}
		return nil
	}
	if e = verify(1); e != nil {
		return nil, e
	}
	if db {
		if e = r.expandReceipts(shop); e != nil {
			return nil, e
		}
	}
	if e = write(file, strings.ReplaceAll(controller, `"shop-v1"`, `"shop-v2"`)); e != nil {
		return nil, e
	}
	mark("upgrade")
	if isDrain(name) && name != "rollback-drain" {
		e = r.drainAndRetry(shop, projects["shop"], issuer, result, mark)
	} else if db {
		_, e = r.run(shop, nil, "forj", "deploy", "--json")
	} else {
		e = handoff("deploy", "--json")
	}
	if e != nil {
		return nil, e
	}
	mark("upgraded")
	if e = verify(2); e != nil {
		return nil, e
	}
	if name == "drain" || name == "rollback-drain" {
		mark("rollback")
		if name == "rollback-drain" {
			priorText, e := r.run(shop, nil, "forj", "deploy:status", "--json")
			if e != nil {
				return nil, e
			}
			var prior, current struct {
				Upstream string `json:"upstream"`
				Current  struct {
					ID string `json:"id"`
				} `json:"current"`
				Previous struct {
					ID string `json:"id"`
				} `json:"previous"`
			}
			if e = jsonDecode(priorText, &prior); e != nil {
				return nil, e
			}
			if e = write(file, "package hello\nfunc intentionallyBroken(\n"); e != nil {
				return nil, e
			}
			if e = r.drainAndRetry(shop, projects["shop"], issuer, result, mark); e != nil {
				return nil, e
			}
			text, e := r.run(shop, nil, "forj", "deploy:status", "--json")
			if e != nil {
				return nil, e
			}
			if e = jsonDecode(text, &current); e != nil {
				return nil, e
			}
			if current.Upstream != projects["shop"]+"-web:3000" || current.Current.ID != prior.Previous.ID || current.Previous.ID != prior.Current.ID {
				return nil, fmt.Errorf("the main route or saved release history did not recover")
			}
		} else if e = handoff("deploy:rollback"); e != nil {
			return nil, e
		}
		if e = verify(1); e != nil {
			return nil, e
		}
		mark("verified")
		return nil, nil
	}
	if db {
		if e = write(file, controller); e != nil {
			return nil, e
		}
		mark("redeploy")
		if _, e = r.run(shop, nil, "forj", "deploy", "--json"); e != nil {
			return nil, e
		}
		if e = verify(1); e != nil {
			return nil, e
		}
		mark("verified")
		return nil, nil
	}
	serving, e := r.identity(projects["shop"])
	if e != nil {
		return nil, e
	}
	descriptor := filepath.Join(shop, "deploy/production/compose.yaml")
	saved, e := read(descriptor)
	if e != nil {
		return nil, e
	}
	if !strings.Contains(original, "if len(c.runtimes) == 0 {") {
		return nil, fmt.Errorf("unexpected generated launcher")
	}
	if e = write(launcher, strings.ReplaceAll(original, "if len(c.runtimes) == 0 {", "if len(c.runtimes) > 0 {")); e != nil {
		return nil, e
	}
	mark("reject")
	stdout, stderr, attemptErr := r.attempt(shop, 5*time.Minute, "forj", "deploy", "--json")
	if attemptErr == nil || stdout != "" || !strings.Contains(stderr, "HTTPS still points to the previous service") {
		return nil, fmt.Errorf("expected startup failure before routing")
	}
	mark("rejected")
	if e = verify(2); e != nil {
		return nil, e
	}
	currentDescriptor, e := read(descriptor)
	if e != nil {
		return nil, e
	}
	currentIdentity, e := r.identity(projects["shop"])
	if e != nil {
		return nil, e
	}
	if saved != currentDescriptor || serving != currentIdentity {
		return nil, fmt.Errorf("bad replacement activated")
	}
	mark("rollback")
	if e = handoff("deploy:rollback"); e != nil {
		return nil, e
	}
	mark("reverted")
	if e = verify(1); e != nil {
		return nil, e
	}
	mark("verified")
	return nil, nil
}
