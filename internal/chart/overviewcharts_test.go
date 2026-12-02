package chart

import (
	"math"
	"strings"
	"testing"
	"time"
)

func TestGrouped(t *testing.T) {
	for v, want := range map[float64]string{0: "0", 999: "999", 1000: "1,000", 61500: "61,500", 1234567: "1,234,567", 2.5: "2.5", -4500: "-4,500"} {
		if got := Grouped(v); got != want {
			t.Errorf("Grouped(%v) = %q, want %q", v, got, want)
		}
	}
}

// Money bars carry the unit and thousands separators on the axis and in the tooltips.
func TestBarsVUnitGroupsThousands(t *testing.T) {
	h := string(BarsVUnit([]VBar{{Label: "1", Value: 4500}, {Label: "2", Value: 61500}}, 560, 190, "Revenue", "KES"))
	for _, want := range []string{`class="unit"`, ">KES<", "100,000", "50,000", "1: 4,500", "2: 61,500"} {
		if !strings.Contains(h, want) {
			t.Errorf("money bars lack %q", want)
		}
	}
	if plain := string(BarsV([]VBar{{Label: "1", Value: 4500}}, 560, 190, "x")); strings.Contains(plain, `class="unit"`) || strings.Contains(plain, "5,000") {
		t.Error("plain bars changed")
	}
}

// Availability: a fixed 0-100 % axis in quarters, a stepped line in the success colour, gaps kept.
func TestUptimeChartFixedAxisSteppedLine(t *testing.T) {
	from := time.Date(2026, 12, 2, 0, 0, 0, 0, EAT)
	ts := []time.Time{from, from.Add(time.Hour), from.Add(2 * time.Hour), from.Add(3 * time.Hour), from.Add(4 * time.Hour)}
	h := string(UptimeChart(ts, []float64{100, 100, 40, math.NaN(), 100}, "15:04", "router up", "none"))
	for _, want := range []string{">% up<", ">0<", ">25<", ">50<", ">75<", ">100<", `class="sso"`, `class="fso"`, "H", ">00:00<", ">04:00<", ">router up</li>"} {
		if !strings.Contains(h, want) {
			t.Errorf("uptime chart lacks %q", want)
		}
	}
	if strings.Contains(h, ">125<") || strings.Contains(h, ">150<") {
		t.Error("the axis must stop at 100")
	}
	if !strings.Contains(h, "<circle") {
		t.Error("the bucket after the gap is a lone value and shows as a dot")
	}
	if e := string(UptimeChart(ts, []float64{math.NaN(), math.NaN(), math.NaN(), math.NaN(), math.NaN()}, "15:04", "x", "no probes")); !strings.Contains(e, "no probes") {
		t.Errorf("empty uptime chart: %s", e)
	}
}
