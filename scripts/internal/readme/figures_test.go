package readme

import (
	"encoding/xml"
	"math"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/goforj/ingress/scripts/internal/lab"
	"github.com/goforj/ingress/scripts/internal/report"
)

// svgText captures row labels and positioning without depending on attribute order.
type svgText struct {
	Class string `xml:"class,attr"`
	Y     int    `xml:"y,attr"`
	Value string `xml:",chardata"`
}

// svgData covers both the four-proxy bar charts and tabular phone layouts.
type svgData struct {
	Role   string    `xml:"role,attr"`
	Width  int       `xml:"width,attr"`
	Title  string    `xml:"title"`
	Desc   string    `xml:"desc"`
	Style  string    `xml:"style"`
	Text   []svgText `xml:"text"`
	Groups []struct {
		Class string    `xml:"class,attr"`
		Text  []svgText `xml:"text"`
		Rects []struct {
			Kind  string  `xml:"class,attr"`
			X     int     `xml:"x,attr"`
			Width float64 `xml:"width,attr"`
		} `xml:"rect"`
	} `xml:"g"`
}

// figure checks SVG accessibility and theme support before comparing values.
func figure(t *testing.T, data string) svgData {
	t.Helper()
	var doc svgData
	if err := xml.Unmarshal([]byte(data), &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Role != "img" || doc.Title == "" || doc.Desc == "" || !strings.Contains(doc.Style, "prefers-color-scheme: dark") {
		t.Fatal("figure lost its title, text equivalent or theme")
	}
	return doc
}

// TestComparisonFigures checks both layouts against the unrounded measurements.
func TestComparisonFigures(t *testing.T) {
	r := recorded(t, featured)
	images := map[string]string{}
	if err := figures(r, images); err != nil {
		t.Fatal(err)
	}
	for stem, fields := range map[string][3][2]string{
		"throughput": {{"http", "rate"}, {"api", "rate"}, {"tls", "rate"}},
		"mixed-api":  {{"api", "p99_us"}, {"api", "cpu_seconds"}, {"api", "peak_bytes"}},
	} {
		wide := figure(t, images[stem+".svg"])
		compact := figure(t, images[stem+"-compact.svg"])
		if wide.Desc != compact.Desc || compact.Width >= wide.Width {
			t.Fatalf("inconsistent %s layouts", stem)
		}
		for _, doc := range []svgData{wide, compact} {
			if len(doc.Groups) != 4 {
				t.Fatalf("%s has %d proxy rows", stem, len(doc.Groups))
			}
			for i, engine := range lab.Engines("") {
				row := doc.Groups[i]
				var labels []string
				var ys []int
				for _, text := range row.Text {
					switch text.Class {
					case "value":
						labels = append(labels, text.Value)
					case "key":
						if text.Value != lab.Label(engine) || slices.Contains(ys, text.Y) {
							t.Fatalf("bad row label %+v", text)
						}
						ys = append(ys, text.Y)
					}
				}
				if row.Class != engine || len(row.Rects) != 6 || len(labels) != 3 || doc.Width == compact.Width && len(ys) != 3 {
					t.Fatalf("bad %s row for %s", stem, engine)
				}
				for j, field := range fields {
					mode, metric := field[0], field[1]
					samples := r.Group(mode, engine)
					if want := report.Cell(samples, metric); labels[j] != want || !strings.Contains(doc.Desc, lab.Label(engine)+" "+want) {
						t.Errorf("bad label %s %s %s", engine, mode, metric)
					}
					var largest float64
					for _, key := range lab.Engines("") {
						largest = max(largest, report.Measurement(r.Group(mode, key), metric))
					}
					rail, bar := row.Rects[2*j], row.Rects[2*j+1]
					if rail.Kind != "rail" || bar.Kind != "bar" || rail.X != bar.X || rail.Width <= 0 || math.Abs(bar.Width/rail.Width-report.Measurement(samples, metric)/largest) > 0.00003 {
						t.Errorf("bad scale for %s %s %s", engine, mode, metric)
					}
				}
			}
		}
	}
}

// TestRateFigures keeps table cells and client counts tied to the same workload.
func TestRateFigures(t *testing.T) {
	r, full := recorded(t, featured), recorded(t, sweep)
	images := map[string]string{}
	text, err := snapshot(r, full, images)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, heading string
		count         int
	}{
		{"requests.svg", "Requests/s", 3}, {"workloads.svg", "Operations/s", 10}, {"workloads-compact.svg", "Operations/s", 10},
	} {
		doc := figure(t, images[tc.name])
		_, rest, ok := strings.Cut(text, "| "+tc.heading+" |")
		if !ok || !strings.Contains(text, "docs/images/"+tc.name) || len(doc.Groups) != 4*(1+tc.count) {
			t.Fatalf("bad rate table %s", tc.name)
		}
		lines := strings.Split(rest, "\n")
		for i := 0; i <= tc.count; i++ {
			var cells []string
			if i > 0 {
				cells = strings.Split(lines[i+1], "|")[2:6]
			}
			for j, key := range lab.Engines("") {
				group := doc.Groups[i*4+j]
				want := lab.Label(key)
				if i > 0 {
					want = strings.TrimSpace(cells[j])
					if !strings.Contains(doc.Desc, lab.Label(key)+" "+want) {
						t.Errorf("missing text equivalent %s %s", key, want)
					}
				}
				if group.Class != key || len(group.Text) != 1 || group.Text[0].Value != want {
					t.Errorf("inconsistent %s row %d, proxy %s", tc.name, i, key)
				}
			}
		}
		var counts []string
		for _, txt := range doc.Text {
			if txt.Class == "clients" {
				counts = append(counts, txt.Value)
			}
		}
		if tc.name == "workloads.svg" {
			want := []string{"Clients"}
			for _, w := range workloads {
				value := lab.Number(float64(full.Plan.Cases[w.mode]), 0)
				want = append(want, value)
				if !strings.Contains(doc.Desc, "("+value+" clients)") {
					t.Errorf("missing client count %s", value)
				}
			}
			if !slices.Equal(counts, want) {
				t.Errorf("clients %v, want %v", counts, want)
			}
		} else if len(counts) > 0 {
			t.Errorf("unexpected clients on compact layout %s", tc.name)
		}
	}
}

