// Command verify-release checks downloaded Docker images against a local release tag.
package main

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"goforj.dev/command"
)

// releaseTag excludes Git revision syntax from the local tag lookup.
var releaseTag = regexp.MustCompile(`^v([0-9]+)\.([0-9]+)\.([0-9]+)$`)

// metadataLimit bounds memory used by image metadata and checksum files.
const metadataLimit = 1 << 20

// releaseCommand holds the two positional inputs for the standalone verifier.
type releaseCommand struct {
	Version string
	Folder  string
}

// Define documents the same positional interface as the existing verifier.
func (c *releaseCommand) Define(cmd *command.Command) {
	cmd.Name("verify-release").Summary("Check Linux release images against a local Git tag without loading Docker")
	cmd.Arg(&c.Version).Required().Help("Local release tag, for example v0.3.0")
	cmd.Arg(&c.Folder).Required().Help("Directory with the archives and SHA256SUMS")
	cmd.Example("Verify downloaded release images", "verify-release v0.3.0 DIR")
}

// Run resolves only a local tag and prints results after every archive passes.
func (c *releaseCommand) Run(cmd *command.Command) error {
	if !releaseTag.MatchString(c.Version) {
		return fmt.Errorf("expected a vMAJOR.MINOR.PATCH tag")
	}
	resolve := exec.CommandContext(cmd.Context(), "git", "rev-parse", "--verify", "refs/tags/"+c.Version+"^{commit}")
	resolve.Stderr = cmd.Stderr()
	out, err := resolve.Output()
	if err != nil {
		return fmt.Errorf("resolve local release tag: %w", err)
	}
	results, err := verify(c.Folder, c.Version, strings.TrimSpace(string(out)))
	if err != nil {
		return err
	}
	for _, result := range results {
		if _, err := fmt.Fprintln(cmd.Stdout(), result); err != nil {
			return err
		}
	}
	return nil
}

// run preserves argparse's success and error exit codes while allowing captured streams.
func run(ctx context.Context, args []string, out, errOut io.Writer) int {
	app := command.New("verify-release")
	app.Root(&releaseCommand{})
	app.Streams(strings.NewReader(""), out, errOut)
	if err := app.Run(ctx, args); err != nil {
		_ = app.PrintError(err)
		return 2
	}
	return 0
}

// main keeps process termination outside the verifier and command handler.
func main() {
	os.Exit(run(context.Background(), os.Args[1:], os.Stdout, os.Stderr))
}

// releaseImage describes the fixed image set required for each supported release.
type releaseImage struct {
	name, arch, suffix, build string
}

// releaseImages preserves v0.2.0's two builds and later releases' single build.
func releaseImages(version string) ([]releaseImage, error) {
	parts := releaseTag.FindStringSubmatch(version)
	if parts == nil {
		return nil, fmt.Errorf("release archive verification supports v0.2.0 and v0.3.0 or later")
	}
	major, minor := strings.TrimLeft(parts[1], "0"), strings.TrimLeft(parts[2], "0")
	if version != "v0.2.0" && major == "" && (minor == "" || minor == "1" || minor == "2") {
		return nil, fmt.Errorf("release archive verification supports v0.2.0 and v0.3.0 or later")
	}
	builds := []string{""}
	if version == "v0.2.0" {
		builds = []string{"native", "pooled"}
	}
	var images []releaseImage
	for _, build := range builds {
		suffix := ""
		if build == "pooled" {
			suffix = "-pooled"
		}
		for _, arch := range []string{"amd64", "arm64"} {
			images = append(images, releaseImage{"ingress" + suffix + "-" + arch + ".tar.gz", arch, suffix, build})
		}
	}
	return images, nil
}

