// Package deploy runs isolated deployment workloads and reconciles saved evidence.
package deploy

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"
)

const receiptPlan = "warm:5:50:50:0,deploy:175:50:50:0"
const controllerPath = "internal/hello/controller.go"

// receiptRecord preserves the full audit, including duplicate committed requests.
type receiptRecord struct {
	Expected   int      `json:"expected"`
	Received   int      `json:"received"`
	Missing    []string `json:"missing"`
	Unexpected []string `json:"unexpected"`
	Duplicates int      `json:"duplicates"`
}

// expectedIDs mirrors the driver's fifth-request POST schedule across warmup.
func expectedIDs() map[string]bool {
	ids := map[string]bool{}
	for second := 0; second < 180; second++ {
		for index := 0; index < 50; index++ {
			if (index+second)%5 == 0 {
				ids[fmt.Sprintf("0-%d-%d", second, index)] = true
			}
		}
	}
	return ids
}

// reconcile retains missing and unexpected IDs so totals cannot conceal corruption.
func reconcile(ids []string) receiptRecord {
	expected := expectedIDs()
	actual := map[string]bool{}
	r := receiptRecord{Expected: len(expected), Received: len(ids), Missing: []string{}, Unexpected: []string{}}
	for _, id := range ids {
		actual[id] = true
	}
	for id := range expected {
		if !actual[id] {
			r.Missing = append(r.Missing, id)
		}
	}
	for id := range actual {
		if !expected[id] {
			r.Unexpected = append(r.Unexpected, id)
		}
	}
	r.Duplicates = len(ids) - len(actual)
	sort.Strings(r.Missing)
	sort.Strings(r.Unexpected)
	return r
}

// verified requires both independently captured persistence audits.
func verified(records map[string]receiptRecord) bool {
	for _, phase := range []string{"deployed", "recreated"} {
		r, ok := records[phase]
		if !ok || r.Expected != 1800 || r.Received != 1800 || r.Duplicates != 0 || r.Missing == nil || r.Unexpected == nil || len(r.Missing) != 0 || len(r.Unexpected) != 0 {
			return false
		}
	}
	return true
}

// migration changes only a recognized generated scaffold.
func (r *runner) migration(shop, name, up, down string) error {
	if _, err := r.run(shop, nil, "forj", "make:migration", name, "--no-open"); err != nil {
		return err
	}
	paths, err := filepath.Glob(filepath.Join(shop, "migrations/app/default", "*_"+name+".go"))
	if err != nil {
		return err
	}
	if len(paths) != 1 {
		return fmt.Errorf("expected one migration scaffold for %s", name)
	}
	source, err := read(paths[0])
	if err != nil {
		return err
	}
	if strings.Count(source, "// New table") != 2 || !strings.Contains(source, "// Down reverses") {
		return fmt.Errorf("unexpected migration scaffold")
	}
	head, tail, _ := strings.Cut(source, "// Down reverses")
	text := strings.Split(head, "// New table")[0] + up + "\n}\n\n// Down reverses" + strings.Split(tail, "// New table")[0] + down + "\n}\n"
	if err = write(paths[0], text); err != nil {
		return err
	}
	_, err = r.run("", nil, "gofmt", "-w", paths[0])
	return err
}

// initializeReceipts installs the database-backed controller and initial schema.
func (r *runner) initializeReceipts(shop, controller, project string) error {
	text, err := template("receipts.go.tmpl")
	if err != nil {
		return err
	}
	if err = write(controller, strings.ReplaceAll(text, "MODULE/", "example.com/"+project+"/")); err != nil {
		return err
	}
	return r.migration(
		shop, "create_receipts",
		`s.CreateTable("receipts", schema.ID("id"), schema.Text("request_id").Unique(), schema.Text("payload"))`,
		`s.DropTable("receipts")`,
	)
}

// expandReceipts keeps the original handler compatible with the expanded schema.
func (r *runner) expandReceipts(shop string) error {
	return r.migration(shop, "add_note", `s.AddColumn("receipts", schema.Text("note").Nullable())`, `s.DropColumn("receipts", "note")`)
}