// TestBanners keeps the two widths theme-aware without losing the compact source.
func TestBanners(t *testing.T) {
	root := lab.Root()
	header, _, _ := strings.Cut(read(t, filepath.Join(root, "README.md")), "</h1>")
	if strings.Contains(header, "prefers-color-scheme") || !strings.Contains(header, `media="(max-width: 600px)"`) {
		t.Error("GitHub needs a width-only source")
	}
	logo := read(t, filepath.Join(root, "docs/images/logo.svg"))
	for _, name := range []string{"ingress.svg", "ingress-compact.svg"} {
		art := read(t, filepath.Join(root, "docs/images", name))
		if !strings.Contains(header, "docs/images/"+name) || !strings.Contains(art, "prefers-color-scheme: dark") {
			t.Errorf("missing responsive banner %s", name)
		}
		for _, protocol := range []string{"HTTPS", "TCP", "UDP"} {
			if !strings.Contains(art, `aria-label="`+protocol+`"`) {
				t.Errorf("%s missing on %s", protocol, name)
			}
		}
		_, gateway, ok := strings.Cut(art, `id="ingress"`)
		if !ok {
			t.Fatal("missing gateway")
		}
		gateway, _, _ = strings.Cut(gateway, "</g>")
		for _, face := range []string{"front", "tip"} {
			before, _, ok := strings.Cut(logo, `" fill="url(#`+face+`)"`)
			index := strings.LastIndex(before, `d="`)
			if !ok || index < 0 || !strings.Contains(gateway, before[index:]+`"`) {
				t.Errorf("%s lost %s outline", name, face)
			}
		}
	}
}
