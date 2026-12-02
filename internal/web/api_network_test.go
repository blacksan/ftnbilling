package web_test

import (
	"errors"
	"math"
	"testing"
	"time"

	"ispbill/internal/metrics"
	"ispbill/internal/routeros"
	"ispbill/internal/store"
)

// feedNet gives a router's collector one minute of WAN traffic ending now (rx, tx bytes) and one ping
// reply per round trip, so it has a live reading and one filled bucket.
func (r *apiRig) feedNet(t *testing.T, id string, rx, tx uint64, rtts ...time.Duration) {
	t.Helper()
	col := r.mgr.Collector(id)
	if col == nil {
		t.Fatalf("router %s has no collector", id)
	}
	now := r.svc.Now()
	wan := col.Config().WAN
	col.SamplePorts(now.Add(-time.Minute), []routeros.Iface{{Name: wan, Running: true}})
	col.SamplePorts(now, []routeros.Iface{{Name: wan, Running: true, RxBytes: rx, TxBytes: tx}})
	for i, d := range rtts {
		col.SamplePing(now, routeros.PingResult{Target: "10.0.0." + string(rune('1'+i)), Sent: 1, Received: 1, AvgRTT: d})
	}
}

// netWant is what the routers' collectors hold, added up independently of the handler: the live
// rates and every fresh ping reply, and bucket i's throughput and replies.
func (r *apiRig) netWant(t *testing.T, ids []string, period metrics.Period, i int) (nowDown, nowLat, down, lat float64) {
	t.Helper()
	now := r.svc.Now()
	var rs, brs float64
	var rn, brn int
	for _, id := range ids {
		col := r.mgr.Collector(id)
		snap := col.Snapshot()
		nowDown += snap.Ports[col.Config().WAN].RxBps
		for _, p := range snap.Ping {
			if now.Sub(p.At) < metrics.LiveFresh && p.LossPct < 100 {
				rs += p.RTTms
				rn++
			}
		}
		if i >= 0 {
			ns := col.NetSeries(period, now)
			if !math.IsNaN(ns.Down[i]) {
				down += ns.Down[i] * 1e6
			}
			brs += ns.RTTSum[i]
			brn += ns.RTTN[i]
		}
	}
	return nowDown, math.Round(rs/float64(rn)*100) / 100, down, math.Round(brs/float64(brn)*100) / 100
}

func near(v any, want float64) bool {
	f, ok := v.(float64)
	return ok && math.Abs(f-want) <= 1
}

