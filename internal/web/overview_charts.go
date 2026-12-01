package web

import (
	"fmt"
	"html/template"
	"math"
	"sort"
	"time"

	"ispbill/internal/billing"
	"ispbill/internal/metrics"
	"ispbill/internal/store"
)

// The Overview's two chart groups, Money and Network. Every chart is drawn from stored data only, in
// the scope of the header's router switch; a chart with nothing behind it is left out, not drawn empty.
// Money reads the payments and accounts in one pass over the store; Network sums each router's
// in-memory series (metrics.NetSeries) and the fleet monitor's availability (fleet.AvailabilityReport).

type ovChart struct {
	Title, Sub string
	Chart      template.HTML
}

// moneyData is what the Money charts need, computed from the store rows.
type moneyData struct {
	Days       [30]int // revenue per EAT day, oldest first, today last
	DayStart   time.Time
	Months     [12]int // revenue per calendar month, this month last
	MonthStart time.Time
	ByPlan     map[string][2]int // package id -> {KES, payments}, last 30 days
	ByMethod   map[string][2]int
	Weeks      [12]int // accounts created per week (Monday EAT), this week last
	WeekStart  time.Time
	AnyRevenue bool
	AnyNew     bool
}

func dayEAT(t time.Time) time.Time {
	e := t.In(billing.EAT)
	return time.Date(e.Year(), e.Month(), e.Day(), 0, 0, 0, 0, billing.EAT)
}

// buildMoney counts revenue the same way as the Overview's tiles (billing.CountsAsRevenue).
func buildMoney(pays []store.Payment, accts []store.Account, now time.Time) moneyData {
	var m moneyData
	today := dayEAT(now)
	m.DayStart = today.AddDate(0, 0, -29)
	ne := now.In(billing.EAT)
	thisMonth := time.Date(ne.Year(), ne.Month(), 1, 0, 0, 0, 0, billing.EAT)
	m.MonthStart = thisMonth.AddDate(0, -11, 0)
	m.ByPlan, m.ByMethod = map[string][2]int{}, map[string][2]int{}
	for _, p := range pays {
		if !billing.CountsAsRevenue(p) || p.PaidAt.After(now.Add(time.Hour)) {
			continue
		}
		d := dayEAT(p.PaidAt)
		if i := int(math.Round(d.Sub(m.DayStart).Hours() / 24)); i >= 0 && i < 30 {
			m.Days[i] += p.AmountKES
			m.AnyRevenue = true
			bp := m.ByPlan[p.PackageID]
			m.ByPlan[p.PackageID] = [2]int{bp[0] + p.AmountKES, bp[1] + 1}
			bm := m.ByMethod[p.Method]
			m.ByMethod[p.Method] = [2]int{bm[0] + p.AmountKES, bm[1] + 1}
		}
		pe := p.PaidAt.In(billing.EAT)
		if i := (pe.Year()-m.MonthStart.Year())*12 + int(pe.Month()) - int(m.MonthStart.Month()); i >= 0 && i < 12 {
			m.Months[i] += p.AmountKES
			m.AnyRevenue = true
		}
	}
	wd := (int(today.Weekday()) + 6) % 7 // days since Monday
	thisWeek := today.AddDate(0, 0, -wd)
	m.WeekStart = thisWeek.AddDate(0, 0, -7*11)
	for _, a := range accts {
		if a.CreatedAt.IsZero() || a.CreatedAt.After(now) {
			continue
		}
		d := dayEAT(a.CreatedAt)
		if i := int(math.Floor(d.Sub(m.WeekStart).Hours() / (24 * 7))); i >= 0 && i < 12 {
			m.Weeks[i]++
			m.AnyNew = true
		}
	}
	return m
}

func kesText(n int) string { return "KES " + metrics.Grouped(float64(n)) }

