package chart

import (
	"fmt"
	"html"
	"strings"

	"github.com/goforj/ingress/scripts/internal/lab"
)

// Column pairs rounded text with unrounded fractions so ties in the displayed
// values don't distort the relative lengths of the bars.
type Column struct {
	Label, Unit string
	Values      [4]string
	Fractions   [4]float64
}

// describe includes every number in the accessible description in report order.
func describe(label string, values [4]string) string {
	var parts []string
	for i, key := range lab.Engines("") {
		parts = append(parts, lab.Label(key)+" "+values[i])
	}
	return label + ". " + strings.Join(parts, ", ") + "."
}

// Comparison draws the same three metrics side by side or stacked on phones.
func Comparison(title, heading, direction string, columns [3]Column, compact bool) string {
	var descriptions []string
	for _, col := range columns {
		descriptions = append(descriptions, describe(col.Label+" ("+col.Unit+")", col.Values))
	}
	width, height := 960, 254
	if compact {
		width, height = 400, 508
	}
	lines := Panel(width, height, title, strings.Join(descriptions, " "), `
    .go .key, .go .value { font-weight: 600 }
    .key { letter-spacing: -.15px }`, false)
	var svg strings.Builder
	fmt.Fprintln(&svg, strings.Join(lines, "\n"))
	xs := [3]int{182, 445, 708}
	if compact {
		fmt.Fprintf(&svg, `  <text x="18" y="31" class="label">%s</text>
  <text x="382" y="31" class="note" text-anchor="end">%s</text>
`, html.EscapeString(heading), html.EscapeString(direction))
		for i, col := range columns {
			y := 76 + 151*i
			fmt.Fprintf(&svg, `  <path class="rule" d="M18 %dH382"/>
  <text x="18" y="%d" class="label">%s</text>
  <text x="382" y="%d" class="note" text-anchor="end">%s</text>
`, y-28, y, html.EscapeString(col.Label), y, html.EscapeString(col.Unit))
		}
	} else {
		fmt.Fprintln(&svg, `  <path class="rule" d="M26 70H934M426 16V238M689 16V238"/>`)
		header(&svg, 26, heading, direction)
		for j, col := range columns {
			header(&svg, xs[j], col.Label, col.Unit)
		}
	}
	for i, engine := range lab.Engines("") {
		fmt.Fprintf(&svg, "  <g class=\"%s\">\n", engine)
		y := 105 + 41*i
		if !compact {
			proxy(&svg, 26, y, lab.Label(engine))
		}
		for j, col := range columns {
			x, width, end := xs[j], 132, xs[j]+226
			if compact {
				x, width, end, y = 150, 140, 382, 106+27*i+151*j
				proxy(&svg, 18, y, lab.Label(engine))
			}
			fmt.Fprintf(&svg, `    <rect class="rail" x="%d" y="%d" width="%.3f" height="8" rx="4"/>
    <rect class="bar" x="%d" y="%d" width="%.3f" height="8" rx="4"/>
    <text x="%d" y="%d" class="value" text-anchor="end">%s</text>
`, x, y-10, float64(width), x, y-10, float64(width)*col.Fractions[i], end, y, html.EscapeString(col.Values[i]))
		}
		fmt.Fprintln(&svg, "  </g>")
	}
	fmt.Fprintln(&svg, "</svg>")
	return svg.String()
}

// header aligns both lines of a desktop metric with its shared scale.
func header(svg *strings.Builder, x int, label, unit string) {
	fmt.Fprintf(svg, `  <text x="%d" y="30" class="label">%s</text>
  <text x="%d" y="53" class="note">%s</text>
`, x, html.EscapeString(label), x, html.EscapeString(unit))
}

// proxy repeats the key on each compact row for readers with narrow screens.
func proxy(svg *strings.Builder, x, y int, name string) {
	fmt.Fprintf(svg, "    <text x=\"%d\" y=\"%d\" class=\"key\">%s</text>\n", x, y, html.EscapeString(name))
}
