package metrics

import (
	"math"
	"testing"
	"time"

	"ispbill/internal/routeros"
)

// NetNow takes the live WAN rate and the pings that answered, when fresh; SumNetNow adds rates and
// averages latency over every reply.
func TestNetNowFreshnessAndSum(t *testing.T) {
	c := newCol(t)
	now := time.Date(2026, 12, 2, 10, 0, 0, 0, EAT)
	wan := c.cfg.WAN
	c.SamplePorts(now.Add(-time.Minute), []routeros.Iface{{Name: wan}})
	c.SamplePorts(now, []routeros.Iface{{Name: wan, RxBytes: 750_000, TxBytes: 75_000}}) // 100,000 / 10,000 bit/s
	c.SamplePing(now, routeros.PingResult{Target: "a", Sent: 1, Received: 1, AvgRTT: 10 * time.Millisecond})
	c.SamplePing(now, routeros.PingResult{Target: "b", Sent: 1, Received: 0, LossPct: 100}) // no reply
	c.SamplePing(now.Add(-LiveFresh), routeros.PingResult{Target: "c", Sent: 1, Received: 1, AvgRTT: 900 * time.Millisecond})
	n := c.NetNow(now)
	if !n.HasWAN || n.DownBps != 100_000 || n.UpBps != 10_000 || n.RTTN != 1 || n.RTTSum != 10 {
		t.Fatalf("now: %+v", n)
	}
	if late := c.NetNow(now.Add(LiveFresh)); late.HasWAN || late.RTTN != 0 {
		t.Errorf("stale readings count: %+v", late)
	}
	dn, up, lat := SumNetNow([]NetNow{n, {RTTSum: 50, RTTN: 2}, {}})
	if dn != 100_000 || up != 10_000 || lat != 20 {
		t.Errorf("sum: %v %v %v", dn, up, lat)
	}
	if dn, up, lat := SumNetNow([]NetNow{{}, {}}); !math.IsNaN(dn) || !math.IsNaN(up) || !math.IsNaN(lat) {
		t.Errorf("nothing fresh: %v %v %v", dn, up, lat)
	}
	ns := c.NetSeries(Period7d, now)
	if !ns.HasData() || (NetSeries{T: ns.T, Down: nanSlice(len(ns.T)), Up: nanSlice(len(ns.T)), RTTN: make([]int, len(ns.T))}).HasData() {
		t.Error("HasData")
	}
	if b := PeriodBuckets(Period7d, now); len(b) != len(ns.T) || !b[0].Equal(ns.T[0]) || !b[len(b)-1].Equal(ns.T[len(ns.T)-1]) {
		t.Errorf("buckets %d vs series %d", len(b), len(ns.T))
	}
}

// NetSeriesWANPing is NetSeries without the houses: the same throughput and pings, no houses online.
func TestNetSeriesWANPingSkipsTheHouses(t *testing.T) {
	c := newCol(t)
	now := time.Date(2026, 12, 2, 10, 30, 0, 0, EAT)
	c.SamplePorts(now.Add(-time.Minute), []routeros.Iface{{Name: c.cfg.WAN}})
	c.SamplePorts(now, []routeros.Iface{{Name: c.cfg.WAN, RxBytes: 750_000, TxBytes: 75_000}})
	c.SamplePing(now, routeros.PingResult{Target: "a", Sent: 1, Received: 1, AvgRTT: 10 * time.Millisecond})
	getSeries(c.D.Accts, "K7Q2MX").Add(now, func(cell *Cell) { cell.N++; cell.OnMin += 5 }) // a house online
	full, lite := c.NetSeries(Period7d, now), c.NetSeriesWANPing(Period7d, now)
	known := false
	for i := range full.T {
		known = known || full.OnKnown[i]
		if !lite.T[i].Equal(full.T[i]) || !same(lite.Down[i], full.Down[i]) || !same(lite.Up[i], full.Up[i]) ||
			lite.RTTSum[i] != full.RTTSum[i] || lite.RTTN[i] != full.RTTN[i] || lite.OnKnown[i] || lite.OnMin[i] != 0 {
			t.Fatalf("bucket %d differs: %+v", i, lite)
		}
	}
	if !known {
		t.Fatal("the full series should know the houses (test data)")
	}
}

func same(a, b float64) bool { return a == b || (math.IsNaN(a) && math.IsNaN(b)) }

// A house's queue is found by its Odin name; a queue of before the rename (a router not set up again yet) is not
// half-matched to the house.
func TestQueueCodeUsesOdinNamesOnly(t *testing.T) {
	for name, want := range map[string]string{"odin-K7Q2MX": "K7Q2MX", "ftn-K7Q2MX": "", "guests": "", "odin-": ""} {
		if got := queueCode(routeros.SimpleQueue{Name: name}); got != want {
			t.Errorf("%s: %q, want %q", name, got, want)
		}
	}
}
