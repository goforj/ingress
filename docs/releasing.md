# Release GoForj Ingress

Starting with v0.3.0, a version tag publishes one GoForj Ingress image for Linux AMD64 and ARM64 and two portable archives. Release builds use the default Docker target, the same image as a plain `docker build`. Migration checks build the pinned v0.1.0 source to exercise the historical NGINX image.

| Image | Registry tag for v0.3.0 | GitHub release archives |
|---|---|---|
| GoForj Ingress | ghcr.io/goforj/ingress:v0.3.0 | ingress-amd64.tar.gz and ingress-arm64.tar.gz |

The [Ingress workflow](../.github/workflows/image.yml) owns publishing. A pull request or a push to main runs the tests. Only a version tag runs the publish job. There is no floating latest tag. Keep earlier release tags, registry images and archives unchanged. The checker retains support for the four-archive v0.2.0 release format.

## Prepare the change

1. For a performance change, [compare matching runs](../bench/README.md#improve-a-workload) and keep the baseline, comparison and tradeoffs with the PR. Reuse the recorded results for a documentation-only change.
2. Update the [Docker setup](../README.md#start-ingress-once-per-host), [archive download](docker.md#prebuilt-images) and other image tags in the [Docker guide](docker.md). Note any change to TLS storage, ports, labels, compatibility or [host migration](migrate-nginx.md). Publishing images leaves the GoForj CLI source pin and installed proxies unchanged.
3. Run `./bench/verify` at the repository root. The PR workflow checks live route changes on 3,072 TLS connections, tests HTTPS, TCP and UDP on the default image and checks a two-domain cutover from v0.1.0 and rollback. Review the checks and squash-merge the PR.

## Tag the tested commit

Use a clean checkout, Git and an authenticated GitHub CLI. Set `version` to the next unused tag and `pr` to the merged Ingress PR number. These commands select its exact squash commit even if main has advanced.

```sh
version=v0.3.0
pr=5
git fetch origin main --tags
revision=$(gh pr view "$pr" --repo goforj/ingress --json mergeCommit --jq '.mergeCommit.oid')
git merge-base --is-ancestor "$revision" origin/main
gh run list --repo goforj/ingress --workflow image.yml --event push \
  --branch main --commit "$revision" --limit 1
```

Wait for the main run on that commit to succeed. Stop on an error, a missing run or a tag that already exists. The push below starts publication.

```sh
git tag -a "$version" "$revision" -m "GoForj Ingress $version" &&
  git push origin "refs/tags/$version"
```

Open the [tag run](https://github.com/goforj/ingress/actions/workflows/image.yml). After all tests pass, the workflow pushes the image manifest for Linux AMD64 and ARM64. It pulls each platform back from GHCR, saves the two archives, creates SHA256SUMS and checks the archives against the Git tag before publishing the GitHub release. Each image must have the `go-v1` owner label, release version and source revision.

## Verify the release

Download into a new directory. From a current checkout, run the verifier with Go 1.27 or later and Git. It checks the archive set, checksums, image tags, platforms and labels without loading Docker images or changing local tags.

```sh
git fetch origin tag "$version"
dist=$(mktemp -d)
gh release download "$version" --repo goforj/ingress --dir "$dist"
./scripts/verify-release "$version" "$dist"
```

Expect two lines with the same commit prefix. Check the [public release](https://github.com/goforj/ingress/releases) for both architecture archives and SHA256SUMS. Try the [tagged build](../README.md#start-ingress-once-per-host) and [archive download](docker.md#prebuilt-images) without registry credentials. With GHCR read access, inspect the manifest and confirm both platforms are present.

```sh
docker buildx imagetools inspect "ghcr.io/goforj/ingress:$version"
```

On a disposable Linux Docker host, use a checkout of the release tag. These tests run on private Docker networks.

```sh
(
  set -e
  arch=$(docker version --format '{{.Server.Arch}}')
  image="ghcr.io/goforj/ingress:$version"
  docker load -i "$dist/ingress-$arch.tar.gz"
  ./smoke.sh "$image"
  ./bench/smoke-ports "$image"
)
```

Describe operational changes in the release notes. Link to the measured runs when citing results.

## Recover from a failed release

A registry push can succeed before an archive check fails. Check the job log, the manifest and the release assets before retrying. Retry a transient failure against the same commit. If a published image or archive needs a correction, ship a new patch version and flag the affected release. Keep published tags in place.

Existing hosts keep running their installed image. For a host that already switched, follow the [rollback procedure](migrate-nginx.md#roll-back-before-resuming-deployments) with the original container and volume. Verify every domain before resuming deployments.
