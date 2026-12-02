package chart

import (
	"flag"
	"html/template"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"
)

var update = flag.Bool("update", false, "rewrite the golden SVG files in testdata")

// goldenCases draws every chart kind from fixed data. The files in testdata are the exact output: a change
// to any of them is a visible change to a chart, to be made on purpose (go test -update).
func goldenCases() map[string]template.HTML {
	from := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC) // 13:00 EAT
	var ts []time.Time
	for i := 0; i < 13; i++ {
		ts = append(ts, from.Add(time.Duration(i)*time.Hour))
	}
	n := math.NaN()
	dn := []float64{12.5, 40, 87.25, n, 150, 230, 199.9, 15, 0, 3, 64, 64, 120}
	up := []float64{1.5, 4, 9, n, 15, 23, 20, 1, 0, 0.5, 6, 6, 12}
	pct := []float64{100, 100, 99.17, n, 50, 0, 100, 100, 87.5, 100, n, 100, 100}
	rtt := []float64{12.3, 15, n, 18.25, 40, 9, 9.5, 10, 11, 12, 13, 14, 80}
	dbm := []float64{-21.5, -21.7, -22, n, -23.4, -27.9, -21, -21.1, -21.2, -21.3, -21.4, -21.5, -21.6}
	return map[string]template.HTML{
		"line": LineChart(LineOpts{T: ts, XLayout: "15:04", Unit: "ms", Height: 210, CapLine: 60, CapLabel: "limit 60",
			Series: []LineSeries{{Name: "latency", Color: ColViol, Vals: rtt}, {Name: "other", Color: ColMag, Vals: up, Dotted: true}}}),
		"line_empty": LineChart(LineOpts{T: ts, Unit: "ms", Empty: "Nothing yet"}),
		"speed_line": LineChart(LineOpts{T: ts, XLayout: "Mon 15:04", Unit: "Mbps", Series: SpeedSeries(dn, up), Ticks: SpeedTicks, CapLine: 500, CapLabel: "WAN 500 Mbps"}),
		"speed_time": TimeChart(TimeChartOpts{From: from, To: from.Add(12 * time.Hour), T: ts, Unit: "Mbps", ZeroBase: true, XLayout: "15:04", Ticks: SpeedTicks,
			Series: SpeedLines(dn, up), Label: "throughput", GapSecs: 2 * 3600}),
		"time": TimeChart(TimeChartOpts{From: from, To: from.Add(12 * time.Hour), T: ts, Unit: "dBm", XLayout: "15:04", Band: &Band{Lo: -27, Hi: -8, Label: "normal"},
			Series: []TimeLine{{Name: "rx", Color: ColDown, Vals: dbm}}, Label: "optical power", GapSecs: 2 * 3600}),
		"time_empty": TimeChart(TimeChartOpts{From: from, To: from.Add(time.Hour), Label: "x", Empty: "No readings"}),
		"uptime":     UptimeChart(ts, pct, "15:04", "router up", "No probe data"),
		"bars_h": BarsH([]BarRow{{Label: "Flat 3B <x>", Value: 5.25, Text: "5.25 GB"}, {Label: "Flat 10A", Value: 12, Text: "12 GB", Href: "/admin/x?a=1&b=2"},
			{Label: "Flat 1", Value: 0, Text: "0 GB"}}, ColTeal, ""),
		"bars_h_empty": BarsH(nil, ColDown, "Nothing to rank"),
		"bars_v": BarsV([]VBar{{Label: "Mon", Hint: "Mon: 4", Value: 4}, {Label: "Tue", Hint: "Tue: 0", Value: 0}, {Label: "Wed", Hint: "Wed: 11", Value: 11, Soon: true}},
			300, 120, "renewals per day"),
		"bars_v_unit": BarsVUnit([]VBar{{Label: "1", Hint: "1 Dec: KES 12,500", Value: 12500}, {Label: "2", Hint: "2 Dec", Value: 61500.5}, {Label: "3", Value: 0, Soon: true}},
			560, 190, "Revenue per day, KES", "KES"),
		"hour_bars":       HourBars([24]float64{n, 0, 0.2, 0.9, 3, 7.5, 12, 18, 25, 30, 33, 35, 36, 34, 30, 28, 27, 29, 35, 41, 44, 39, 22, 9}),
		"hour_bars_small": HourBars([24]float64{0.05, 0.1, 0.25, 0.3, n, n, n, n, n, n, n, n, n, n, n, n, n, n, n, n, n, n, n, 0}),
		"speed_tiny":      LineChart(LineOpts{T: ts, XLayout: "15:04", Unit: "Mbps", Series: SpeedSeries([]float64{0.02, 0.05, 0.11, 0.3, 0.25, 0.2, 0.1, 0.05, 0, 0, 0.01, 0.4, 0.33}, nil), Ticks: SpeedTicks}),
		"time_tiny": TimeChart(TimeChartOpts{From: from, To: from.Add(12 * time.Hour), T: ts, Unit: "Mbps", ZeroBase: true, XLayout: "15:04", Ticks: SpeedTicks,
			Series: SpeedLines([]float64{0.02, 0.05, 0.11, 0.3, 0.25, 0.2, 0.1, 0.05, 0, 0, 0.01, 0.4, 0.33}, nil), Label: "tiny"}),
		"time_negative_wide": TimeChart(TimeChartOpts{From: from, To: from.Add(12 * time.Hour), T: ts, Unit: "°C", XLayout: "15:04",
			Series: []TimeLine{{Name: "temp", Color: ColCap, Vals: []float64{-12.5, 3, 7.75, 44, 61, n, 58, 30, 12, 1, -3, -8, -20}, Area: true}}, Label: "temperature"}),
		"bars_v_small": BarsVUnit([]VBar{{Label: "a", Value: 0.2}, {Label: "b", Value: 0.75}, {Label: "c", Value: 1.5}}, 300, 120, "small", "GB"),
		"spark":        Spark([]float64{3, 5, n, 2, 8, 13, 7}, 120, 32, "money in, last 7 days"),
		"spark_flat":   Spark([]float64{4}, 0, 0, "one value"),
	}
}

func TestGoldenSVG(t *testing.T) {
	for name, got := range goldenCases() {
		path := filepath.Join("testdata", name+".svg")
		if *update {
			if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
				t.Fatal(err)
			}
			continue
		}
		want, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("%s: %v (run go test -update to create it)", name, err)
		}
		if string(want) != string(got) {
			t.Errorf("%s: the chart output changed; run go test ./internal/chart -update if that is intended", name)
		}
	}
}
