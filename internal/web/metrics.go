package web

import (
	"encoding/csv"
	"fmt"
	"html/template"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"ispbill/internal/billing"
	"ispbill/internal/chart"
	"ispbill/internal/metrics"
)

func (s *Server) metricsRoutes(get, post func(string, http.HandlerFunc)) {
	get("/admin/metrics.csv", s.adminMetricsCSV)
	get("/admin/metrics/flat", s.adminMetricsFlat)
	post("/admin/metrics/demo", s.adminMetricsDemo)
}

// collectorFor returns the collector of the selected building. With "all
// buildings" selected, or a building that is not collecting yet, it redirects
// with an explanation and returns false.
func (s *Server) collectorFor(w http.ResponseWriter, r *http.Request, site string) (*metrics.Collector, string, bool) {
	if site == "" {
		sc := s.scopeOf(r)
		if sc.All {
			if s.hasOps() { // the fleet overview is the all-buildings view of the network
				http.Redirect(w, r, "/admin/routers", http.StatusSeeOther)
				return nil, "", false
			}
			s.back(w, r, "/admin/sites", "Choose a router to see its usage.")
			return nil, "", false
		}
		site = sc.ID
	}
	col := s.mgr.Collector(site)
	if col == nil {
		s.back(w, r, "/admin/sites/view?id="+url.QueryEscape(site), "This router is not collecting yet: it is paused or not joined.")
		return nil, "", false
	}
	return col, site, true
}

// oltSeries is the speed pair of the OLT port chart: the download/upload styling, named by direction.
func oltSeries(down, up []float64) []chart.LineSeries {
	s := chart.SpeedSeries(down, up)
	s[0].Name, s[1].Name = "to houses", "from houses"
	return s
}

func tbText(gb float64) string {
	if gb >= 1000 {
		return fmt.Sprintf("%.2f TB", gb/1000)
	}
	return fmt.Sprintf("%.1f GB", gb)
}

func svcBars(rows []metrics.SvcRow) template.HTML {
	var b []chart.BarRow
	for _, r := range rows {
		b = append(b, chart.BarRow{Label: r.Name, Value: r.GB, Text: fmt.Sprintf("%s · %.0f%%", tbText(r.GB), r.SharePct)})
	}
	return chart.BarsH(b, chart.ColDown, "No service data yet. It fills when the router sends traffic-flow data (see README).")
}

// pagePeriod reads the metrics pages' ?period=; today by default and for anything unknown.
func pagePeriod(r *http.Request) metrics.Period {
	p, _ := metrics.ParsePeriod(r.URL.Query().Get("period"), metrics.PeriodToday,
		metrics.SpellToday, metrics.Spell7d, metrics.Spell30d, metrics.SpellMonth)
	return p
}

// adminUsageTab is the Usage tab of Performance. Usage is per router, but a tab must not throw the reader off the
// page: with "All routers" selected it shows the router named by ?router=, else the first router in the user's scope
// that is collecting, and says so; with no router to show it is the page with an empty state, never a redirect.
func (s *Server) adminUsageTab(w http.ResponseWriter, r *http.Request) {
	sc := s.scopeOf(r)
	site, pick := "", false
	if !sc.All {
		site = sc.ID
	} else {
		pick = true
		want := r.URL.Query().Get("router")
		for _, st := range sc.Sites {
			if s.mgr.Collector(st.ID) == nil {
				continue
			}
			if st.ID == want {
				site = st.ID
				break
			}
			if site == "" {
				site = st.ID
			}
		}
	}
	var col *metrics.Collector
	if site != "" {
		col = s.mgr.Collector(site)
	}
	if col == nil {
		pg := s.page(r, "metrics")
		pg.Data["UsageSite"] = ""
		for _, st := range sc.Sites {
			if st.ID == site {
				pg.Data["UsageSite"] = st.Name
			}
		}
		s.render(w, "admin_metrics_none", pg)
		return
	}
	s.adminMetrics(w, r, col, site, pick)
}

