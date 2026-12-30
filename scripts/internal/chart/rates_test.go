package chart

import (
	"encoding/xml"
	"slices"
	"strings"
	"testing"
)

// TestRates checks rounded ties, missing controls and escaping in accessible labels.
func TestRates(t *testing.T) {
	rows := []RateRow{
		{Label: "A & B", Values: [4]string{"999", "1,000", "1,000", "FAIL"}},
		{Label: "TCP", Values: [4]string{"FAIL", "N/A", "0", "1"}},
		{Label: "UDP", Values: [4]string{"N/A", "FAIL", "N/A", "FAIL"}},
	}
	svg := Rates("A < B", "Ops/s", rows, false)
	var doc struct {
		Title       string `xml:"title"`
		Description string `xml:"desc"`
		Cells       []struct {
			Class string `xml:"class,attr"`
			Value string `xml:",chardata"`
		} `xml:"g>text"`
	}
	if err := xml.Unmarshal([]byte(svg), &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Title != "A < B" || !strings.Contains(doc.Description, "A & B. GoForj 999") || !strings.Contains(doc.Description, "NGINX FAIL") {
		t.Errorf("bad accessible data %+v", doc)
	}
	var best []string
	for _, cell := range doc.Cells {
		if cell.Class == "best" {
			best = append(best, cell.Value)
		}
	}
	if !slices.Equal(best, []string{"1,000", "1,000", "1"}) {
		t.Errorf("highlighted %v", best)
	}
}

// TestComparisonEscaping keeps dynamic chart labels inside text nodes.
func TestComparisonEscaping(t *testing.T) {
	cols := [3]Column{{Label: "<api>", Unit: "A & B", Values: [4]string{"<1", "2", "3", "4"}}}
	for _, compact := range []bool{true, false} {
		svg := Comparison("<Title>", "A & B", "<less>", cols, compact)
		var doc struct {
			Title string `xml:"title"`
		}
		if err := xml.Unmarshal([]byte(svg), &doc); err != nil || doc.Title != "<Title>" {
			t.Fatalf("invalid chart %q, %v", doc.Title, err)
		}
		if strings.Contains(svg, "<api>") || strings.Contains(svg, "<less>") || strings.Contains(svg, "<1") {
			t.Fatal("unescaped label")
		}
	}
}
