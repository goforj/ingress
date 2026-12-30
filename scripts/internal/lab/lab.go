// Package lab shares paths and result conventions across the Ingress tools.
package lab

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// ErrFailed signals that a completed report already explains the failing trials.
var ErrFailed = errors.New("verification failed")

// UsageError distinguishes bad input from a trial that failed after it started.
type UsageError struct{ error }

// Usagef describes an invalid combination of flags discovered by a command.
func Usagef(format string, args ...any) error {
	return &UsageError{fmt.Errorf(format, args...)}
}

// NonEmpty rejects explicitly blank inputs before a default starts a live run.
func NonEmpty(value string) error {
	if strings.TrimSpace(value) == "" {
		return errors.New("expected a non-empty value")
	}
	return nil
}

// CreateOutput reserves a fresh directory for one run. A competing process or
// a pre-existing symlink must never let us overwrite someone else's samples.
func CreateOutput(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	return os.Mkdir(path, 0700)
}

// Root locates the checkout without changing how caller-relative paths resolve.
// A standalone worker can also run from a scratch directory with prebuilt inputs.
func Root() string {
	if root := os.Getenv("INGRESS_ROOT"); filepath.IsAbs(root) {
		return root
	}
	wd, err := os.Getwd()
	if err != nil {
		return "."
	}
	for dir := wd; ; dir = filepath.Dir(dir) {
		if _, err := os.Stat(filepath.Join(dir, "bench", "go.mod")); err == nil {
			return dir
		}
		if filepath.Dir(dir) == dir {
			return wd
		}
	}
}

// Bench keeps scratch results and published runs relative to the same checkout.
func Bench() string {
	return filepath.Join(Root(), "bench")
}

// DriverEnv targets the Linux Docker host without changing the caller's cache
// or resolving dependencies through a developer's local Go workspace.
func DriverEnv(base []string, arch string) []string {
	env := make([]string, 0, len(base)+4)
	for _, entry := range base {
		key, _, _ := strings.Cut(entry, "=")
		switch key {
		case "GOOS", "GOARCH", "CGO_ENABLED", "GOWORK":
			continue
		}
		env = append(env, entry)
	}
	return append(env, "GOOS=linux", "GOARCH="+arch, "CGO_ENABLED=0", "GOWORK=off")
}

// recordName restricts immutable archives to a single portable directory name.
var recordName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]*$`)

// RecordPath rejects collisions before an expensive run. Callers still create
// the final directory exclusively to protect against simultaneous runs.
func RecordPath(root, name string) (string, error) {
	if !recordName.MatchString(name) {
		return "", errors.New("use a record name with letters, digits, underscores or hyphens")
	}
	dest := filepath.Join(root, name)
	if _, err := os.Lstat(dest); err == nil {
		return "", fmt.Errorf("record already exists at %s", dest)
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	return dest, nil
}

// Number rounds only the display value, using the same units as the saved reports.
func Number(n float64, digits int) string {
	s := strconv.FormatFloat(math.Abs(n), 'f', digits, 64)
	whole, _, _ := strings.Cut(s, ".")
	for i := len(whole) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	if math.Signbit(n) {
		return "-" + s
	}
	return s
}

// Median preserves trial order for subsequent comparisons and CSV export.
// Empty series have no measurement and must never be reported as zero.
func Median(values []float64) float64 {
	if len(values) == 0 {
		return math.NaN()
	}
	v := slices.Clone(values)
	slices.Sort(v)
	mid := len(v) / 2
	if len(v)%2 == 0 {
		return (v[mid-1] + v[mid]) / 2
	}
	return v[mid]
}
