# Working on GoForj Ingress

Run commands from the repository root. Start with [the Docker guide](docs/docker.md) and [the benchmark guide](bench/README.md).

## Verify a checkout

Run `./bench/verify` before and after a change. It runs race tests and vet for the root, `bench` and `scripts` modules, checks saved reports in temporary directories, and verifies the release archive checker against synthetic images. For offline replay alone, run `go -C scripts test ./...`. Use `./bench/run --help` to find the benchmark, soak, deployment, chart and release commands.

| Change | Start here |
|---|---|
| CLI, ownership, and route updates | `main.go`, `runtime.go`, `config.go` |
| Host TLS policy and certificate renewal | `internal/tlspolicy/`, `certificates.go`, `docs/https.md` |
| Listeners, uploads and request draining | `native.go`, `native_http.go`, `native_upload.go` |
| HTTP/1.1 forwarding and redirects | `internal/http1/` |
| TCP and UDP listeners and relays | `ports.go`, `listen_*.go`, `internal/transport/` |
| Build and integration checks | `Dockerfile`, `smoke.sh`, `bench/smoke-ports`, `.github/workflows/image.yml` |

Build the shipping image with `docker build -t forj-ingress:dev .`. Protocol handling and buffer reuse are internal decisions. Keep one Docker build and one set of defaults. The proxy and benchmark driver require Go 1.26. The separate `scripts` module uses Go 1.27 for `goforj.dev/command`. Preserve the relative module replacement so the benchmark driver exercises the checkout. When adding build inputs, update both `.dockerignore` and `packageNative` in `scripts/internal/benchmark/runner.go`. A local Docker build can succeed even when the remote benchmark archive is missing a file.

## Maintain the command line

Use `goforj.dev/command` for new Go command-line tools and for benchmark or release commands ported to Go. Keep the existing entry points, exit codes and machine-readable output stable. Replay saved runs before replacing a tool so a tooling change cannot silently change published measurements.

## Reproduce a performance change

Follow [Improve a workload](bench/README.md#improve-a-workload) on an authorized Linux Docker host. [Record a baseline](bench/README.md#compare-a-change) before editing, then compare on the same host. The runner builds the default Dockerfile and exercises live route selection.

Keep the client, backend, proxy configurations, and pinned images constant across a comparison. New runs compare GoForj, Traefik, Caddy, and NGINX. Keep all four columns visible and mark unsupported cases explicitly. If the workload changes, record a new baseline. Check errors, p99, CPU, peak memory, and the other proxies before attributing a change to Go. Use separate profiled runs for allocation analysis.

Save passing runs with `--record`. Keep complete failed runs for investigation under [bench/observations](bench/README.md#review-a-run-with-errors). Include both named records for a comparison. Keep the source commit, dirty flag, and raw samples intact. The runner generates Markdown and CSV from the inputs. Leave scratch results, CPU profiles, and host credentials out of Git.

## Check sustained traffic

Run [the soak test](bench/README.md#run-a-soak-test) on a Linux Docker host. Use `./bench/run soak --minutes 1` to check the harness and `./bench/run soak` for four hours of traffic. GoForj Ingress switches routes during bursts and renews short-lived certificates. The other proxies have static routes and certificates. The paced counts measure continuity and depend on which protocols each proxy serves.

Use [the report reader](bench/README.md#read-a-soak-report) to inspect a live run or archive a complete one. Regenerate the [benchmark charts and tables](bench/README.md#refresh-the-readme-charts) with `./bench/run charts` after updating the featured throughput records.

## Ship the image

Follow [Release GoForj Ingress](docs/releasing.md) for the exact tag, verification and recovery commands. A merge runs checks. Pushing a version tag from tested main publishes one multi-platform image for Linux AMD64 and ARM64. Check the GitHub release with `./scripts/verify-release` and exercise the downloaded images. Keep the GoForj CLI pin and any running proxy upgrades separate from an Ingress release.
