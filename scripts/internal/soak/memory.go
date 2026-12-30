package soak

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/goforj/ingress/scripts/internal/chart"
)

// memorySeries retains proxy ordering in both memory views.
type memorySeries struct {
	name   string
	values []float64
}

// escape preserves the archived HTML entity spellings for accessible chart labels.
func escape(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", "\"", "&quot;", "'", "&#x27;").Replace(s)
}

// memoryTable keeps every proxy readable on narrow screens.
func memoryTable(series []memorySeries, window int) string {
	title := "Anonymous memory (MiB)"
	note := fmt.Sprintf("First and last show %d-minute medians.", window)
	desc := []string{}
	summary := [][3]string{}
	for _, s := range series {
		v := memoryValues(s.values, window)
		summary = append(summary, v)
		desc = append(desc, fmt.Sprintf("%s. First %s, last %s, peak %s.", s.name, v[0], v[1], v[2]))
	}
	height := 117 + 34*len(series)
	lines := chart.Panel(438, height, title, note+" "+strings.Join(desc, " "), "", true)
	lines = append(lines, fmt.Sprintf("  <text class=\"label\" x=\"17\" y=\"32\">%s</text>", title))
	for i := 0; i <= len(series); i++ {
		label := "Proxy"
		values := [3]string{"First", "Last", "Peak"}
		style, kind := "label", "label"
		y := 69 + 34*i
		if i > 0 {
			label = series[i-1].name
			values = summary[i-1]
			style, kind = "value", "key"
			lines = append(lines, fmt.Sprintf("  <path class=\"rule\" d=\"M17 %dH421\"/>", y-23))
		}
		lines = append(lines, fmt.Sprintf("  <text class=\"%s\" x=\"17\" y=\"%d\">%s</text>", kind, y, escape(label)))
		for j, x := range []int{245, 333, 421} {
			lines = append(lines, fmt.Sprintf("  <text class=\"%s\" x=\"%d\" y=\"%d\" text-anchor=\"end\">%s</text>", style, x, y, escape(values[j])))
		}
	}
	lines = append(lines, fmt.Sprintf("  <text class=\"note\" x=\"17\" y=\"%d\">%s</text>", height-19, note), "</svg>", "")
	return strings.Join(lines, "\n")
}

// memoryChart plots one point per minute with one shared linear scale.
func memoryChart(series []memorySeries) string {
	minutes := len(series[0].values)
	maximum := 0.0
	desc := []string{}
	for _, s := range series {
		peak := slices.Max(s.values)
		maximum = max(maximum, peak)
		desc = append(desc, fmt.Sprintf("%s %.2f", s.name, peak))
	}
	scale := max(1, math.Ceil(maximum/20)) * 5
	duration, unit := minutes, "min"
	if minutes%60 == 0 {
		duration, unit = minutes/60, "h"
	}
	title := fmt.Sprintf("Anonymous memory over %d %s", duration, unit)
	svg := chart.Panel(960, 348, title, "Highest minute samples in MiB. "+strings.Join(desc, ", ")+".", `
    .key { font-size: 18px }
    .proxy0 { color: #de431d } .proxy1 { color: #a66506 }
    .proxy2 { color: #7055b9 } .proxy3 { color: #088275 } .proxy4 { color: #426aa0 }
    @media (prefers-color-scheme: dark) {
      .proxy0 { color: #ff714a } .proxy1 { color: #ffca65 }
      .proxy2 { color: #bb9bff } .proxy3 { color: #63d8bd } .proxy4 { color: #91b7e5 }
    }`, true)
	svg = append(
		svg, `  <text class="label" x="26" y="34">Anonymous memory (MiB)</text>`,
		fmt.Sprintf(
			"  <text class=\"note\" text-anchor=\"end\" x=\"934\" y=\"34\">%d %s · One sample per minute</text>",
			duration, unit,
		),
	)
	for i := 0; i < 5; i++ {
		y := 292 - i*49
		svg = append(
			svg, fmt.Sprintf("  <path class=\"rule\" d=\"M58 %dH934\"/>", y),
			fmt.Sprintf("  <text class=\"note\" x=\"43\" y=\"%d\" text-anchor=\"end\">%.0f</text>", y+6, float64(i)*scale),
		)
	}
	step := int(math.Ceil(float64(duration) / 6))
	ticks := []int{}
	for t := 0; t < duration; t += step {
		if float64(duration-t) >= float64(duration)/8 {
			ticks = append(ticks, t)
		}
	}
	ticks = append(ticks, duration)
	for _, at := range ticks {
		x := 58 + 876*float64(at)/float64(duration)
		anchor := "middle"
		if at == duration {
			anchor = "end"
		}
		svg = append(svg, fmt.Sprintf("  <text class=\"note\" x=\"%.1f\" y=\"324\" text-anchor=\"%s\">%d %s</text>", x, anchor, at, unit))
	}
	for i, s := range series {
		x := []int{26, 242, 466, 640, 803}[i]
		points := []string{}
		for t, v := range s.values {
			points = append(points, fmt.Sprintf("%.1f,%.1f", 58+876*float64(t+1)/float64(minutes), 292-49*v/scale))
		}
		svg = append(
			svg, fmt.Sprintf("  <g class=\"proxy%d\">", i),
			fmt.Sprintf("    <circle cx=\"%d\" cy=\"64\" r=\"5\" fill=\"currentColor\"/>", x+6),
			fmt.Sprintf("    <text class=\"key\" x=\"%d\" y=\"70\">%s</text>", x+21, escape(s.name)),
			fmt.Sprintf(
				"    <polyline points=\"%s\" stroke=\"currentColor\" stroke-width=\"2.2\" stroke-linejoin=\"round\" fill=\"none\"/>",
				strings.Join(points, " "),
			),
			fmt.Sprintf(
				"    <circle cx=\"934\" cy=\"%.1f\" r=\"3\" fill=\"currentColor\"/>",
				292-49*s.values[len(s.values)-1]/scale,
			),
			"  </g>",
		)
	}
	return strings.Join(append(svg, "</svg>", ""), "\n")
}
