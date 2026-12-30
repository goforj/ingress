package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// archiveMember allows tests to encode malformed metadata and nonregular tar entries.
type archiveMember struct {
	name string
	data []byte
	kind byte
}

// imageMembers creates Docker metadata with independently mutable platform and labels.
func imageMembers(t *testing.T, image releaseImage, version, revision string) []archiveMember {
	t.Helper()
	labels := map[string]string{
		"dev.goforj.ingress":                "go-v1",
		"org.opencontainers.image.version":  version,
		"org.opencontainers.image.revision": revision,
	}
	if image.build != "" {
		labels["dev.goforj.ingress.build"] = image.build
	}
	manifest := []map[string]any{{"RepoTags": []string{"ghcr.io/goforj/ingress:" + version + image.suffix}, "Config": "config.json"}}
	config := map[string]any{"os": "linux", "architecture": image.arch, "config": map[string]any{"Labels": labels}}
	return []archiveMember{{"manifest.json", encodeJSON(t, manifest), tar.TypeReg}, {"config.json", encodeJSON(t, config), tar.TypeReg}}
}

// encodeJSON makes fixture encoding failures fatal at their caller.
func encodeJSON(t *testing.T, value any) []byte {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// writeArchive builds synthetic images without Docker or registry access.
func writeArchive(t *testing.T, folder, name string, members []archiveMember) {
	t.Helper()
	file, err := os.Create(filepath.Join(folder, name))
	if err != nil {
		t.Fatal(err)
	}
	compressed := gzip.NewWriter(file)
	archive := tar.NewWriter(compressed)
	for _, member := range members {
		header := &tar.Header{Name: member.name, Mode: 0600, Typeflag: member.kind, Size: int64(len(member.data))}
		if member.kind != tar.TypeReg {
			header.Size = 0
			header.Linkname = "elsewhere"
		}
		if err := archive.WriteHeader(header); err != nil {
			t.Fatal(err)
		}
		if member.kind == tar.TypeReg {
			if _, err := archive.Write(member.data); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, closer := range []io.Closer{archive, compressed, file} {
		if err := closer.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

// writeChecksums hashes fixture archives exactly as the release publisher does.
func writeChecksums(t *testing.T, folder string) string {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(folder, "*.tar.gz"))
	if err != nil {
		t.Fatal(err)
	}
	var lines []string
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		lines = append(lines, fmt.Sprintf("%x  %s\n", sha256.Sum256(data), filepath.Base(path)))
	}
	contents := strings.Join(lines, "")
	writeFile(t, filepath.Join(folder, "SHA256SUMS"), []byte(contents))
	return contents
}

// writeFile keeps fixture IO errors from hiding the verifier failure under test.
func writeFile(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
}

// releaseFixture supplies either supported release shape with matching checksums.
func releaseFixture(t *testing.T, version, revision string) (string, []releaseImage) {
	t.Helper()
	folder := t.TempDir()
	images, err := releaseImages(version)
	if err != nil {
		t.Fatal(err)
	}
	for _, image := range images {
		writeArchive(t, folder, image.name, imageMembers(t, image, version, revision))
	}
	writeChecksums(t, folder)
	return folder, images
}

// requireFailure checks both the rejection and its actionable diagnostic.
func requireFailure(t *testing.T, folder, version, message string) {
	t.Helper()
	results, err := verify(folder, version, "abc123")
	if err == nil || !strings.Contains(err.Error(), message) || results != nil {
		t.Fatalf("verify = %v, %v; want no results and error containing %q", results, err, message)
	}
}

// TestVerifyReleases preserves the release verifier's exact successful output and ordering.
func TestVerifyReleases(t *testing.T) {
	for _, version := range []string{"v0.2.0", "v0.3.0", "v1.0.0", "v0.10.0"} {
		t.Run(version, func(t *testing.T) {
			const revision = "1234567890abcdef1234567890abcdef12345678"
			folder, images := releaseFixture(t, version, revision)
			var expected []string
			for _, image := range images {
				expected = append(expected, fmt.Sprintf("%s  linux/%s  ghcr.io/goforj/ingress:%s%s  1234567890ab", image.name, image.arch, version, image.suffix))
			}
			results, err := verify(folder, version, revision)
			if err != nil || !slices.Equal(results, expected) {
				t.Fatalf("verify = %v, %v; want %v", results, err, expected)
			}
		})
	}
}

// TestReleaseVersions rejects unsupported releases without integer overflow on large versions.
func TestReleaseVersions(t *testing.T) {
	for _, version := range []string{"main", "v0.1.0", "v0.2.1", "v00.02.00", "v0.3.0-rc1", "v0.3.0\n"} {
		if _, err := releaseImages(version); err == nil {
			t.Errorf("accepted %q", version)
		}
	}
	for _, version := range []string{"v00.003.00", "v999999999999999999999999999999999.0.0", "v0.999999999999999999999999999999999.0"} {
		if _, err := releaseImages(version); err != nil {
			t.Errorf("rejected %q: %v", version, err)
		}
	}
}

// TestVerifyFileSet requires exactly the published archives and their checksum entries.
func TestVerifyFileSet(t *testing.T) {
	for _, failure := range []string{"unexpected", "missing", "wrong checksum", "incomplete checksums", "extra checksums", "missing checksums", "oversized checksums"} {
		t.Run(failure, func(t *testing.T) {
			folder, _ := releaseFixture(t, "v0.3.0", "abc123")
			path := filepath.Join(folder, "SHA256SUMS")
			contents := writeChecksums(t, folder)
			message := "SHA256SUMS"
			switch failure {
			case "unexpected":
				writeFile(t, filepath.Join(folder, "extra.tar.gz"), nil)
				message = "unexpected release archives: extra.tar.gz"
			case "missing":
				if err := os.Remove(filepath.Join(folder, "ingress-arm64.tar.gz")); err != nil {
					t.Fatal(err)
				}
				message = "ingress-arm64.tar.gz"
			case "wrong checksum":
				writeFile(t, filepath.Join(folder, "ingress-arm64.tar.gz"), []byte("broken"))
			case "incomplete checksums":
				writeFile(t, path, []byte(strings.Split(contents, "\n")[0]))
			case "extra checksums":
				writeFile(t, path, []byte(contents+contents))
			case "missing checksums":
				if err := os.Remove(path); err != nil {
					t.Fatal(err)
				}
			case "oversized checksums":
				writeFile(t, path, bytes.Repeat([]byte("x"), metadataLimit+1))
				message = "metadata exceeds"
			}
			requireFailure(t, folder, "v0.3.0", message)
		})
	}
}

// TestVerifyMetadata checks every identity field even when archive checksums match.
func TestVerifyMetadata(t *testing.T) {
	cases := []struct{ before, after, message string }{
		{"ghcr.io/goforj/ingress:v0.3.0", "other:latest", "expected ghcr.io"},
		{`"architecture":"amd64"`, `"architecture":"arm64"`, "expected linux/amd64"},
		{`"os":"linux"`, `"os":"windows"`, "expected linux/amd64"},
		{`"go-v1"`, `"nginx"`, "expected dev.goforj.ingress=go-v1"},
		{`"Labels":{`, `"Labels":{"dev.goforj.ingress.build":"pooled",`, "unexpected dev.goforj.ingress.build"},
		{`"org.opencontainers.image.version":"v0.3.0"`, `"org.opencontainers.image.version":"v0.1.0"`, "version=v0.3.0"},
		{`"abc123"`, `"other"`, "revision=abc123"},
		{`"Labels":{`, `"Other":{`, "expected dev.goforj.ingress"},
	}
	for _, tc := range cases {
		t.Run(tc.message, func(t *testing.T) {
			folder, images := releaseFixture(t, "v0.3.0", "abc123")
			members := imageMembers(t, images[0], "v0.3.0", "abc123")
			for i := range members {
				members[i].data = bytes.ReplaceAll(members[i].data, []byte(tc.before), []byte(tc.after))
			}
			writeArchive(t, folder, images[0].name, members)
			writeChecksums(t, folder)
			requireFailure(t, folder, "v0.3.0", tc.message)
		})
	}
	folder, images := releaseFixture(t, "v0.2.0", "abc123")
	members := imageMembers(t, images[3], "v0.2.0", "abc123")
	members[1].data = bytes.ReplaceAll(members[1].data, []byte(`"dev.goforj.ingress.build":"pooled"`), []byte(`"dev.goforj.ingress.build":"native"`))
	writeArchive(t, folder, images[3].name, members)
	writeChecksums(t, folder)
	requireFailure(t, folder, "v0.2.0", "build=pooled")
}

// TestVerifyMalformedArchives rejects invalid archive structures and bounded metadata failures.
func TestVerifyMalformedArchives(t *testing.T) {
	for _, failure := range []string{"gzip", "truncated", "trailer", "missing manifest", "missing config", "empty manifest", "multiple images", "manifest null", "manifest object", "config null", "bad json", "trailing json", "symlink", "hardlink", "directory", "duplicate manifest", "duplicate config", "oversized metadata"} {
		t.Run(failure, func(t *testing.T) {
			folder, images := releaseFixture(t, "v0.3.0", "abc123")
			members := imageMembers(t, images[0], "v0.3.0", "abc123")
			switch failure {
			case "missing manifest":
				members = members[1:]
			case "missing config":
				members = members[:1]
			case "empty manifest":
				members[0].data = []byte(`[]`)
			case "multiple images":
				members[0].data = []byte(`[{},{}]`)
			case "manifest null":
				members[0].data = []byte(`null`)
			case "manifest object":
				members[0].data = []byte(`{}`)
			case "config null":
				members[1].data = []byte(`null`)
			case "bad json":
				members[0].data = []byte(`{`)
			case "trailing json":
				members[0].data = append(members[0].data, []byte(` {}`)...)
			case "symlink":
				members[0].kind = tar.TypeSymlink
			case "hardlink":
				members[1].kind = tar.TypeLink
			case "directory":
				members[0].kind = tar.TypeDir
			case "duplicate manifest":
				members = append(members, archiveMember{"manifest.json", []byte(`{`), tar.TypeReg})
			case "duplicate config":
				members = append(members, archiveMember{"config.json", []byte(`{`), tar.TypeReg})
			case "oversized metadata":
				members[0].data = bytes.Repeat([]byte(" "), metadataLimit+1)
			}
			writeArchive(t, folder, images[0].name, members)
			path := filepath.Join(folder, images[0].name)
			if failure == "gzip" {
				writeFile(t, path, []byte("broken"))
			}
			if failure == "truncated" || failure == "trailer" {
				data, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				if failure == "truncated" {
					data = data[:len(data)/2]
				} else {
					data[len(data)-8] ^= 1
				}
				writeFile(t, path, data)
			}
			writeChecksums(t, folder)
			message := ""
			if strings.HasPrefix(failure, "duplicate") {
				message = "duplicate archive member"
			}
			if failure == "symlink" || failure == "hardlink" || failure == "directory" {
				message = "must be a regular archive member"
			}
			requireFailure(t, folder, "v0.3.0", message)
		})
	}
}

// TestVerifyArchiveOrder streams layers and supports config preceding its manifest.
func TestVerifyArchiveOrder(t *testing.T) {
	folder, images := releaseFixture(t, "v0.3.0", "abc123")
	for _, image := range images {
		members := imageMembers(t, image, "v0.3.0", "abc123")
		slices.Reverse(members)
		members = append([]archiveMember{{"layer.tar", bytes.Repeat([]byte("x"), metadataLimit*2), tar.TypeReg}}, members...)
		writeArchive(t, folder, image.name, members)
	}
	contents := writeChecksums(t, folder)
	lines := strings.Split(strings.TrimSuffix(contents, "\n"), "\n")
	slices.Reverse(lines)
	writeFile(t, filepath.Join(folder, "SHA256SUMS"), []byte(strings.Join(lines, "\r\n")))
	if _, err := verify(folder, "v0.3.0", "abc123"); err != nil {
		t.Fatal(err)
	}
}

// gitOutput runs fixture Git commands with process-local author settings.
func gitOutput(t *testing.T, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.name=Release Test", "-c", "user.email=release@example.invalid"}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v: %s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// TestCommand checks real local tag resolution, clean output, help and error exit codes.
func TestCommand(t *testing.T) {
	repo := t.TempDir()
	t.Chdir(repo)
	gitOutput(t, "init", "-q")
	gitOutput(t, "commit", "-q", "--allow-empty", "-m", "fixture")
	gitOutput(t, "tag", "v0.3.0")
	revision := gitOutput(t, "rev-parse", "HEAD")
	folder, _ := releaseFixture(t, "v0.3.0", revision)
	t.Run("caller-relative archives", func(t *testing.T) {
		t.Setenv("INGRESS_ROOT", repo)
		t.Chdir(folder)
		out, stderr := invoke(t, 0, "verify-release", "v0.3.0", ".")
		if stderr != "" || !strings.Contains(out, revision[:12]) {
			t.Fatalf("archive verification from a different directory failed: %q %q", out, stderr)
		}
	})
	for _, tc := range []struct {
		name       string
		args       []string
		code       int
		diagnostic string
	}{
		{"success", []string{"v0.3.0", folder}, 0, ""},
		{"help", []string{"--help"}, 0, ""},
		{"missing arguments", nil, 2, "required"},
		{"missing folder", []string{"v0.3.0"}, 2, "required"},
		{"extra arguments", []string{"v0.3.0", folder, "extra"}, 2, "unexpected"},
		{"invalid tag", []string{"main", folder}, 2, "expected a vMAJOR"},
		{"missing tag", []string{"v0.4.0", folder}, 2, "resolve local release tag"},
		{"missing directory", []string{"v0.3.0", filepath.Join(folder, "missing")}, 2, "missing"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out, errOut bytes.Buffer
			code := run(t.Context(), append([]string{"verify-release"}, tc.args...), &out, &errOut)
			if code != tc.code || !strings.Contains(errOut.String(), tc.diagnostic) {
				t.Fatalf("exit %d; stdout %q; stderr %q", code, out.String(), errOut.String())
			}
			if tc.code != 0 && out.Len() != 0 {
				t.Fatalf("failure printed results: %q", out.String())
			}
			if tc.code == 0 && errOut.Len() != 0 {
				t.Fatalf("success printed diagnostics: %q", errOut.String())
			}
			if tc.name == "help" && (!strings.Contains(out.String(), "verify-release v0.3.0 DIR") || !strings.Contains(out.String(), "<version> <folder>")) {
				t.Fatalf("help: %s", out.String())
			}
			if tc.name == "success" {
				results, err := verify(folder, "v0.3.0", revision)
				if err != nil || out.String() != strings.Join(results, "\n")+"\n" {
					t.Fatalf("output = %q, error %v", out.String(), err)
				}
			}
		})
	}
}
