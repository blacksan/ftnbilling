package fleet

import (
	"math"
	"time"

	"ispbill/internal/metrics"
)

// Availability over time. Nothing new is stored: every probe round already adds one sample per router
// to its series (N, with Loss += 100 for a probe that failed), at 5-minute, hourly and daily (EAT)
// resolution, kept 48 hours, 14 days and 400 days. A bucket's availability is the share of probes that
// answered, 100 - Loss/N: the same rule as the 30-day figure (Availability), so the chart and the
// number always agree.

// AvailReport is the availability of some routers over a period, bucket by bucket.
type AvailReport struct {
	Period   metrics.Period
	From, To time.Time
	Tier     metrics.Tier
	T        []time.Time          // bucket starts, oldest first, every bucket of the window
	Per      map[string][]float64 // router id -> percent up per bucket; NaN = no probe in it
	Fleet    []float64            // percent of routers up per bucket, over the routers probed in it; NaN = none
	// Overall is each router's figure for the whole window (share of all its probes that answered) and
	// FleetOverall their average over the routers with probes; NaN = no probe.
	Overall      map[string]float64
	FleetOverall float64
}

// AvailabilityReport builds the report of ids for a period (metrics.Window decides the window and the
// resolution: today since midnight EAT in 5-minute buckets, 7 days hourly, 30 days and the month daily).
func (p *Prober) AvailabilityReport(ids []string, period metrics.Period, now time.Time) AvailReport {
	from, to, tier := metrics.Window(period, now)
	cells := p.availCells(ids, tier)
	r := AvailReport{Period: period, From: from, To: to, Tier: tier}
	r.T, r.Per, r.Fleet = buildAvail(cells, ids, tier, from, to)
	r.Overall, r.FleetOverall = overallAvail(cells, ids, r.T)
	return r
}

// availCells copies the probe cells of ids at one resolution (bucket start -> cell).
func (p *Prober) availCells(ids []string, tier metrics.Tier) map[string]map[int64]metrics.Cell {
	p.mu.Lock()
	defer p.mu.Unlock()
	cells := make(map[string]map[int64]metrics.Cell, len(ids))
	for _, id := range ids {
		s := p.d.Series[id]
		if s == nil {
			continue
		}
		m := map[int64]metrics.Cell{}
		for k, c := range tierCells(s, tier) {
			if c != nil {
				m[k] = *c
			}
		}
		cells[id] = m
	}
	return cells
}

func tierCells(s *metrics.Series, t metrics.Tier) map[int64]*metrics.Cell {
	switch t {
	case metrics.T5:
		return s.M5
	case metrics.TH:
		return s.H1
	}
	return s.D1
}

// buildAvail lays the cells of each router on the bucket grid of [from, to] and averages the routers that
// were probed in each bucket. A router that did not exist yet (or was paused) has no probes in a bucket
// and is left out of that bucket's fleet figure rather than counted as down.
func buildAvail(cells map[string]map[int64]metrics.Cell, ids []string, tier metrics.Tier, from, to time.Time) ([]time.Time, map[string][]float64, []float64) {
	step := tier.Seconds()
	first, last := metrics.BucketStart(tier, from), metrics.BucketStart(tier, to)
	var ts []time.Time
	for k := first; k <= last; k += step {
		ts = append(ts, time.Unix(k, 0))
	}
	per := make(map[string][]float64, len(ids))
	sum := make([]float64, len(ts))
	n := make([]int, len(ts))
	for _, id := range ids {
		vals := make([]float64, len(ts))
		for i, t := range ts {
			c, ok := cells[id][t.Unix()]
			if !ok || c.N <= 0 {
				vals[i] = math.NaN()
				continue
			}
			v := math.Max(0, math.Min(100, 100-c.Loss/float64(c.N)))
			vals[i] = v
			sum[i] += v
			n[i]++
		}
		per[id] = vals
	}
	fleet := make([]float64, len(ts))
	for i := range ts {
		if n[i] == 0 {
			fleet[i] = math.NaN()
			continue
		}
		fleet[i] = sum[i] / float64(n[i])
	}
	return ts, per, fleet
}

// overallAvail sums each router's probes over the buckets of ts.
func overallAvail(cells map[string]map[int64]metrics.Cell, ids []string, ts []time.Time) (map[string]float64, float64) {
	out := make(map[string]float64, len(ids))
	var sum float64
	var n int
	for _, id := range ids {
		var probes int
		var loss float64
		for _, t := range ts {
			if c, ok := cells[id][t.Unix()]; ok && c.N > 0 {
				probes += c.N
				loss += c.Loss
			}
		}
		if probes == 0 {
			out[id] = math.NaN()
			continue
		}
		v := math.Max(0, math.Min(100, 100-loss/float64(probes)))
		out[id] = v
		sum += v
		n++
	}
	if n == 0 {
		return out, math.NaN()
	}
	return out, sum / float64(n)
}
