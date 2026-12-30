package soak

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/goforj/ingress/scripts/internal/lab"
	"goforj.dev/command"
)

// fixture creates deterministic historical traffic with one certificate renewal.
func fixture(t *testing.T) (string, plan, []sample) {
	t.Helper()
	folder := t.TempDir()
	p := plan{Start: 1800000000, Minutes: 16, Arch: "test", Docker: "test", Images: map[string]string{}, ImageIDs: map[string]string{}}
	for _, n := range historical {
		p.Images[n] = n
		p.ImageIDs[n] = n
	}
	rows := []sample{}
	for minute := 0; minute <= p.Minutes; minute++ {
		for _, engine := range historical {
			r := sample{
				Engine: engine,
				Minute: minute,
				Time:   p.Start + int64(minute)*60 + 2,
				CPU:    100 + int64(minute)*600000,
				Anon:   float64(minute) * 1048576,
				Memory: float64(minute+1) * 1048576,
			}
			if minute > 0 {
				r.Traffic = map[string]counter{}
				for mode, count := range schedule(engine, minute) {
					r.Traffic[mode] = counter{Verified: count, P99: float64(minute) * 100, Max: float64(minute) * 200}
				}
			}
			if isGo(engine) {
				r.Expires = time.Unix(p.Start+900+int64(minute/10)*600, 0).UTC().Format(time.RFC3339)
			}
			rows = append(rows, r)
		}
	}
	writeFixture(t, folder, p, rows)
	return folder, p, rows
}

// writeFixture preserves each modified replay fixture as complete JSONL records.
func writeFixture(t *testing.T, folder string, p plan, rows []sample) {
	t.Helper()
	data, e := json.Marshal(p)
	if e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(filepath.Join(folder, "plan.json"), data, 0600); e != nil {
		t.Fatal(e)
	}
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	for _, r := range rows {
		if e = enc.Encode(r); e != nil {
			t.Fatal(e)
		}
	}
	if e = os.WriteFile(filepath.Join(folder, "samples.jsonl"), b.Bytes(), 0600); e != nil {
		t.Fatal(e)
	}
}

// TestArchives requires byte parity for every archived report and memory figure.
func TestArchives(t *testing.T) {
	count := 0
	for _, root := range []string{"soaks", "observations"} {
		dirs, e := os.ReadDir(filepath.Join(lab.Bench(), root))
		if e != nil {
			t.Fatal(e)
		}
		for _, dir := range dirs {
			folder := filepath.Join(lab.Bench(), root, dir.Name())
			if _, e = os.Stat(filepath.Join(folder, "samples.jsonl.gz")); e != nil {
				continue
			}
			t.Run(root+"/"+dir.Name(), func(t *testing.T) {
				files, passed, e := Artifacts(folder)
				if e != nil {
					t.Fatal(e)
				}
				if passed != (root == "soaks") {
					t.Fatalf("verdict %v", passed)
				}
				for name, data := range files {
					want, e := os.ReadFile(filepath.Join(folder, name))
					if e != nil {
						t.Fatal(e)
					}
					expected := string(want)
					if data != expected {
						a, b := strings.Split(data, "\n"), strings.Split(expected, "\n")
						for i := range min(len(a), len(b)) {
							if a[i] != b[i] {
								t.Fatalf("%s line %d\ngot %s\nwant %s", name, i+1, a[i], b[i])
							}
						}
						t.Fatalf("%s length %d vs %d", name, len(data), len(expected))
					}
				}
			})
			count++
		}
	}
	if count == 0 {
		t.Fatal("no archived samples")
	}
}

