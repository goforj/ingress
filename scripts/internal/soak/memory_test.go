package soak

import (
	"encoding/xml"
	"fmt"
	"strings"
	"testing"
)

// TestMemoryWindows covers single samples, short runs and the one-hour limit.
func TestMemoryWindows(t *testing.T) {
	for minutes, w := range map[int]int{1: 1, 5: 2, 120: 60, 1320: 60} {
		values := make([]float64, minutes)
		for i := range values {
			values[i] = float64(i + 1)
		}
		if memoryWindow(minutes) != w {
			t.Fatal(minutes, w)
		}
		got := memoryValues(values, w)
		want := [3]string{fmt.Sprintf("%.2f", float64(1+w)/2), fmt.Sprintf("%.2f", float64(minutes)-float64(w-1)/2), fmt.Sprintf("%.2f", float64(minutes))}
		if got != want {
			t.Fatal(got, want)
		}
	}
}

// TestMemoryChart uses all minutes, accurate hour ticks and one shared scale.
func TestMemoryChart(t *testing.T) {
	series := []memorySeries{{"Native", make([]float64, 1380)}, {"Pooled", make([]float64, 1380)}, {"Control", make([]float64, 1380)}}
	for i := range 1380 {
		series[1].values[i] = 40
		series[2].values[i] = 10
	}
	var svg struct {
		Title  string   `xml:"title"`
		Texts  []string `xml:"text"`
		Groups []struct {
			Line struct {
				Points string `xml:"points,attr"`
			} `xml:"polyline"`
		} `xml:"g"`
	}
	if e := xml.Unmarshal([]byte(memoryChart(series)), &svg); e != nil {
		t.Fatal(e)
	}
	if !strings.Contains(svg.Title, "23 h") {
		t.Fatal(svg.Title)
	}
	ticks := []string{}
	for _, text := range svg.Texts {
		if strings.HasSuffix(text, " h") {
			ticks = append(ticks, text)
		}
	}
	if strings.Join(ticks, ",") != "0 h,4 h,8 h,12 h,16 h,20 h,23 h" {
		t.Fatal(ticks)
	}
	for i, g := range svg.Groups {
		points := strings.Fields(g.Line.Points)
		if len(points) != 1380 {
			t.Fatal(len(points))
		}
		want := []string{"292.0", "96.0", "243.0"}[i]
		for _, point := range points {
			if strings.Split(point, ",")[1] != want {
				t.Fatal(point, want)
			}
		}
	}
}
