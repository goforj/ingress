package report

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/goforj/ingress/scripts/internal/lab"
)

// TestLiveCSVOrder re-encodes live-style unordered events before rendering.
// Reading an existing JSONL file alone cannot catch field reordering at capture.
func TestLiveCSVOrder(t *testing.T) {
	for _, name := range []string{"unified", "tls-api-clean-heap", "pooled-native-clean"} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			src := os.DirFS(filepath.Join(lab.Bench(), "records", name))
			if err := os.CopyFS(dir, src); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(dir, "samples.jsonl")
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			var stream bytes.Buffer
			for line := range bytes.Lines(raw) {
				var row Sample
				if err := json.Unmarshal(line, &row); err != nil {
					t.Fatal(err)
				}
				if err := WriteSample(&stream, row); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.WriteFile(path, stream.Bytes(), 0600); err != nil {
				t.Fatal(err)
			}
			csv := filepath.Join(dir, "results.csv")
			want, err := os.ReadFile(csv)
			if err != nil {
				t.Fatal(err)
			}
			if ok, err := Render(dir, "", nil); !ok || err != nil {
				t.Fatalf("replay %v, %v", ok, err)
			}
			got, err := os.ReadFile(csv)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got, want) {
				a, _, _ := bytes.Cut(got, []byte("\n"))
				b, _, _ := bytes.Cut(want, []byte("\n"))
				t.Fatalf("live CSV differs from archive\nheader %s\nwant   %s", a, b)
			}
		})
	}
}
