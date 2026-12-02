package web

import (
	"math"
	"net/http"
	"time"

	"ispbill/internal/metrics"
)

// Fleet network series (docs/api/v11-network.md): WAN throughput and ping latency of every router in
// scope added up per bucket, by the rules of the Overview's Network charts (metrics.SumNet).

func (s *Server) netSeriesRoutes(h func(pattern, role string, f apiFunc)) {
	h("GET /api/v1/network/series", "viewer", s.apiNetworkSeries)
}

type apiNetNow struct {
	DownBps   *int64   `json:"down_bps"`
	UpBps     *int64   `json:"up_bps"`
	LatencyMs *float64 `json:"latency_ms"`
}

type apiNetSeries struct {
	Period          string     `json:"period"`
	From            string     `json:"from"`
	To              string     `json:"to"`
	BucketS         int64      `json:"bucket_s"`
	T               []string   `json:"t"`
	DownBps         []*int64   `json:"down_bps"`
	UpBps           []*int64   `json:"up_bps"`
	LatencyMs       []*float64 `json:"latency_ms"`
	RoutersTotal    int        `json:"routers_total"`
	RoutersIncluded int        `json:"routers_included"`
	Now             apiNetNow  `json:"now"`
}

// bpsOf turns Mbps into whole bit/s, rounded; nil for NaN.
func bpsOf(mbps float64) *int64 {
	if math.IsNaN(mbps) || math.IsInf(mbps, 0) {
		return nil
	}
	v := int64(math.Round(mbps * 1e6))
	return &v
}

// msOf rounds a latency to two decimals; nil for NaN.
func msOf(ms float64) *float64 {
	if math.IsNaN(ms) || math.IsInf(ms, 0) {
		return nil
	}
	v := math.Round(ms*100) / 100
	return &v
}

// apiNetworkSeries: GET /api/v1/network/series?period=&site= — throughput and latency of all routers.
func (s *Server) apiNetworkSeries(w http.ResponseWriter, r *http.Request, c *apiCtx) {
	site := r.URL.Query().Get("site")
	if site != "" && !s.siteExists(site) {
		apiErr(w, http.StatusNotFound, codeNotFound, "No such router.", nil)
		return
	}
	p, ok := availPeriod(w, r)
	if !ok {
		return
	}
	now := s.svc.Now()
	from, to, tier := metrics.Window(p, now)
	list := s.scopedRouters(site)
	var parts []metrics.NetSeries
	var live []metrics.NetNow
	out := apiNetSeries{Period: string(p), From: from.UTC().Format(time.RFC3339), To: to.UTC().Format(time.RFC3339), BucketS: tier.Seconds(), RoutersTotal: len(list)}
	for _, st := range list {
		col := s.mgr.Collector(st.ID)
		if col == nil {
			continue
		}
		ns := col.NetSeriesWANPing(p, now) // houses online is not part of this answer
		if ns.HasData() {
			out.RoutersIncluded++
		}
		parts = append(parts, ns)
		live = append(live, col.NetNow(now))
	}
	tot := metrics.SumNet(parts, tier)
	ts := tot.T
	if ts == nil {
		ts = metrics.PeriodBuckets(p, now)
	}
	n := len(ts)
	out.T, out.DownBps, out.UpBps, out.LatencyMs = make([]string, n), make([]*int64, n), make([]*int64, n), make([]*float64, n)
	for i, t := range ts {
		out.T[i] = t.UTC().Format(time.RFC3339)
		if tot.T != nil {
			out.DownBps[i], out.UpBps[i], out.LatencyMs[i] = bpsOf(tot.Down[i]), bpsOf(tot.Up[i]), msOf(tot.LatencyMs[i])
		}
	}
	dn, up, lat := metrics.SumNetNow(live)
	out.Now = apiNetNow{DownBps: bpsOf(dn / 1e6), UpBps: bpsOf(up / 1e6), LatencyMs: msOf(lat)}
	writeJSON(w, http.StatusOK, out)
}
