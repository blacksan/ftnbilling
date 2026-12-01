package metrics

import (
	"math"
	"time"
)

// NetSeries is the light part of a router's report that the Overview sums over routers: WAN
// throughput, ping round trips and minutes houses were online, per bucket of the period. It reads
// the same stored series as BuildReport and skips the per-house tables.
type NetSeries struct {
	T        []time.Time
	Down, Up []float64 // WAN Mbps; NaN = no reading in the bucket
	RTTSum   []float64 // sum of ping round trips (ms) over the replies in the bucket
	RTTN     []int     // replies
	OnMin    []float64 // minutes any house was online, summed over the houses
	OnKnown  []bool    // the router sampled its houses in the bucket
}

// NetSeries builds the series for a period (Window decides the buckets).
func (c *Collector) NetSeries(p Period, now time.Time) NetSeries {
	from, to, tier := Window(p, now)
	c.mu.Lock()
	defer c.mu.Unlock()
	wan := c.tsFromPort(c.cfg.WAN, tier, from, to, false)
	n := len(wan.T)
	out := NetSeries{T: wan.T, Down: wan.Vals["down"], Up: wan.Vals["up"], RTTSum: make([]float64, n), RTTN: make([]int, n), OnMin: make([]float64, n), OnKnown: make([]bool, n)}
	for _, s := range c.D.Ping {
		for i, pt := range fillBuckets(s, tier, from, to) {
			if i < n {
				out.RTTSum[i] += pt.C.RTT
				out.RTTN[i] += pt.C.RTTN
			}
		}
	}
	for _, s := range c.D.Accts {
		for i, pt := range fillBuckets(s, tier, from, to) {
			if i < n && pt.C.N > 0 {
				out.OnMin[i] += pt.C.OnMin
				out.OnKnown[i] = true
			}
		}
	}
	return out
}

// NetTotals is NetSeries summed over routers: throughput added up, the round trip averaged over
// every reply, and the average number of houses online in each bucket.
type NetTotals struct {
	T               []time.Time
	Down, Up        []float64 // Mbps
	LatencyMs       []float64
	Online          []float64 // houses online on average over the bucket
	HasWAN, HasPing bool
	HasOnline       bool
}

// SumNet adds up the series of several routers of the same period. A bucket where no router has a
// reading stays NaN; a router without a reading adds nothing to a bucket another router filled.
func SumNet(parts []NetSeries, tier Tier) NetTotals {
	var t NetTotals
	if len(parts) == 0 {
		return t
	}
	n := len(parts[0].T)
	t.T = parts[0].T
	t.Down, t.Up, t.LatencyMs, t.Online = nanSlice(n), nanSlice(n), nanSlice(n), nanSlice(n)
	mins := float64(tier.Seconds()) / 60
	for i := 0; i < n; i++ {
		var rs float64
		var rn int
		for _, p := range parts {
			if i >= len(p.T) {
				continue
			}
			if d := p.Down[i]; !math.IsNaN(d) {
				t.Down[i] = zeroNaN(t.Down[i]) + d
				t.HasWAN = true
			}
			if u := p.Up[i]; !math.IsNaN(u) {
				t.Up[i] = zeroNaN(t.Up[i]) + u
			}
			rs += p.RTTSum[i]
			rn += p.RTTN[i]
			if p.OnKnown[i] {
				t.Online[i] = zeroNaN(t.Online[i]) + p.OnMin[i]/mins
				t.HasOnline = true
			}
		}
		if rn > 0 {
			t.LatencyMs[i] = rs / float64(rn)
			t.HasPing = true
		}
	}
	return t
}

func nanSlice(n int) []float64 {
	s := make([]float64, n)
	for i := range s {
		s[i] = math.NaN()
	}
	return s
}

func zeroNaN(v float64) float64 {
	if math.IsNaN(v) {
		return 0
	}
	return v
}