// GET /api/v1/network/series: any signed-in role, the availability call's periods and errors, one
// bucket grid with null where nothing was measured, throughput added up and latency averaged over
// every ping reply (metrics.SumNet), removed routers left out.
func TestAPINetworkSeries(t *testing.T) {
	r := newAPIRig(t)
	c := r.addSite(t, "Gamma")
	d := r.addSite(t, "Delta")                       // no readings: counted, not included
	for _, s := range []store.Site{r.A, r.B, c, d} { // the collectors' own polls add nothing while the test runs
		r.mock(s.ID).SetFail(errors.New("test: router not polled"))
	}
	r.feedNet(t, r.A.ID, 7_500_000, 1_500_000, 10*time.Millisecond)                       // 1 Mbps down live
	r.feedNet(t, r.B.ID, 15_000_000, 3_000_000, 20*time.Millisecond, 30*time.Millisecond) // 2 Mbps down live
	r.feedNet(t, c.ID, 90_000_000, 90_000_000, 500*time.Millisecond)
	if err := r.st.Update(func(dd *store.Data) error {
		x := dd.Sites[c.ID]
		x.Removed = true
		dd.Sites[c.ID] = x
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	if got := r.call("", "GET", "/network/series", nil, nil); got.Status != 401 {
		t.Fatalf("no token: %d", got.Status)
	}
	for _, p := range []string{"1y", "month"} {
		got := r.call(r.view.Access, "GET", "/network/series?period="+p, nil, nil)
		if got.Status != 400 || got.JSON(t)["error"] == nil {
			t.Fatalf("period %s: %d %s", p, got.Status, got.Raw)
		}
	}
	for _, q := range []string{"?site=nope", "?site=" + c.ID} {
		if got := r.call(r.view.Access, "GET", "/network/series"+q, nil, nil); got.Status != 404 {
			t.Fatalf("%s: %d", q, got.Status)
		}
	}
	for _, p := range []string{"", "today", "24h", "7d", "30d"} {
		x := r.call(r.view.Access, "GET", "/network/series?period="+p, nil, nil)
		if x.Status != 200 {
			t.Fatalf("%q: %d %s", p, x.Status, x.Raw)
		}
		j := x.JSON(t)
		ts, dn, up, lat := j["t"].([]any), j["down_bps"].([]any), j["up_bps"].([]any), j["latency_ms"].([]any)
		if len(ts) == 0 || len(dn) != len(ts) || len(up) != len(ts) || len(lat) != len(ts) {
			t.Fatalf("%q: lengths t %d down %d up %d latency %d", p, len(ts), len(dn), len(up), len(lat))
		}
		if j["routers_total"] != float64(3) || j["routers_included"] != float64(2) {
			t.Errorf("%q: routers %v included %v", p, j["routers_total"], j["routers_included"])
		}
		if _, err := time.Parse(time.RFC3339, ts[0].(string)); err != nil || j["from"] == nil || j["to"] == nil || j["period"] == "" {
			t.Errorf("%q: %v %v", p, ts[0], err)
		}
		now := j["now"].(map[string]any)
		wantDown, wantLat, _, _ := r.netWant(t, []string{r.A.ID, r.B.ID}, "", -1)
		if !near(now["down_bps"], wantDown) || !near(now["down_bps"], 3_000_000) || !near(now["up_bps"], 600_000) || now["latency_ms"] != wantLat {
			t.Errorf("%q: now %v, want down %v latency %v", p, now, wantDown, wantLat)
		}
	}
	j := r.call(r.view.Access, "GET", "/network/series?period=7d", nil, nil).JSON(t)
	if j["period"] != "7d" || j["bucket_s"] != float64(3600) {
		t.Fatalf("7d: %v %v", j["period"], j["bucket_s"])
	}
	dn, lat := j["down_bps"].([]any), j["latency_ms"].([]any)
	filled := -1
	for i := range dn {
		if dn[i] != nil {
			if filled >= 0 {
				t.Fatalf("two filled buckets: %d and %d", filled, i)
			}
			filled = i
		} else if lat[i] != nil {
			t.Errorf("bucket %d: latency without throughput %v", i, lat[i])
		}
	}
	// 22.5 MB in an hour is 50,000 bit/s; the latency is the mean over every reply ((10+20+30)/3 from the
	// test's own pings), not the mean of the router means.
	if filled < 0 {
		t.Fatal("no bucket filled")
	}
	_, _, wantDown, wantLat := r.netWant(t, []string{r.A.ID, r.B.ID}, metrics.Period7d, filled)
	if !near(dn[filled], wantDown) || !near(dn[filled], 50_000) || lat[filled] != wantLat {
		t.Fatalf("filled bucket %d: down %v latency %v, want %v %v", filled, dn[filled], lat[filled], wantDown, wantLat)
	}
	one := r.call(r.view.Access, "GET", "/network/series?period=7d&site="+r.A.ID, nil, nil).JSON(t)
	ld := one["down_bps"].([]any)
	_, aLat, _, aBucketLat := r.netWant(t, []string{r.A.ID}, metrics.Period7d, filled)
	if one["routers_total"] != float64(1) || one["routers_included"] != float64(1) || !near(ld[filled], 16_667) ||
		one["latency_ms"].([]any)[filled] != aBucketLat || one["now"].(map[string]any)["latency_ms"] != aLat || !near(one["now"].(map[string]any)["down_bps"], 1_000_000) {
		t.Errorf("scoped to A: %v", one)
	}
	none := r.call(r.view.Access, "GET", "/network/series?site="+d.ID, nil, nil).JSON(t)
	if n := none["now"].(map[string]any); n["down_bps"] != nil || n["latency_ms"] != nil || none["routers_included"] != float64(0) {
		t.Errorf("router without readings: %v", none)
	}
	for _, v := range none["down_bps"].([]any) {
		if v != nil {
			t.Fatalf("router without readings has a value: %v", none["down_bps"])
		}
	}
}
