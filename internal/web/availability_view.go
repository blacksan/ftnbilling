package web

import (
	"fmt"
	"html/template"
	"math"
	"net/url"

	"ispbill/internal/chart"
	"ispbill/internal/metrics"
)

// availView is the Availability panel of the router page and the Uptime page: one router's percent up
// per bucket (fleet.AvailabilityReport) for today, 7 days or 30 days, as a stepped line.
type availView struct {
	Periods []availLink
	Pct     string
	Chart   template.HTML
}

type availLink struct {
	Label, Href string
	On          bool
}

// availPeriodOf reads the panel's ?up= period; 7 days by default and for anything unknown.
func availPeriodOf(v string) metrics.Period {
	p, _ := metrics.ParsePeriod(v, metrics.Period7d, metrics.SpellToday, metrics.Spell7d, metrics.Spell30d)
	return p
}

// availPanel builds the panel for one router; base is the page address the period links keep.
func (s *Server) availPanel(id string, p metrics.Period, base url.Values, path string) *availView {
	if !s.hasOps() {
		return nil
	}
	rep := s.ops.Fleet.AvailabilityReport([]string{id}, p, s.svc.Now())
	v := &availView{Chart: chart.UptimeChartWide(rep.T, rep.Per[id], metrics.XLayout(rep.Tier, p), "router up", "No probe data in this period yet. It fills as the monitor runs.")}
	if o := rep.Overall[id]; !math.IsNaN(o) {
		v.Pct = fmt.Sprintf("%.2f%%", o)
	}
	for _, x := range []struct {
		k, label string
		p        metrics.Period
	}{{"today", "Today", metrics.PeriodToday}, {"7d", "7 days", metrics.Period7d}, {"30d", "30 days", metrics.Period30d}} {
		q := url.Values{}
		for k, vs := range base {
			q[k] = vs
		}
		q.Set("up", x.k)
		v.Periods = append(v.Periods, availLink{Label: x.label, Href: path + "?" + q.Encode() + "#avail", On: x.p == p})
	}
	return v
}
