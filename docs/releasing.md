# Release GoForj Ingress

Starting with v0.2.0, a version tag publishes two Linux images and four portable archives. Standard Go is the default. The pooled HTTP/1.1 image is opt-in. The NGINX target stays available for migration tests.

| Build | Registry tag for v0.2.0 | GitHub release archives |
|---|---|---|
| Standard | ghcr.io/goforj/ingress:v0.2.0 | ingress-amd64.tar.gz and ingress-arm64.tar.gz |
| Pooled | ghcr.io/goforj/ingress:v0.2.0-pooled | ingress-pooled-amd64.tar.gz and ingress-pooled-arm64.tar.gz |

The [Ingress workflow](../.github/workflows/image.yml) owns publishing. A pull request or a push to main runs the tests. Only a version tag runs the publish job. One tag ships both builds. There is no floating latest tag.

## Prepare the change

1. For a performance change, [compare matching runs](../bench/README.md#improve-a-workload) and keep the baseline, comparison and tradeoffs with the PR. Reuse the recorded results for a documentation-only change.
2. Update the [Docker setup](../README.md#start-ingress-once-per-host), [archive download](docker.md#prebuilt-images) and other image tags in the [Docker guide](docker.md). Note any change to TLS storage, ports, labels, compatibility or [host migration](migrate-nginx.md). Publishing images leaves the GoForj CLI source pin and installed proxies unchanged.
3. Run `./bench/verify` at the repository root. The PR workflow tests HTTPS, TCP and UDP on both Go builds and checks a two-domain NGINX cutover and rollback. Review the checks and squash-merge the PR.

## Tag the tested commit

Use a clean checkout, Git and an authenticated GitHub CLI. Set `version` to the next unused tag and `pr` to the merged Ingress PR number. These commands select its exact squash commit even if main has advanced.

```sh
version=v0.2.0
pr=1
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

Open the [tag run](https://github.com/goforj/ingress/actions/workflows/image.yml). After all tests pass, the workflow pushes standard and pooled images for Linux AMD64 and ARM64. It pulls each platform back from GHCR, saves the four archives, creates SHA256SUMS and checks the archives against the Git tag before publishing the GitHub release.

## Verify the release

Download into a new directory. The checker uses Python 3.10 or later and Git. It reads the Docker metadata without loading images or changing local tags.

```sh
git fetch origin tag "$version"
dist=$(mktemp -d)
gh release download "$version" --repo goforj/ingress --dir "$dist"
./scripts/verify_release.py "$version" "$dist"
```

Expect four lines with the same commit prefix. Check the [public release](https://github.com/goforj/ingress/releases) for both variants, both architectures and SHA256SUMS. Try the [tagged build](../README.md#start-ingress-once-per-host) and [archive download](docker.md#prebuilt-images) without registry credentials. With GHCR read access, inspect both manifests.

```sh
docker buildx imagetools inspect "ghcr.io/goforj/ingress:$version"
docker buildx imagetools inspect "ghcr.io/goforj/ingress:$version-pooled"
```

On a disposable Linux Docker host, use a checkout of the release tag. These tests run on private Docker networks.

```sh
(
  set -e
  arch=$(docker version --format '{{.Server.Arch}}')
  for suffix in '' -pooled; do
    image="ghcr.io/goforj/ingress:$version$suffix"
    docker load -i "$dist/ingress$suffix-$arch.tar.gz"
    ./smoke.sh "$image"
    ./bench/smoke-ports "$image"
  done
)
```

Describe the default build, opt-in limits and operational changes in the release notes. Link to the measured runs when citing results. The pooled numbers apply to that build only.

## Recover from a failed release

A registry push can succeed before an archive check fails. Check the job log, both manifests and the release assets before retrying. Retry a transient failure against the same commit. If a published image or archive needs a correction, ship a new patch version and flag the affected release. Keep published tags in place.

Existing hosts keep running their installed image. For a host that already switched, follow the [rollback procedure](migrate-nginx.md#roll-back-before-resuming-deployments) with the original container and volume. Verify every domain before resuming deployments.