// TestSchedule covers supported protocols and alternating route observations.
func TestSchedule(t *testing.T) {
	for _, tt := range []struct {
		engine string
		minute int
		total  int64
	}{{"native", 1, 6620}, {"pooled", 2, 3420}, {"nginx", 1, 6560}, {"caddy", 1, 5960}} {
		var sum int64
		for _, v := range schedule(tt.engine, tt.minute) {
			sum += v
		}
		if sum != tt.total {
			t.Fatalf("%+v got %d", tt, sum)
		}
	}
	if schedule("traefik", 1)["redirect301"] != 300 || schedule("pooled", 5)["h2_green"] != 60 || schedule("pooled", 6)["h2_green"] != 25 || schedule("native", 10)["h2_blue"] != 60 {
		t.Fatal("wrong cycle")
	}
}

// TestReplay checks computed values, compressed input, and mobile summary agreement.
func TestReplay(t *testing.T) {
	folder, p, rows := fixture(t)
	files, passed, e := Artifacts(folder)
	if e != nil || !passed {
		t.Fatal(passed, e)
	}
	for _, s := range []string{
		"| Certificate expiry advances | 1 | 1 |",
		"| Verified share of schedule (%) | 100.000 | 100.000 |",
		"| CPU use (% of one core) | 1.00 |", "| Anonymous memory, first 8 min (MiB) | 4.50 |",
		"| Anonymous memory, last 8 min (MiB) | 12.50 |", "| API p99, median minute (ms) | 0.85 |",
		"| Most UDP sockets | N/A |", "| Switches with both backends observed | 4 | 4 |",
	} {
		if !strings.Contains(files["report.md"], s) {
			t.Errorf("missing %s", s)
		}
	}
	for i := range rows {
		if rows[i].Minute == 0 {
			rows[i].Anon += 200 * 1048576
		} else {
			rows[i].Anon += float64(i%5) * 1048576
		}
	}
	writeFixture(t, folder, p, rows)
	files, _, e = Artifacts(folder)
	if e != nil {
		t.Fatal(e)
	}
	var svg struct {
		Role  string   `xml:"role,attr"`
		Texts []string `xml:"text"`
		Desc  string   `xml:"desc"`
	}
	if e = xml.Unmarshal([]byte(files["memory-compact.svg"]), &svg); e != nil {
		t.Fatal(e)
	}
	if svg.Role != "img" || !strings.Contains(svg.Desc, "8-minute medians") || len(svg.Texts) != 26 {
		t.Fatalf("bad summary %+v", svg)
	}
	for i, engine := range historical {
		want := []string{label(engine), fmtFloat(4.5 + float64(i)), fmtFloat(12.5 + float64(i)), fmtFloat(16 + float64(i))}
		for j, v := range want {
			if svg.Texts[5+i*4+j] != v {
				t.Fatalf("summary got %s want %s", svg.Texts[5+i*4+j], v)
			}
		}
	}
	data, e := samples(folder)
	if e != nil {
		t.Fatal(e)
	}
	var compressed bytes.Buffer
	z := gzip.NewWriter(&compressed)
	_, _ = z.Write(data)
	_ = z.Close()
	if e = os.WriteFile(filepath.Join(folder, "samples.jsonl.gz"), compressed.Bytes(), 0600); e != nil {
		t.Fatal(e)
	}
	_ = os.Remove(filepath.Join(folder, "samples.jsonl"))
	got, e := samples(folder)
	if e != nil || !bytes.Equal(got, data) {
		t.Fatal("compressed replay", e)
	}
}

// fmtFloat formats fixture expectations independently of the chart summary code.
func fmtFloat(v float64) string { return fmt.Sprintf("%.2f", v) }