// moneyCharts draws the Money group.
func (s *Server) moneyCharts(sc scope, now time.Time) []ovChart {
	var pays []store.Payment
	var accts []store.Account
	pkgName := map[string]string{}
	s.st.View(func(d *store.Data) {
		for _, p := range d.Payments {
			if sc.Has(p.SiteID) {
				pays = append(pays, p)
			}
		}
		for _, a := range d.Accounts {
			if sc.Has(a.SiteID) {
				accts = append(accts, a)
			}
		}
		for _, a := range d.ClosedAccounts {
			if sc.Has(a.SiteID) {
				accts = append(accts, a)
			}
		}
		for id, p := range d.Packages {
			pkgName[id] = p.Name
		}
	})
	m := buildMoney(pays, accts, now)
	var out []ovChart
	if m.AnyRevenue {
		var days []metrics.VBar
		for i, v := range m.Days {
			d := m.DayStart.AddDate(0, 0, i)
			days = append(days, metrics.VBar{Label: fmt.Sprint(d.Day()), Value: float64(v), Soon: i == 29, Hint: d.Format("Mon 2 Jan") + ": " + kesText(v)})
		}
		out = append(out, ovChart{Title: "Revenue per day", Sub: "last 30 days", Chart: metrics.BarsVUnit(days, 560, 190, "Revenue per day over the last 30 days, KES", "KES")})
		var months []metrics.VBar
		for i, v := range m.Months {
			d := m.MonthStart.AddDate(0, i, 0)
			months = append(months, metrics.VBar{Label: d.Format("Jan"), Value: float64(v), Soon: i == 11, Hint: d.Format("January 2006") + ": " + kesText(v)})
		}
		out = append(out, ovChart{Title: "Revenue per month", Sub: "last 12 months", Chart: metrics.BarsVUnit(months, 560, 190, "Revenue per month over the last 12 months, KES", "KES")})
	}
	if len(m.ByPlan) > 0 {
		out = append(out, ovChart{Title: "Revenue by plan", Sub: "last 30 days", Chart: metrics.BarsH(mixRows(m.ByPlan, func(k string) string {
			if n := pkgName[k]; n != "" {
				return n
			}
			return "No plan"
		}), metrics.ColTeal, "")})
	}
	if len(m.ByMethod) > 0 {
		out = append(out, ovChart{Title: "Revenue by payment method", Sub: "last 30 days", Chart: metrics.BarsH(mixRows(m.ByMethod, payMethodName), metrics.ColTeal, "")})
	}
	if m.AnyNew {
		var weeks []metrics.VBar
		for i, v := range m.Weeks {
			d := m.WeekStart.AddDate(0, 0, 7*i)
			weeks = append(weeks, metrics.VBar{Label: d.Format("2 Jan"), Value: float64(v), Soon: i == 11, Hint: fmt.Sprintf("Week of %s: %d new", d.Format("Mon 2 Jan"), v)})
		}
		out = append(out, ovChart{Title: "New subscribers per week", Sub: "last 12 weeks, houses added", Chart: metrics.BarsV(weeks, 560, 190, "New subscribers per week over the last 12 weeks")})
	}
	return out
}

// mixRows turns a key -> {KES, payments} map into bars, biggest first.
func mixRows(m map[string][2]int, name func(string) string) []metrics.BarRow {
	var rows []metrics.BarRow
	for k, v := range m {
		rows = append(rows, metrics.BarRow{Label: name(k), Value: float64(v[0]), Text: kesText(v[0])})
	}
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].Value != rows[j].Value {
			return rows[i].Value > rows[j].Value
		}
		return rows[i].Label < rows[j].Label
	})
	if len(rows) > 8 {
		rows = rows[:8]
	}
	return rows
}

// netPeriod is the window of the Network group: the last 7 days, hourly.
const netPeriod = metrics.Period7d

// networkCharts draws the Network group for the routers in scope.
func (s *Server) networkCharts(sc scope, now time.Time) []ovChart {
	var ids []string
	for _, st := range sc.Sites {
		if sc.Has(st.ID) {
			ids = append(ids, st.ID)
		}
	}
	lay := metrics.XLayout(metrics.TH, netPeriod)
	var parts []metrics.NetSeries
	for _, id := range ids {
		if col := s.mgr.Collector(id); col != nil {
			parts = append(parts, col.NetSeries(netPeriod, now))
		}
	}
	tot := metrics.SumNet(parts, metrics.TH)
	var out []ovChart
	if tot.HasWAN {
		out = append(out, ovChart{Title: "Throughput, all routers", Sub: "WAN, last 7 days", Chart: metrics.LineChart(metrics.LineOpts{T: tot.T, XLayout: lay, Unit: "Mbps",
			Series: metrics.SpeedSeries(tot.Down, tot.Up), Ticks: metrics.SpeedTicks})})
	}
	if s.hasOps() && len(ids) > 0 {
		rep := s.ops.Fleet.AvailabilityReport(ids, netPeriod, now)
		if hasValue(rep.Fleet) {
			out = append(out, ovChart{Title: "Routers up", Sub: "share of routers answering, last 7 days", Chart: metrics.UptimeChart(rep.T, rep.Fleet, lay, "routers up", "")})
		}
	}
	if tot.HasPing {
		out = append(out, ovChart{Title: "Average latency", Sub: "ping from the routers, last 7 days", Chart: metrics.LineChart(metrics.LineOpts{T: tot.T, XLayout: lay, Unit: "ms (average round trip)",
			Series: []metrics.LineSeries{{Name: "latency", Color: metrics.ColViol, Vals: tot.LatencyMs}}})})
	}
	if tot.HasOnline {
		out = append(out, ovChart{Title: "Houses online", Sub: "average houses with traffic, last 7 days", Chart: metrics.LineChart(metrics.LineOpts{T: tot.T, XLayout: lay, Unit: "houses",
			Series: []metrics.LineSeries{{Name: "houses online", Color: metrics.ColTeal, Vals: tot.Online, Area: true}}})})
	}
	return out
}

func hasValue(v []float64) bool {
	for _, x := range v {
		if !math.IsNaN(x) {
			return true
		}
	}
	return false
}
