package metrics

import (
	"math"
	"testing"
	"time"
)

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
