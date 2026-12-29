# Working on GoForj Ingress

Run commands from the repository root. Start with [the image choices](docs/docker.md#choose-an-image) and [the benchmark guide](bench/README.md).

## Verify a checkout

Run `./bench/verify` before and after a change. It runs race tests and vet for the root, `bench`, and `pooled` modules, tests the pooled build overlay, checks saved reports in temporary directories, and verifies the release archive checker against synthetic images. For offline replay alone, run `python3 -B -m unittest discover -s bench`.

| Change | Start here |
|---|---|
| CLI, ownership, and route updates | `main.go`, `runtime.go`, `config.go` |
| Host TLS policy and certificate renewal | `internal/tlspolicy/`, `certificates.go`, `docs/https.md` |
| Native listeners and request draining | `native.go`, `native_standard.go`, `pooled/native/` |
| Pooled HTTP/1.1 forwarding | `pooled/forward.go` |
| TCP and UDP listeners and relays | `ports.go`, `listen_*.go`, `internal/transport/` |
| Build targets and integration checks | `Dockerfile`, `smoke.sh`, `bench/smoke-ports`, `.github/workflows/image.yml` |

The default Docker target is `native`. Use `--target pooled` for pooled HTTP/1.1 or `--target nginx` for compatibility testing. All modules require Go 1.26. Keep the relative module replacements and `pooled.work` overlay so the standard build stays independent of the pooled HTTP server. When adding build inputs, check both `.dockerignore` and `package_native` in `bench/run`. A local Docker build can succeed even when the remote benchmark archive is missing a file.

## Reproduce a performance change

Follow [Improve a workload](bench/README.md#improve-a-workload) on an authorized Linux Docker host. [Record a baseline](bench/README.md#compare-a-change) before editing, then compare on the same host. Use `--native` or `--pooled` to exercise a deployable image. The default fixed backend bypasses live route selection.

Keep the client, backend, proxy configurations, and pinned images constant across a comparison. New runs compare GoForj, Traefik, Caddy, and NGINX. Keep all four columns visible and mark unsupported cases explicitly. If the workload changes, record a new baseline. Check errors, p99, CPU, peak memory, and the other proxies before attributing a change to Go. Use separate profiled runs for allocation analysis.

Save passing runs with `--record`. Keep complete failed runs for investigation under [bench/observations](bench/README.md#review-a-run-with-errors). Include both named records for a comparison. Keep the source commit, dirty flag, and raw samples intact. The runner generates Markdown and CSV from the inputs. Leave scratch results, CPU profiles, and host credentials out of Git.

## Check sustained traffic

Run [the soak test](bench/README.md#run-a-soak-test) on a Linux Docker host. Use `./bench/soak.py --minutes 1` to check the harness and `./bench/soak.py` for four hours of traffic. The two Go images switch routes during bursts and renew short-lived certificates. The other proxies have static routes and certificates. The paced counts measure continuity and depend on which protocols each proxy serves.

Use [the report reader](bench/README.md#read-a-soak-report) to inspect a live run or archive a complete one. Regenerate the [benchmark charts and tables](bench/README.md#refresh-the-readme-charts) with `python3 bench/readme.py` after updating the featured throughput records.

## Ship images

Follow [Release GoForj Ingress](docs/releasing.md) for the exact tag, verification and recovery commands. A merge runs checks. Pushing a version tag from tested main publishes standard and pooled Linux images for AMD64 and ARM64. Check the GitHub release with `./scripts/verify_release.py` and exercise the downloaded images. Keep the GoForj CLI pin and any running proxy upgrades separate from an Ingress release.
