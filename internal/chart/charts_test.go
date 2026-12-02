package chart

import (
	"encoding/xml"
	"io"
	"math"
	"strings"
	"testing"
	"time"
)

var t0 = time.Date(2026, 11, 17, 12, 0, 0, 0, EAT)

// Charts must not panic on empty or all-NaN data (moved from metrics' report test).
func TestChartsNeverPanicOnEmptyData(t *testing.T) {
	LineChart(LineOpts{})
	LineChart(LineOpts{T: []time.Time{t0}, Series: []LineSeries{{Name: "x", Vals: []float64{math.NaN()}}}})
	LineChart(LineOpts{T: []time.Time{t0}, Series: []LineSeries{{Name: "x", Vals: []float64{0}}}, CapLine: 500})
	BarsH(nil, ColDown, "")
	BarsH([]BarRow{{Label: "a", Value: 0}}, ColDown, "")
	var nanHours [24]float64
	for i := range nanHours {
		nanHours[i] = math.NaN()
	}
	if !strings.Contains(string(HourBars(nanHours)), "No hourly data yet") {
		t.Fatal("empty bars")
	}
}

func TestChartsProduceSVGWithPalette(t *testing.T) {
	ts := []time.Time{t0, t0.Add(time.Hour), t0.Add(2 * time.Hour), t0.Add(3 * time.Hour)}
	svg := string(LineChart(LineOpts{T: ts, Unit: "Mbps", CapLine: 500, CapLabel: "capacity 500", Series: []LineSeries{
		{Name: "download", Color: ColDown, Vals: []float64{10, math.NaN(), 30, 40}}, {Name: "upload", Color: ColUp, Vals: []float64{1, 2, 3, 4}}}}))
	for _, want := range []string{"<svg", "</svg>", "Mbps", "capacity 500", ColDown, ColUp, ColCap, "download", "upload", "viewBox"} {
		if !strings.Contains(svg, want) {
			t.Errorf("line chart lacks %q", want)
		}
	}
	if strings.Contains(svg, "NaN") || strings.Contains(svg, "Inf") {
		t.Error("NaN leaked into the SVG")
	}
	bars := string(BarsH([]BarRow{{Label: "Flat 3B <x>", Value: 5, Text: "5 GB"}}, ColDown, ""))
	if !strings.Contains(bars, "&lt;x&gt;") || strings.Contains(bars, "<x>") {
		t.Error("labels must be escaped")
	}
}

func TestHourBars(t *testing.T) {
	check := func(name string, v [24]float64, wantBars int) {
		t.Helper()
		out := string(HourBars(v))
		if strings.Contains(out, "NaN") || strings.Contains(out, "Inf") {
			t.Fatalf("%s: NaN/Inf in output", name)
		}
		if wantBars == 0 {
			if strings.Contains(out, "<svg") {
				t.Fatalf("%s: expected empty state", name)
			}
			return
		}
		if got := strings.Count(out, "<title>"); got != wantBars {
			t.Fatalf("%s: %d bars, want %d", name, got, wantBars)
		}
		i := strings.Index(out, "<svg")
		d := xml.NewDecoder(strings.NewReader(out[i : strings.LastIndex(out, "</svg>")+6]))
		for {
			if _, err := d.Token(); err != nil {
				if err == io.EOF {
					break
				}
				t.Fatalf("%s: not well-formed: %v", name, err)
			}
		}
	}
	var normal, zero, nan [24]float64
	for i := range normal {
		normal[i] = float64(i) * 1.7
		nan[i] = math.NaN()
	}
	check("normal", normal, 24)
	check("zero", zero, 24)
	nan[3], nan[20] = 0.1, 0.05
	check("sparse", nan, 2)
	for i := range nan {
		nan[i] = math.NaN()
	}
	check("empty", nan, 0)
}
