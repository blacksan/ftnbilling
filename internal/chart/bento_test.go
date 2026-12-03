package chart

import (
	"math"
	"strings"
	"testing"
)

func TestRollingAvg(t *testing.T) {
	got := RollingAvg([]float64{2, 4, 6, 8}, 3)
	want := []float64{2, 3, 4, 6}
	for i := range want {
		if math.Abs(got[i]-want[i]) > 1e-9 {
			t.Fatalf("RollingAvg = %v, want %v", got, want)
		}
	}
}

func TestRevenueBars(t *testing.T) {
	if RevenueBars(nil, 7, "x") != "" {
		t.Error("no bars should draw nothing")
	}
	bars := []VBar{{Value: 100, Hint: "Mon 1 Dec: KES 100"}, {Value: 0, Hint: "a"}, {Value: 300, Hint: "<b>"}}
	s := string(RevenueBars(bars, 7, `Revenue "30 days"`))
	if strings.Count(s, "<rect ") != 3 || strings.Count(s, `class="b now"`) != 1 {
		t.Errorf("want 3 bars with the last one marked: %s", s)
	}
	if !strings.Contains(s, `class="avg"`) || !strings.Contains(s, "&lt;b&gt;") || !strings.Contains(s, "&#34;30 days&#34;") {
		t.Errorf("average line or escaping missing: %s", s)
	}
	if strings.Contains(string(RevenueBars(bars, 0, "x")), "avg") {
		t.Error("avg 0 should draw no line")
	}
	if strings.Contains(s, "style=") {
		t.Error("charts carry no inline style")
	}
}

func TestDayChart(t *testing.T) {
	var a, b [24]float64
	for i := range a {
		a[i], b[i] = math.NaN(), math.NaN()
	}
	if s := string(DayChart(DayOpts{A: a, B: b, Empty: "Nothing <yet>"})); !strings.Contains(s, "Nothing &lt;yet&gt;") || strings.Contains(s, "<svg") {
		t.Errorf("empty chart: %s", s)
	}
	a[0], a[1], a[2], a[5] = 10, 40, 138, 20 // two runs: 0..2 and 5
	b[0], b[1] = 2, 3
	s := string(DayChart(DayOpts{A: a, B: b, Unit: "Mbps", Label: "throughput"}))
	for _, want := range []string{`class="dchart"`, ">Mbps<", ">150<", ">0<", ">00:00<", ">24:00<", `class="la fill"`, `class="lb"`, `aria-label="throughput"`} {
		if !strings.Contains(s, want) {
			t.Errorf("day chart lacks %q: %s", want, s)
		}
	}
	if strings.Count(s, `class="la"`) != 2 {
		t.Errorf("want two runs of the main line: %s", s)
	}
	if strings.Contains(s, "NaN") || strings.Contains(s, "style=") {
		t.Errorf("bad output: %s", s)
	}
}

func TestHourStrip(t *testing.T) {
	var v [24]float64
	for i := range v {
		v[i] = math.NaN()
	}
	v[0], v[1], v[2] = 100, 98.25, 10
	s := string(HourStrip(v, "Routers up today"))
	if strings.Count(s, "<i ") != 24 || strings.Count(s, `class="none"`) != 21 {
		t.Errorf("strip cells: %s", s)
	}
	for _, want := range []string{`class="up" title="00:00: 100% up"`, `class="part" title="01:00: 98.2% up"`, `class="down" title="02:00: 10% up"`} {
		if !strings.Contains(s, want) {
			t.Errorf("strip lacks %q: %s", want, s)
		}
	}
}

func TestRingAndSplit(t *testing.T) {
	if s := string(Ring(0, 96, "x")); strings.Contains(s, `class="v"`) {
		t.Error("an empty ring has no arc")
	}
	if s := string(Ring(150, 96, "x")); !strings.Contains(s, `stroke-dasharray="251.3 251.3"`) {
		t.Errorf("ring is clamped to a full circle: %s", s)
	}
	if SplitBar([]float64{0, math.NaN()}, "x") != "" {
		t.Error("nothing to split draws nothing")
	}
	s := string(SplitBar([]float64{50, 0, 30, 20}, "plans"))
	if strings.Count(s, "<rect") != 3 || !strings.Contains(s, `class="s3"`) || strings.Contains(s, `class="s2"`) {
		t.Errorf("split bar: %s", s)
	}
}

func TestHourMeans(t *testing.T) {
	m := HourMeans([]int{0, 0, 1, 25, 3}, []float64{1, 3, math.NaN(), 9, 4})
	if m[0] != 2 || !math.IsNaN(m[1]) || m[3] != 4 || !math.IsNaN(m[2]) {
		t.Errorf("HourMeans = %v", m)
	}
}
