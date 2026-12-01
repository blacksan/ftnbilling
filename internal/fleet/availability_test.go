package fleet

import (
	"math"
	"testing"
	"time"

	"ispbill/internal/metrics"
)

func cell(n int, failed int) metrics.Cell { return metrics.Cell{N: n, Loss: float64(failed) * 100} }

// Bucketing: gaps stay unknown, a router added mid-period is left out before it existed, an all-down
// bucket is 0, and the fleet figure averages only the routers probed in the bucket.
func TestBuildAvailBucketsAndFleet(t *testing.T) {
	from := time.Date(2026, 12, 2, 0, 0, 0, 0, metrics.EAT)
	to := from.Add(5 * time.Hour).Add(20 * time.Minute)
	k := func(h int) int64 { return from.Add(time.Duration(h) * time.Hour).Unix() }
	cells := map[string]map[int64]metrics.Cell{
		"a": {k(0): cell(120, 0), k(1): cell(120, 30), k(3): cell(120, 120), k(4): cell(120, 0), k(5): cell(40, 0)},
		"b": {k(3): cell(120, 120), k(4): cell(120, 60), k(5): cell(40, 0)}, // added at 03:00
	}
	ts, per, fl := buildAvail(cells, []string{"a", "b", "c"}, metrics.TH, from, to)
	if len(ts) != 6 || !ts[0].Equal(from) || !ts[5].Equal(from.Add(5*time.Hour)) {
		t.Fatalf("grid: %v", ts)
	}
	want := map[string][]float64{
		"a": {100, 75, math.NaN(), 0, 100, 100},
		"b": {math.NaN(), math.NaN(), math.NaN(), 0, 50, 100},
		"c": {math.NaN(), math.NaN(), math.NaN(), math.NaN(), math.NaN(), math.NaN()},
	}
	for id, w := range want {
		for i := range w {
			if !same(per[id][i], w[i]) {
				t.Errorf("%s[%d] = %v, want %v", id, i, per[id][i], w[i])
			}
		}
	}
	ov, fo := overallAvail(cells, []string{"a", "b", "c"}, ts)
	if !same(ov["a"], 100-150.0/520*100) || !same(ov["b"], 100-180.0/280*100) || !math.IsNaN(ov["c"]) || !same(fo, (ov["a"]+ov["b"])/2) {
		t.Errorf("overall: %v fleet %v", ov, fo)
	}
	wf := []float64{100, 75, math.NaN(), 0, 75, 100}
	for i := range wf {
		if !same(fl[i], wf[i]) {
			t.Errorf("fleet[%d] = %v, want %v", i, fl[i], wf[i])
		}
	}
}

// Daily buckets start at EAT midnight every day (EAT has no daylight saving), whatever the server zone.
func TestBuildAvailDailyEAT(t *testing.T) {
	now := time.Date(2026, 12, 2, 1, 30, 0, 0, time.UTC) // 04:30 EAT
	from, to, tier := metrics.Window(metrics.Period30d, now)
	ts, _, fl := buildAvail(nil, nil, tier, from, to)
	if len(ts) != 30 || len(fl) != 30 {
		t.Fatalf("want 30 days, got %d", len(ts))
	}
	for i, d := range ts {
		e := d.In(metrics.EAT)
		if e.Hour() != 0 || e.Minute() != 0 {
			t.Fatalf("bucket %d starts at %v", i, e)
		}
		if i > 0 && d.Sub(ts[i-1]) != 24*time.Hour {
			t.Fatalf("bucket %d is %v after the one before", i, d.Sub(ts[i-1]))
		}
	}
	if !ts[29].Equal(time.Date(2026, 12, 2, 0, 0, 0, 0, metrics.EAT)) {
		t.Errorf("last day %v", ts[29])
	}
}

// End to end on the prober: today's 5-minute buckets carry the probes, one router down for a while.
func TestAvailabilityReportFromProbes(t *testing.T) {
	r := newRig(t)
	for i := 0; i < 20; i++ { // 10 minutes, both up
		r.tick()
	}
	r.up["10.99.0.3:8081"] = false
	for i := 0; i < 20; i++ { // 10 minutes, Beta down
		r.tick()
	}
	rep := r.p.AvailabilityReport([]string{"sa", "sb"}, metrics.PeriodToday, r.clk.Now())
	if rep.Tier != metrics.T5 || len(rep.T) == 0 || len(rep.Fleet) != len(rep.T) {
		t.Fatalf("report: tier %v, %d buckets", rep.Tier, len(rep.T))
	}
	var aMin, bMin, fMin = 101.0, 101.0, 101.0
	seen := 0
	for i := range rep.T {
		if math.IsNaN(rep.Per["sa"][i]) {
			continue
		}
		seen++
		aMin, bMin, fMin = math.Min(aMin, rep.Per["sa"][i]), math.Min(bMin, rep.Per["sb"][i]), math.Min(fMin, rep.Fleet[i])
	}
	if seen < 4 || aMin != 100 || bMin != 0 || fMin != 50 {
		t.Errorf("seen %d buckets; min alpha %v beta %v fleet %v", seen, aMin, bMin, fMin)
	}
	if !math.IsNaN(rep.Per["sa"][0]) {
		t.Error("the buckets before the first probe of the day must be unknown")
	}
}

func same(a, b float64) bool {
	if math.IsNaN(a) || math.IsNaN(b) {
		return math.IsNaN(a) && math.IsNaN(b)
	}
	return math.Abs(a-b) < 1e-9
}