// TestPlansAndSamples rejects invalid plans, missing minutes, and inconsistent observations.
func TestPlansAndSamples(t *testing.T) {
	for _, kind := range []string{"zero", "long", "images", "ids", "duplicate", "engine", "minute", "late", "early", "cpu", "traffic", "empty", "partial", "extra"} {
		t.Run(kind, func(t *testing.T) {
			folder, p, rows := fixture(t)
			switch kind {
			case "zero":
				p.Minutes = 0
			case "long":
				p.Minutes = 1441
			case "images":
				p.Images = map[string]string{}
			case "ids":
				p.ImageIDs = map[string]string{}
			case "duplicate":
				for k := range p.ImageIDs {
					p.ImageIDs[k] = "same"
				}
			case "engine":
				rows[10].Engine = "nginx"
			case "minute":
				rows[10].Minute = 1
			case "late":
				rows[10].Time = p.Start + 180
			case "early":
				rows[10].Time = p.Start + 119
			case "cpu":
				rows[10].CPU = 0
			case "traffic":
				rows[10].Traffic = nil
			case "empty":
				rows = nil
			case "partial":
				rows = rows[:len(rows)-3]
			case "extra":
				rows = append(rows, rows[10])
			}
			writeFixture(t, folder, p, rows)
			if _, _, e := load(folder, false); e == nil {
				t.Fatal("accepted invalid input")
			}
		})
	}
}

// TestProgress never passes an incomplete run and ignores a torn trailing JSON object.
func TestProgress(t *testing.T) {
	folder, p, rows := fixture(t)
	writeFixture(t, folder, p, rows[:len(rows)-3])
	f, e := os.OpenFile(filepath.Join(folder, "samples.jsonl"), os.O_APPEND|os.O_WRONLY, 0600)
	if e != nil {
		t.Fatal(e)
	}
	_, _ = f.WriteString(`{"engine":`)
	_ = f.Close()
	p, s, e := load(folder, true)
	if e != nil {
		t.Fatal(e)
	}
	text, passed, e := report(p, s)
	if e != nil || passed || !strings.Contains(text, "In progress.** 15 of 16 minutes") {
		t.Fatal(text, passed, e)
	}
	writeFixture(t, folder, p, rows[:9])
	if _, _, e = load(folder, true); e == nil {
		t.Fatal("accepted startup only")
	}
}

// TestFailures retains traffic, route, certificate and OOM failure verdicts.
func TestFailures(t *testing.T) {
	cases := map[string]func([]sample){"no burst": func(r []sample) { delete(r[1].Traffic, "burst") }, "empty": func(r []sample) { c := r[1].Traffic["api"]; c.Verified = 0; r[1].Traffic["api"] = c }, "error": func(r []sample) { c := r[1].Traffic["api"]; c.Errors = 1; r[1].Traffic["api"] = c }, "handover": func(r []sample) { delete(r[1].Traffic, "h2_green") }, "stale": func(r []sample) { r[4].Traffic["h2_blue"] = r[4].Traffic["h2_green"]; delete(r[4].Traffic, "h2_green") }, "oom": func(r []sample) { r[1].Kills = 1 }, "expiry": func(r []sample) { r[2].Expires = "" }, "certificate": func(r []sample) { r[2].CertificateError = true }, "expired": func(r []sample) { r[1].Expires = "2020-01-01T00:00:00Z" }, "backwards": func(r []sample) { r[3].Expires = "2027-01-15T08:05:00Z" }, "renewal": func(r []sample) {
		for i := range r {
			r[i].Expires = "2027-01-16T08:05:00Z"
		}
	}}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			folder, _, _ := fixture(t)
			p, s, e := load(folder, false)
			if e != nil {
				t.Fatal(e)
			}
			change(s["pooled"])
			text, passed, e := report(p, s)
			if e != nil || passed || !strings.Contains(text, "Issues detected") {
				t.Fatal(passed, e)
			}
		})
	}
	for _, kind := range []string{"errors", "verified", "negative latency", "excess latency"} {
		t.Run(kind, func(t *testing.T) {
			folder, _, _ := fixture(t)
			p, s, e := load(folder, false)
			if e != nil {
				t.Fatal(e)
			}
			c := s["native"][1].Traffic["api"]
			switch kind {
			case "errors":
				c.Errors = -1
			case "verified":
				c.Verified = -1
			case "negative latency":
				c.P99 = -1
			case "excess latency":
				c.P99 = 9999
			}
			s["native"][1].Traffic["api"] = c
			if _, _, e = report(p, s); e == nil {
				t.Fatal("accepted bad counters")
			}
		})
	}
}

