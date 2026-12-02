package metrics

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

// Summing routers: throughput adds up where any router read, the round trip is averaged over all
// replies, houses online are averaged over the bucket, and a bucket nobody read stays empty.
func TestSumNet(t *testing.T) {
	ts := []time.Time{time.Unix(0, 0), time.Unix(3600, 0), time.Unix(7200, 0)}
	n := math.NaN()
	a := NetSeries{T: ts, Down: []float64{10, n, n}, Up: []float64{1, n, n}, RTTSum: []float64{100, 0, 0}, RTTN: []int{10, 0, 0}, OnMin: []float64{120, 0, 0}, OnKnown: []bool{true, false, false}}
	b := NetSeries{T: ts, Down: []float64{5, 7, n}, Up: []float64{2, 3, n}, RTTSum: []float64{300, 50, 0}, RTTN: []int{10, 5, 0}, OnMin: []float64{60, 30, 0}, OnKnown: []bool{true, true, false}}
	s := SumNet([]NetSeries{a, b}, TH)
	if !s.HasWAN || !s.HasPing || !s.HasOnline {
		t.Fatalf("flags: %+v", s)
	}
	check := func(name string, got []float64, want []float64) {
		for i := range want {
			if (math.IsNaN(want[i]) != math.IsNaN(got[i])) || (!math.IsNaN(want[i]) && math.Abs(got[i]-want[i]) > 1e-9) {
				t.Errorf("%s[%d] = %v, want %v", name, i, got[i], want[i])
			}
		}
	}
	check("down", s.Down, []float64{15, 7, n})
	check("up", s.Up, []float64{3, 3, n})
	check("latency", s.LatencyMs, []float64{20, 10, n})
	check("online", s.Online, []float64{3, 0.5, n})
	if e := SumNet(nil, TH); e.HasWAN || e.T != nil {
		t.Error("no routers, no series")
	}
}
