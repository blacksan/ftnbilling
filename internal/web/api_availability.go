package web

import (
	"math"
	"net/http"
	"time"

	"ispbill/internal/fleet"
	"ispbill/internal/metrics"
	"ispbill/internal/store"
)

// Router availability over time (docs/api/v10-availability.md). The numbers come from the fleet monitor's
// probe series (internal/fleet/availability.go): a bucket's figure is the share of probes the router
// answered; the aggregate is the share of routers up, averaged over the routers probed in the bucket.

func (s *Server) availabilityRoutes(h func(pattern, role string, f apiFunc)) {
	h("GET /api/v1/availability", "viewer", s.apiAvailability)
	h("GET /api/v1/sites/{id}/availability", "viewer", s.apiSiteAvailability)
}

// availPeriod reads ?period=: today (also "24h" or empty: since midnight EAT), 7d or 30d.
func availPeriod(w http.ResponseWriter, r *http.Request) (metrics.Period, bool) {
	p, ok := metrics.ParsePeriod(r.URL.Query().Get("period"), metrics.PeriodToday,
		metrics.SpellToday, metrics.Spell24h, metrics.Spell7d, metrics.Spell30d)
	if !ok {
		validationErr(w, map[string]string{"period": "must be today, 7d or 30d"})
		return "", false
	}
	return p, true
}

// scopedRouters lists the routers a call may cover: one (site) or every router that is not removed.
func (s *Server) scopedRouters(site string) []store.Site {
	var out []store.Site
	s.st.View(func(d *store.Data) {
		for _, st := range d.SiteList() {
			if !st.Removed && (site == "" || st.ID == site) {
				out = append(out, st)
			}
		}
	})
	return out
}

// availReport is the fleet report of list, or an empty one when the monitor is off.
func (s *Server) availReport(list []store.Site, p metrics.Period) (fleet.AvailReport, bool) {
	ids := make([]string, len(list))
	for i, st := range list {
		ids[i] = st.ID
	}
	if !s.hasOps() {
		from, to, tier := metrics.Window(p, s.svc.Now())
		return fleet.AvailReport{Period: p, From: from, To: to, Tier: tier, Per: map[string][]float64{}, Overall: map[string]float64{}, FleetOverall: math.NaN()}, false
	}
	return s.ops.Fleet.AvailabilityReport(ids, p, s.svc.Now()), true
}

func pctList(v []float64) []any {
	out := make([]any, len(v))
	for i, x := range v {
		if math.IsNaN(x) {
			out[i] = nil
			continue
		}
		out[i] = math.Round(x*100) / 100
	}
	return out
}

func pctOne(x float64) any {
	if math.IsNaN(x) {
		return nil
	}
	return math.Round(x*100) / 100
}

func availBase(rep fleet.AvailReport, monitor bool) map[string]any {
	ts := make([]string, len(rep.T))
	for i, t := range rep.T {
		ts[i] = t.UTC().Format(time.RFC3339)
	}
	return map[string]any{"period": string(rep.Period), "from": rep.From.UTC().Format(time.RFC3339), "to": rep.To.UTC().Format(time.RFC3339),
		"bucket_s": rep.Tier.Seconds(), "t": ts, "monitor": monitor}
}

// routerStatus is the fleet monitor's word for a router now: up, down or unknown.
func (s *Server) routerStatus(id string) string {
	if !s.hasOps() {
		return fleet.Unknown
	}
	return s.ops.Fleet.State(id).Status
}

// apiAvailability: GET /api/v1/availability?period=&site= — the share of routers up per bucket.
func (s *Server) apiAvailability(w http.ResponseWriter, r *http.Request, c *apiCtx) {
	site := r.URL.Query().Get("site")
	if site != "" && !s.siteExists(site) {
		apiErr(w, http.StatusNotFound, codeNotFound, "No such router.", nil)
		return
	}
	p, ok := availPeriod(w, r)
	if !ok {
		return
	}
	list := s.scopedRouters(site)
	rep, mon := s.availReport(list, p)
	out := availBase(rep, mon)
	pct := rep.Fleet
	if pct == nil {
		pct = make([]float64, len(rep.T))
		for i := range pct {
			pct[i] = math.NaN()
		}
	}
	out["pct"], out["overall_pct"] = pctList(pct), pctOne(rep.FleetOverall)
	up := 0
	routers := make([]map[string]any, 0, len(list))
	for _, st := range list {
		stt := s.routerStatus(st.ID)
		if stt == fleet.Up {
			up++
		}
		ov, ok := rep.Overall[st.ID]
		if !ok {
			ov = math.NaN()
		}
		routers = append(routers, map[string]any{"id": st.ID, "name": st.Name, "status": stt, "overall_pct": pctOne(ov)})
	}
	out["up_now"], out["total"], out["routers"] = up, len(list), routers
	writeJSON(w, http.StatusOK, out)
}

// apiSiteAvailability: GET /api/v1/routers/{id}/availability?period= — one router's percent up per bucket.
func (s *Server) apiSiteAvailability(w http.ResponseWriter, r *http.Request, c *apiCtx) {
	id := r.PathValue("id")
	if !s.siteExists(id) {
		apiErr(w, http.StatusNotFound, codeNotFound, "No such router.", nil)
		return
	}
	p, ok := availPeriod(w, r)
	if !ok {
		return
	}
	list := s.scopedRouters(id)
	if len(list) == 0 { // removed since the check above
		apiErr(w, http.StatusNotFound, codeNotFound, "No such router.", nil)
		return
	}
	rep, mon := s.availReport(list, p)
	out := availBase(rep, mon)
	vals := rep.Per[id]
	if vals == nil {
		vals = make([]float64, len(rep.T))
		for i := range vals {
			vals[i] = math.NaN()
		}
	}
	ov, has := rep.Overall[id]
	if !has {
		ov = math.NaN()
	}
	stt := s.routerStatus(id)
	out["router_id"], out["name"], out["pct"], out["overall_pct"], out["status"] = id, list[0].Name, pctList(vals), pctOne(ov), stt
	upNow := 0
	if stt == fleet.Up {
		upNow = 1
	}
	out["up_now"], out["total"] = upNow, 1
	writeJSON(w, http.StatusOK, out)
}