func (s *Server) adminMetrics(w http.ResponseWriter, r *http.Request, col *metrics.Collector, site string, pick bool) {
	pg := s.page(r, "metrics")
	period := pagePeriod(r)
	sortKey := r.URL.Query().Get("sort")
	rep := col.BuildReport(period, s.svc.Now())
	metrics.SortFlats(rep.Flats, sortKey)
	lay := metrics.XLayout(rep.Tier, period)
	cfg := col.Config()

	wan := chart.LineChart(chart.LineOpts{T: rep.WAN.T, XLayout: lay, Unit: "Mbps", CapLine: cfg.WANCapMbps, CapLabel: fmt.Sprintf("capacity %.0f", cfg.WANCapMbps),
		Series: chart.SpeedSeries(rep.WAN.Vals["down"], rep.WAN.Vals["up"]), Ticks: chart.SpeedTicks,
		Empty: "No WAN data yet. It appears once the router answers."})
	olt := chart.LineChart(chart.LineOpts{T: rep.OLT.T, XLayout: lay, Unit: "Mbps",
		Series: oltSeries(rep.OLT.Vals["down"], rep.OLT.Vals["up"]), Ticks: chart.SpeedTicks,
		Empty: "No OLT port data yet."})

	// Top 10 flats by download.
	top := append([]metrics.FlatRow(nil), rep.Flats...)
	metrics.SortFlats(top, "down")
	var bars []chart.BarRow
	for i, f := range top {
		if i >= 10 || f.DownGB <= 0 {
			break
		}
		bars = append(bars, chart.BarRow{Label: f.Flat, Value: f.DownGB, Text: fmt.Sprintf("%s · %.0f%%", tbText(f.DownGB), f.SharePct),
			Href: "/admin/metrics/flat?code=" + f.Code + "&period=" + string(period)})
	}
	topChart := chart.BarsH(bars, chart.ColDown, "No house traffic recorded for this period yet.")

	cols := []string{chart.ColViol, chart.ColAqua, chart.ColMag}
	var lat []chart.LineSeries
	targets := make([]string, 0, len(rep.Latency.Vals))
	for t := range rep.Latency.Vals {
		targets = append(targets, t)
	}
	sortStrings(targets)
	for i, t := range targets {
		lat = append(lat, chart.LineSeries{Name: t, Color: cols[i%len(cols)], Vals: rep.Latency.Vals[t]})
	}
	latency := chart.LineChart(chart.LineOpts{T: rep.Latency.T, XLayout: lay, Unit: "ms (average round trip)", Series: lat, Empty: "No ping data yet."})
	loss := chart.LineChart(chart.LineOpts{T: rep.Loss.T, XLayout: lay, Unit: "% packets lost", Height: 200,
		Series: []chart.LineSeries{{Name: "loss", Color: chart.ColCap, Vals: rep.Loss.Vals["loss"]}}, Empty: "No ping data yet."})

	tabs, tab, tabName := pg.Data["MTabs"], pg.Data["MTab"], pg.Data["MLabel"] // the page's own data replaces the shell's; the tab strip stays
	pg.Data = map[string]any{
		"MTabs": tabs, "MTab": tab, "MLabel": tabName,
		"R": rep, "Periods": metrics.Periods, "Period": string(period), "Sort": sortKey,
		"WANChart": wan, "OLTChart": olt, "TopChart": topChart, "SvcChart": svcBars(rep.Services),
		"LatChart": latency, "LossChart": loss, "Busy": chart.HourBars(rep.Busy),
		"Cfg": cfg, "Mock": s.cfg.RouterMock, "FUPTB": cfg.FUPTB,
		"FUPTBUsed": rep.MonthGB / 1000, "FUPBar": clampPct(rep.FUPPct),
		"C": map[string]any{"WANUtil": metrics.QoEWANUtilPct, "WANHours": metrics.QoEWANHours, "CapShare": metrics.QoECapSharePct,
			"MinOnline": metrics.QoEMinOnlineMin, "Loss": metrics.QoELossPct, "FUPWarn": metrics.FUPWarnPct},
		"Now": s.svc.Now(), "Figs": usageFigs(rep, cfg.FUPTB),
	}
	if pick { // "All routers" is selected: say which router this is, and let the reader change it
		type opt struct{ ID, Name string }
		var opts []opt
		for _, st := range s.scopeOf(r).Sites {
			if s.mgr.Collector(st.ID) != nil {
				opts = append(opts, opt{st.ID, st.Name})
				if st.ID == site {
					pg.Data["UsageSite"] = st.Name
				}
			}
		}
		pg.Data["UsagePick"], pg.Data["UsageRouter"], pg.Data["UsageOpts"] = true, site, opts
	}
	s.render(w, "admin_metrics", pg)
}

// usageFigs is the figures strip of the Usage tab.
func usageFigs(r metrics.Report, fupTB float64) []listFig {
	const none = "no data yet"
	wan := listFig{K: "WAN this month", V: none, S: fmt.Sprintf("of %.0f TB", fupTB)}
	if r.MonthGB > 0 {
		wan.V, wan.S = fmt.Sprintf("%.2f TB", r.MonthGB/1000), fmt.Sprintf("of %.0f TB, %.1f%%", fupTB, r.FUPPct)
	}
	now := listFig{K: "WAN now, down / up", V: none, S: fmt.Sprintf("capacity %.0f Mbps", r.WANCapMbps)}
	if r.WANLive {
		now.V = fmt.Sprintf("%.1f / %.1f", r.WANDownMbps, r.WANUpMbps)
		now.S = fmt.Sprintf("of %.0f Mbps, using %.1f%%", r.WANCapMbps, 100*r.WANDownMbps/math.Max(r.WANCapMbps, 1))
	}
	peak := listFig{K: "Peak WAN use", V: none, S: "highest 30 s"}
	if len(r.WAN.T) > 0 {
		peak.V = fmt.Sprintf("%.1f%%", r.PeakUtilPct)
	}
	lat := listFig{K: "Latency", V: none}
	if r.HasPing {
		lat.V, lat.S = fmt.Sprintf("%.1f ms", r.AvgLatencyMs), fmt.Sprintf("loss %.1f%%", r.AvgLossPct)
	}
	cpu := listFig{K: "Router CPU", V: none}
	if r.HasSys {
		cpu.V = fmt.Sprintf("%d%%", r.CPU)
		if r.HasTemp {
			cpu.S = fmt.Sprintf("%.1f \u00b0C", r.TempC)
		} else {
			cpu.S = "no temperature sensor"
		}
	}
	if r.FUPWarn {
		wan.Tone = "warn"
	}
	if r.PeakUtilPct > 85 {
		peak.Tone = "warn"
	}
	if r.AvgLossPct > 1 {
		lat.Tone = "warn"
	}
	return []listFig{wan, now, peak, lat, cpu, {K: "Active houses", V: r.ActiveFlats, S: fmt.Sprintf("of %d", r.TotalFlats)}}
}