// TestRecord checks archive inputs, failed-run policy, cleanup and collision protection.
func TestRecord(t *testing.T) {
	folder, p, rows := fixture(t)
	root := filepath.Join(t.TempDir(), "archive")
	text, e := record(folder, root, "pilot", false)
	if e != nil || !strings.Contains(text, "checks passing") {
		t.Fatal(e)
	}
	dest := filepath.Join(root, "pilot")
	a, _ := samples(folder)
	b, e := samples(dest)
	if e != nil || !bytes.Equal(a, b) {
		t.Fatal("raw samples differ", e)
	}
	files, _, e := Artifacts(dest)
	if e != nil {
		t.Fatal(e)
	}
	for name, want := range files {
		got, e := os.ReadFile(filepath.Join(dest, name))
		if e != nil || string(got) != want {
			t.Fatal(name, e)
		}
	}
	for _, name := range []string{"pilot", "../other"} {
		if _, e = record(folder, root, name, false); e == nil {
			t.Fatal("accepted collision or traversal")
		}
	}
	if _, e = record(folder, root, "passing", true); e == nil {
		t.Fatal("accepted passing failed archive")
	}
	rows[9].Traffic["api"] = counter{Errors: 2}
	writeFixture(t, folder, p, rows)
	if _, e = record(folder, root, "bad", false); e == nil {
		t.Fatal("accepted failed pass")
	}
	if _, e = os.Stat(filepath.Join(root, "bad")); !os.IsNotExist(e) {
		t.Fatal("left partial archive")
	}
	text, e = record(folder, root, "failed", true)
	if e != nil || !strings.Contains(text, "| NGINX | `api` | 2 | 1 | 1 |") {
		t.Fatal(text, e)
	}
	writeFixture(t, folder, p, nil)
	if _, e = record(folder, root, "missing", true); e == nil {
		t.Fatal("accepted incomplete archive")
	}
	if _, e = os.Stat(filepath.Join(root, "missing")); !os.IsNotExist(e) {
		t.Fatal("left incomplete archive")
	}
}

// TestFourProxies retains unified naming in reports, errors, and figures.
func TestFourProxies(t *testing.T) {
	folder, p, rows := fixture(t)
	p.Images = map[string]string{}
	p.ImageIDs = map[string]string{}
	for _, n := range current {
		p.Images[n] = n
		p.ImageIDs[n] = n
	}
	four := []sample{}
	for _, r := range rows {
		if r.Engine == "pooled" {
			continue
		}
		if r.Engine == "native" {
			r.Engine = "go"
		}
		four = append(four, r)
	}
	writeFixture(t, folder, p, four)
	files, passed, e := Artifacts(folder)
	if e != nil || !passed || !strings.Contains(files["report.md"], "| Metric | GoForj | Traefik | Caddy | NGINX |") || !strings.Contains(files["report.md"], "all four proxies, sampled") {
		t.Fatal(passed, e)
	}
	c := four[4].Traffic["api"]
	c.Errors = 1
	four[4].Traffic["api"] = c
	writeFixture(t, folder, p, four)
	files, passed, e = Artifacts(folder)
	if e != nil || passed || !strings.Contains(files["report.md"], "| GoForj | `api` | 1 | 1 | 1 |") {
		t.Fatal(passed, e)
	}
}

// TestReportCommand checks progress, malformed inputs and mutually exclusive modes.
func TestReportCommand(t *testing.T) {
	folder, _, _ := fixture(t)
	for _, args := range [][]string{{folder}, {folder, "--progress", "--record", "bad"}, {filepath.Join(folder, "missing")}} {
		var out bytes.Buffer
		app := command.New("soak-report")
		app.Root(&ReportCommand{})
		app.Streams(strings.NewReader(""), &out, &out)
		e := app.Run(context.Background(), args)
		if len(args) == 1 && args[0] == folder {
			if e != nil {
				t.Fatal(e)
			}
		} else if e == nil {
			t.Fatal("accepted invalid command")
		}
	}
}

