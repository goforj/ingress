package report

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"strings"
)

// validateJSON rejects duplicate keys and trailing values that obscure recorded provenance.
func validateJSON(data []byte) error {
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	if err := validateValue(d, 0); err != nil {
		return err
	}
	if _, err := d.Token(); err != io.EOF {
		return fmt.Errorf("Unexpected trailing JSON input")
	}
	return nil
}

// validateValue bounds nesting and rejects ambiguous object members at every level.
func validateValue(d *json.Decoder, depth int) error {
	if depth > 128 {
		return fmt.Errorf("JSON nesting exceeds report limit")
	}
	token, err := d.Token()
	if err != nil {
		return err
	}
	delim, ok := token.(json.Delim)
	if !ok {
		return nil
	}
	switch delim {
	case '{':
		seen := map[string]bool{}
		for d.More() {
			key, err := d.Token()
			if err != nil {
				return err
			}
			name, ok := key.(string)
			if !ok || seen[name] {
				return fmt.Errorf("Duplicate or invalid JSON key %v", key)
			}
			seen[name] = true
			if err = validateValue(d, depth+1); err != nil {
				return err
			}
		}
	case '[':
		for d.More() {
			if err = validateValue(d, depth+1); err != nil {
				return err
			}
		}
	default:
		return fmt.Errorf("Unexpected JSON delimiter")
	}
	_, err = d.Token()
	return err
}

// validNumber accepts finite nonnegative measurements and exact integer counters.
func validNumber(value any, integer bool) bool {
	v, ok := value.(json.Number)
	if !ok {
		return false
	}
	n, err := v.Float64()
	return err == nil && !math.IsNaN(n) && !math.IsInf(n, 0) && n >= 0 && (!integer || (n == math.Trunc(n) && n <= 9007199254740991))
}

// validString distinguishes missing metadata from an explicitly recorded value.
func validString(value any) bool {
	v, ok := value.(string)
	return ok && strings.TrimSpace(v) != ""
}

// validatePlan bounds work before building the expected trial set.
func validatePlan(p Plan, samples int) error {
	if (p.Schema != 1 && p.Schema != 2) || p.Seconds < 1 || p.Seconds > 86400 || p.Repeat < 1 || len(p.Cases) == 0 || len(p.Cases) > 1000 || p.Repeat > samples || len(p.Cases) > samples {
		return fmt.Errorf("Incomplete or incompatible run plan")
	}
	if p.Started == "" || p.Commit == "" || p.Workload == "" || p.Image == "" {
		return fmt.Errorf("Missing run provenance")
	}
	for mode, clients := range p.Cases {
		if strings.TrimSpace(mode) == "" || strings.Contains(mode, "/") || clients < 1 || clients > 10000000 {
			return fmt.Errorf("Invalid workload configuration")
		}
	}
	return nil
}

// validateSample checks required measurements and historically optional counters before aggregation.
func validateSample(row Sample, p Plan) error {
	if !validString(row["mode"]) || !validString(row["engine"]) {
		return fmt.Errorf("Missing sample identity")
	}
	required := []string{"clients", "trial", "elapsed", "verified", "rate", "errors", "p50_us", "p99_us", "peak_bytes"}
	if p.Schema == 2 {
		required = append(required, "cpu_seconds")
	}
	if row["mode"] == "events" {
		required = append(required, "first_p99_us")
	}
	if p.Profile && row["engine"] == "go" {
		required = append(required, "proxy_allocs", "proxy_bytes", "gc_cycles", "gc_cpu_seconds", "pause_ns", "syscr", "syscw")
	}
	for _, field := range required {
		if _, ok := row[field]; !ok {
			return fmt.Errorf("Missing sample measurement %s", field)
		}
	}
	for field, value := range row {
		var integer bool
		switch field {
		case "clients", "trial", "verified", "errors", "peak_bytes", "proxy_allocs", "proxy_bytes",
			"gc_cycles", "pause_ns", "syscr", "syscw", "heap_alloc", "heap_inuse", "stack_inuse", "runtime_bytes":
			integer = true
		case "elapsed", "rate", "p50_us", "p99_us", "first_p99_us", "cpu_seconds",
			"user_cpu_seconds", "system_cpu_seconds", "warm_seconds", "gc_cpu_seconds":
			integer = false
		default:
			continue
		}
		if !validNumber(value, integer) {
			return fmt.Errorf("Invalid sample measurement %s", field)
		}
	}
	if number(row["trial"]) < 1 || number(row["trial"]) > float64(p.Repeat) {
		return fmt.Errorf("Invalid sample trial")
	}
	_, user := row["user_cpu_seconds"]
	_, system := row["system_cpu_seconds"]
	if user != system {
		return fmt.Errorf("Incomplete sample CPU breakdown")
	}
	heap := false
	for _, field := range []string{"heap_alloc", "heap_inuse", "stack_inuse", "runtime_bytes"} {
		_, ok := row[field]
		heap = heap || ok
	}
	if heap {
		for _, field := range []string{"heap_alloc", "heap_inuse", "stack_inuse", "runtime_bytes"} {
			if _, ok := row[field]; !ok {
				return fmt.Errorf("Incomplete sample heap snapshot")
			}
		}
	}
	return nil
}