// verify checks the entire file set and checksums before parsing image metadata.
func verify(folder, version, revision string) ([]string, error) {
	images, err := releaseImages(version)
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(folder)
	if err != nil {
		return nil, err
	}
	var unexpected []string
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), ".tar.gz") && !slices.ContainsFunc(images, func(image releaseImage) bool { return image.name == entry.Name() }) {
			unexpected = append(unexpected, entry.Name())
		}
	}
	if len(unexpected) > 0 {
		return nil, fmt.Errorf("unexpected release archives: %s", strings.Join(unexpected, ", "))
	}
	var checksums []string
	for _, image := range images {
		file, err := os.Open(filepath.Join(folder, image.name))
		if err != nil {
			return nil, err
		}
		digest := sha256.New()
		_, err = io.Copy(digest, file)
		closeErr := file.Close()
		if err != nil {
			return nil, err
		}
		if closeErr != nil {
			return nil, closeErr
		}
		checksums = append(checksums, fmt.Sprintf("%x  %s", digest.Sum(nil), image.name))
	}
	file, err := os.Open(filepath.Join(folder, "SHA256SUMS"))
	if err != nil {
		return nil, err
	}
	data, err := readBounded(file)
	_ = file.Close()
	if err != nil {
		return nil, err
	}
	lines := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	for i := range lines {
		lines[i] = strings.TrimSuffix(lines[i], "\r")
	}
	slices.Sort(lines)
	slices.Sort(checksums)
	if !slices.Equal(lines, checksums) {
		return nil, fmt.Errorf("SHA256SUMS must match all %d release archives", len(images))
	}
	var results []string
	for _, image := range images {
		if err := verifyImage(filepath.Join(folder, image.name), image, version, revision); err != nil {
			return nil, fmt.Errorf("%s: %w", image.name, err)
		}
		results = append(results, fmt.Sprintf("%s  linux/%s  ghcr.io/goforj/ingress:%s%s  %.12s", image.name, image.arch, version, image.suffix, revision))
	}
	return results, nil
}

// verifyImage compares Docker metadata with the locally resolved release identity.
func verifyImage(path string, image releaseImage, version, revision string) error {
	var manifest []struct {
		RepoTags []string
		Config   string
	}
	if err := readMember(path, "manifest.json", &manifest); err != nil {
		return err
	}
	tag := "ghcr.io/goforj/ingress:" + version + image.suffix
	if len(manifest) != 1 {
		return fmt.Errorf("expected exactly one manifest entry")
	}
	if !slices.Equal(manifest[0].RepoTags, []string{tag}) {
		return fmt.Errorf("expected %s", tag)
	}
	var config struct {
		OS           string `json:"os"`
		Architecture string `json:"architecture"`
		Config       struct {
			Labels map[string]string
		}
	}
	if err := readMember(path, manifest[0].Config, &config); err != nil {
		return err
	}
	if config.OS != "linux" || config.Architecture != image.arch {
		return fmt.Errorf("expected linux/%s", image.arch)
	}
	expected := [][2]string{
		{"dev.goforj.ingress", "go-v1"},
		{"org.opencontainers.image.version", version},
		{"org.opencontainers.image.revision", revision},
	}
	if version == "v0.2.0" {
		expected = append(expected, [2]string{"dev.goforj.ingress.build", image.build})
	} else if _, exists := config.Config.Labels["dev.goforj.ingress.build"]; exists {
		return fmt.Errorf("unexpected dev.goforj.ingress.build label")
	}
	for _, label := range expected {
		if config.Config.Labels[label[0]] != label[1] {
			return fmt.Errorf("expected %s=%s", label[0], label[1])
		}
	}
	return nil
}

// readMember scans twice when necessary so config-before-manifest archives need no extraction or layer buffering.
func readMember(path, name string, target any) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	compressed, err := gzip.NewReader(file)
	if err != nil {
		return err
	}
	defer compressed.Close()
	archive := tar.NewReader(compressed)
	found := false
	for {
		header, err := archive.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		if header.Name != name {
			continue
		}
		if found {
			return fmt.Errorf("duplicate archive member %q", name)
		}
		if header.Typeflag != tar.TypeReg && header.Typeflag != tar.TypeRegA {
			return fmt.Errorf("%s must be a regular archive member", name)
		}
		data, err := readBounded(archive)
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		if err := json.Unmarshal(data, target); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		found = true
	}
	// Drain the gzip trailer so corruption after the tar terminator is reported.
	if _, err := io.Copy(io.Discard, compressed); err != nil {
		return err
	}
	if !found {
		return fmt.Errorf("missing archive member %q", name)
	}
	return nil
}

// readBounded rejects oversized metadata before it can exhaust verifier memory.
func readBounded(reader io.Reader) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(reader, metadataLimit+1))
	if err != nil {
		return nil, err
	}
	if len(data) > metadataLimit {
		return nil, fmt.Errorf("metadata exceeds %d bytes", metadataLimit)
	}
	return data, nil
}
