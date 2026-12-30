package chart

import (
	"fmt"
	"html"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/goforj/ingress/scripts/internal/lab"
)

// RateRow keeps each workload's client count and four displayed rates together.
type RateRow struct {
	Label   string
	Clients int
	Values  [4]string
}

// Rates keeps all four proxy columns visible when the client counts are omitted.
func Rates(title, heading string, rows []RateRow, clients bool) string {
	padding, stride, width := 17, 97, 482
	if clients {
		padding, stride, width = 26, 152, 960
	}
	var descriptions []string
	for _, row := range rows {
		label := row.Label
		if clients {
			label += " (" + lab.Number(float64(row.Clients), 0) + " clients)"
		} else if utf8.RuneCountInString(label) > 7 {
			width = 504
		}
		descriptions = append(descriptions, describe(label, row.Values))
	}
	lines := Panel(width, 49+35*len(rows), title, strings.Join(descriptions, " "), `
    .best { font-weight: 700 }
    .key { font-size: 18px }`, false)
	var svg strings.Builder
	fmt.Fprintln(&svg, strings.Join(lines, "\n"))
	keys := lab.Engines("")
	header := RateRow{Label: heading}
	for i, key := range keys {
		header.Values[i] = lab.Label(key)
	}
	for i, row := range append([]RateRow{header}, rows...) {
		y := 30 + 35*i
		kind, count, best := "label", "Clients", ""
		if i > 0 {
			fmt.Fprintf(&svg, "  <path class=\"rule\" d=\"M%d %dH%d\"/>\n", padding, y-24, width-padding)
			kind, count, best = "key", lab.Number(float64(row.Clients), 0), highest(row.Values)
		}
		fmt.Fprintf(&svg, "  <text x=\"%d\" y=\"%d\" class=\"%s\">%s</text>\n", padding, y, kind, html.EscapeString(row.Label))
		if clients {
			fmt.Fprintf(&svg, "  <text x=\"%d\" y=\"%d\" text-anchor=\"end\" class=\"clients\">%s</text>\n", width-padding-stride*len(keys), y, count)
		}
		for j, key := range keys {
			value := row.Values[j]
			style := "value"
			if i == 0 {
				style = "label"
			} else if best != "" && value == best {
				style = "best"
			}
			x := width - padding - stride*(len(keys)-1-j)
			fmt.Fprintf(&svg, "  <g class=\"%s\"><text x=\"%d\" y=\"%d\" text-anchor=\"end\" class=\"%s\">%s</text></g>\n", key, x, y, style, html.EscapeString(value))
		}
	}
	fmt.Fprintln(&svg, "</svg>")
	return svg.String()
}

// highest highlights ties in rounded counts while leaving FAIL and N/A visible.
func highest(values [4]string) string {
	var best string
	var maximum uint64
	for _, value := range values {
		n, err := strconv.ParseUint(strings.ReplaceAll(value, ",", ""), 10, 64)
		if err == nil && (best == "" || n > maximum) {
			maximum, best = n, value
		}
	}
	return best
}
