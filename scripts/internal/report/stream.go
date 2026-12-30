package report

import (
	"encoding/json"
	"io"
	"slices"
)

// WriteSample preserves the on-disk column order for new runs. CSV readers use
// the first occurrence of each field, including counters added by profiles.
func WriteSample(w io.Writer, row Sample) error {
	order := []string{"kind", "arch", "kernel", "cpus", "cpu_model", "docker", "image_id"}
	if row["kind"] == "sample" {
		order = []string{"kind", "engine", "mode", "trial", "clients"}
		counters := []string{"peak_bytes", "cpu_seconds", "user_cpu_seconds", "system_cpu_seconds"}
		var fields []string
		for key := range row {
			if !slices.Contains(order, key) && !slices.Contains(counters, key) {
				fields = append(fields, key)
			}
		}
		slices.Sort(fields)
		order = append(order, fields...)
		order = append(order, counters...)
	}
	return json.NewEncoder(w).Encode(orderedObject(row, order))
}
