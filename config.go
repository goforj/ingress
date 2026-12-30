package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// render creates one self-contained snapshot so routes and configuration cannot diverge.
func render(routes []route) ([]byte, string, error) {
	_, err := issuer()
	if err != nil {
		return nil, "", err
	}
	slices.SortFunc(routes, func(a, b route) int {
		if a.Project == b.Project {
			return strings.Compare(a.Listen, b.Listen)
		}
		return strings.Compare(a.Project, b.Project)
	})
	seen := map[string]bool{}
	for _, r := range routes {
		if err := r.validate(); err != nil {
			return nil, "", err
		}
		if seen[r.key()] || (r.Listen == "" && seen[r.Project]) {
			return nil, "", fmt.Errorf("duplicate project or domain for %s", r.Project)
		}
		seen[r.key()] = true
		if r.Listen == "" {
			seen[r.Project] = true
		}
	}
	encoded, err := json.Marshal(routes)
	if err != nil {
		return nil, "", err
	}
	var out strings.Builder
	fmt.Fprintf(&out, "# routes %s\n", encoded)
	return []byte(out.String()), fmt.Sprintf("%x", sha256.Sum256([]byte(out.String()))), nil
}