// TestMissingFields rejects absent required counters and null JSON values.
func TestMissingFields(t *testing.T) {
	for _, key := range []string{"verified", "errors", "p99_us", "max_us"} {
		for _, null := range []bool{false, true} {
			raw := map[string]any{"verified": 1, "errors": 0, "p99_us": 1, "max_us": 2}
			if null {
				raw[key] = nil
			} else {
				delete(raw, key)
			}
			data, _ := json.Marshal(raw)
			var c counter
			if e := json.Unmarshal(data, &c); e == nil {
				t.Fatalf("accepted missing %s", key)
			}
		}
	}
	folder, _, _ := fixture(t)
	data, e := samples(folder)
	if e != nil {
		t.Fatal(e)
	}
	data = bytes.Replace(data, []byte(`"cpu_us":100,`), nil, 1)
	if e = os.WriteFile(filepath.Join(folder, "samples.jsonl"), data, 0600); e != nil {
		t.Fatal(e)
	}
	if _, _, e = load(folder, false); e == nil {
		t.Fatal("accepted missing sample counter")
	}
}

// TestSaveAndCommandModes preserves generated files and exit verdicts for failed runs.
func TestSaveAndCommandModes(t *testing.T) {
	folder, p, rows := fixture(t)
	text, passed, e := save(folder)
	if e != nil || !passed {
		t.Fatal(passed, e)
	}
	got, e := os.ReadFile(filepath.Join(folder, "report.md"))
	if e != nil || string(got) != text {
		t.Fatal("saved report differs", e)
	}
	archiveRoot := t.TempDir()
	t.Setenv("INGRESS_ROOT", archiveRoot)
	for _, args := range [][]string{{folder, "--record", "pilot"}, {folder, "--save-failed", "passing"}} {
		app := command.New("soak-report")
		app.Root(&ReportCommand{})
		var out bytes.Buffer
		app.Streams(strings.NewReader(""), &out, &out)
		e = app.Run(context.Background(), args)
		if args[1] == "--record" {
			if e != nil {
				t.Fatal(e)
			}
		} else if e == nil {
			t.Fatal("recorded passing run as failed")
		}
	}
	entry := rows[9].Traffic["api"]
	entry.Errors = 2
	rows[9].Traffic["api"] = entry
	writeFixture(t, folder, p, rows)
	text, passed, e = save(folder)
	if e != nil || passed || !strings.Contains(text, "Issues detected") {
		t.Fatal(passed, e)
	}
	for _, args := range [][]string{{folder}, {folder, "--save-failed", "failure"}} {
		app := command.New("soak-report")
		app.Root(&ReportCommand{})
		var out bytes.Buffer
		app.Streams(strings.NewReader(""), &out, &out)
		if e = app.Run(context.Background(), args); !errors.Is(e, lab.ErrFailed) {
			t.Fatal("wrong failed verdict", e)
		}
	}
}

// TestEmptyArchiveNames rejects explicit empty flags instead of replaying the input.
func TestEmptyArchiveNames(t *testing.T) {
	folder, _, _ := fixture(t)
	for _, args := range [][]string{
		{folder, "--record", ""},
		{folder, "--save-failed", ""},
		{folder, "--record="},
		{folder, "--save-failed="},
		{folder, "--progress", "--record="},
		{folder, "--record=", "--save-failed="},
	} {
		t.Run(strings.Join(args[1:], " "), func(t *testing.T) {
			app := command.New("soak-report")
			app.Root(&ReportCommand{})
			var out bytes.Buffer
			app.Streams(strings.NewReader(""), &out, &out)
			err := app.Run(context.Background(), args)
			var usage *lab.UsageError
			if !errors.As(err, &usage) {
				t.Fatalf("expected usage error: %v", err)
			}
			if out.Len() != 0 {
				t.Fatalf("printed report for empty archive name: %s", out.String())
			}
		})
	}
}