func sortStrings(a []string) {
	for i := 1; i < len(a); i++ {
		for j := i; j > 0 && a[j] < a[j-1]; j-- {
			a[j], a[j-1] = a[j-1], a[j]
		}
	}
}

func clampPct(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 100 {
		return 100
	}
	return v
}

func (s *Server) adminMetricsFlat(w http.ResponseWriter, r *http.Request) {
	pg := s.page(r, "metrics")
	period := pagePeriod(r)
	code := strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("code")))
	acct, found := s.svc.AccountByCode(code)
	if !found {
		http.NotFound(w, r)
		return
	}
	col, _, ok := s.collectorFor(w, r, acct.SiteID)
	if !ok {
		return
	}
	fr := col.BuildFlat(code, period, s.svc.Now())
	if !fr.Found {
		http.NotFound(w, r)
		return
	}
	lay := metrics.XLayout(fr.Tier, period)
	line := chart.LineChart(chart.LineOpts{T: fr.Series.T, XLayout: lay, Unit: "Mbps", CapLine: fr.Row.CapMbps, CapLabel: fmt.Sprintf("plan %.0f", fr.Row.CapMbps),
		Series: chart.SpeedSeries(fr.Series.Vals["down"], fr.Series.Vals["up"]), Ticks: chart.SpeedTicks,
		Empty: "No traffic recorded for this house in this period."})
	pg.Data = map[string]any{"F": fr, "Row": fr.Row, "Period": string(period), "Periods": metrics.Periods,
		"Chart": line, "SvcChart": svcBars(fr.Services)}
	s.render(w, "admin_metrics_flat", pg)
}

func (s *Server) adminMetricsCSV(w http.ResponseWriter, r *http.Request) {
	col, _, ok := s.collectorFor(w, r, "")
	if !ok {
		return
	}
	period := pagePeriod(r)
	rep := col.BuildReport(period, s.svc.Now())
	metrics.SortFlats(rep.Flats, r.URL.Query().Get("sort"))
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="house-usage-`+string(period)+`.csv"`)
	cw := csv.NewWriter(w)
	cw.Write([]string{"house_number", "account_code", "package", "state", "download_gb", "upload_gb", "share_pct", "peak_mbps", "pct_time_at_cap", "online_hours", "current_mbps", "top_services"})
	for _, f := range rep.Flats {
		var tops []string
		for _, t := range f.Top {
			tops = append(tops, fmt.Sprintf("%s %.0f%%", t.Name, t.SharePct))
		}
		cur := ""
		if f.CurrentMbps >= 0 {
			cur = fmt.Sprintf("%.2f", f.CurrentMbps)
		}
		cw.Write([]string{csvSafe(f.Flat), f.Code, csvSafe(f.Package), f.State, fmt.Sprintf("%.3f", f.DownGB), fmt.Sprintf("%.3f", f.UpGB),
			fmt.Sprintf("%.1f", f.SharePct), fmt.Sprintf("%.2f", f.PeakMbps), fmt.Sprintf("%.1f", f.CapPct),
			fmt.Sprintf("%.1f", f.OnlineMin/60), cur, strings.Join(tops, "; ")})
	}
	cw.Flush()
}

// adminMetricsDemo fills synthetic history (ROUTER_MOCK only).
func (s *Server) adminMetricsDemo(w http.ResponseWriter, r *http.Request) {
	if !s.cfg.RouterMock {
		http.Error(w, "demo data is only available with ROUTER_MOCK=true", http.StatusForbidden)
		return
	}
	days := 35
	if n, _ := strconv.Atoi(r.PostFormValue("days")); n > 0 && n <= 60 {
		days = n
	}
	col, _, ok := s.collectorFor(w, r, "")
	if !ok {
		return
	}
	col.SeedDemo(s.svc.Now(), days)
	s.back(w, r, "/admin/performance?tab=usage&period="+url.QueryEscape(r.PostFormValue("period")), "Demo history generated ("+strconv.Itoa(days)+" days)")
}

var _ = time.Second
var _ = billing.EAT
