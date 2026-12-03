package web

import (
	"fmt"
	"html/template"
	"math"
	"sort"
	"time"

	"ispbill/internal/billing"
	"ispbill/internal/chart"
	"ispbill/internal/metrics"
	"ispbill/internal/store"
)

// The Overview's two chart groups, Money and Network. Every chart is drawn from stored data only, in
// the scope of the header's router switch; a chart with nothing behind it is left out, not drawn empty.
// Money reads the payments and accounts in one pass over the store and adds them up with
// billing.MoneySeries (the same revenue rule as every other money figure); Network sums each router's
// in-memory series (metrics.NetSeries) and the fleet monitor's availability (fleet.AvailabilityReport).

type ovChart struct {
	Title, Sub string
	Chart      template.HTML
}

func kesText(n int) string { return "KES " + chart.Grouped(float64(n)) }

// ovMoney is what the Money group and the Today cards read from the payments and accounts in scope.
type ovMoney struct {
	M        billing.Money
	PkgName  map[string]string
	Pays     []store.Payment // in scope, every status
	TodayPay int             // payments counted as revenue today (EAT)
}

// moneyData reads the payments and accounts in scope once and adds them up with billing.MoneySeries.
func (s *Server) moneyData(sc scope, now time.Time) ovMoney {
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
	day := now.In(billing.EAT)
	dayStart := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, billing.EAT)
	n := 0
	for _, p := range pays {
		if billing.CountsAsRevenueAt(p, now) && !p.PaidAt.Before(dayStart) && p.PaidAt.Before(dayStart.AddDate(0, 0, 1)) {
			n++
		}
	}
	return ovMoney{M: billing.MoneySeries(pays, accts, now), PkgName: pkgName, Pays: pays, TodayPay: n}
}

// planName names a plan id for the money charts ("No plan" for a payment without one).
func (o ovMoney) planName(k string) string {
	if n := o.PkgName[k]; n != "" {
		return n
	}
	return "No plan"
}

// moneyCharts draws the Money group.
func (s *Server) moneyCharts(md ovMoney) []ovChart {
	m := md.M
	var out []ovChart
	if m.AnyRevenue {
		var days []chart.VBar
		for i, v := range m.Days {
			d := m.DayStart.AddDate(0, 0, i)
			days = append(days, chart.VBar{Label: fmt.Sprint(d.Day()), Value: float64(v), Soon: i == 29, Hint: d.Format("Mon 2 Jan") + ": " + kesText(v)})
		}
		out = append(out, ovChart{Title: "Revenue per day", Sub: "last 30 days", Chart: chart.BarsVUnit(days, 560, 190, "Revenue per day over the last 30 days, KES", "KES")})
		var months []chart.VBar
		for i, v := range m.Months {
			d := m.MonthStart.AddDate(0, i, 0)
			months = append(months, chart.VBar{Label: d.Format("Jan"), Value: float64(v), Soon: i == 11, Hint: d.Format("January 2006") + ": " + kesText(v)})
		}
		out = append(out, ovChart{Title: "Revenue per month", Sub: "last 12 months", Chart: chart.BarsVUnit(months, 560, 190, "Revenue per month over the last 12 months, KES", "KES")})
	}
	if len(m.ByPlan) > 0 {
		out = append(out, ovChart{Title: "Revenue by plan", Sub: "last 30 days", Chart: chart.BarsH(mixRows(m.ByPlan, md.planName), chart.ColGold, "")})
	}
	if len(m.ByMethod) > 0 {
		out = append(out, ovChart{Title: "Revenue by payment method", Sub: "last 30 days", Chart: chart.BarsH(mixRows(m.ByMethod, payMethodName), chart.ColGold, "")})
	}
	if m.AnyNew {
		var weeks []chart.VBar
		for i, v := range m.Weeks {
			d := m.WeekStart.AddDate(0, 0, 7*i)
			weeks = append(weeks, chart.VBar{Label: d.Format("2 Jan"), Value: float64(v), Soon: i == 11, Hint: fmt.Sprintf("Week of %s: %d new", d.Format("Mon 2 Jan"), v)})
		}
		out = append(out, ovChart{Title: "New subscribers per week", Sub: "last 12 weeks, houses added", Chart: chart.BarsV(weeks, 560, 190, "New subscribers per week over the last 12 weeks")})
	}
	return out
}

// mixRows turns a key -> {KES, payments} map into bars, biggest first.
func mixRows(m map[string][2]int, name func(string) string) []chart.BarRow {
	var rows []chart.BarRow
	for k, v := range m {
		rows = append(rows, chart.BarRow{Label: name(k), Value: float64(v[0]), Text: kesText(v[0])})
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
		out = append(out, ovChart{Title: "Throughput, all routers", Sub: "WAN, last 7 days", Chart: chart.LineChart(chart.LineOpts{T: tot.T, XLayout: lay, Unit: "Mbps",
			Series: chart.SpeedSeries(tot.Down, tot.Up), Ticks: chart.SpeedTicks})})
	}
	if s.hasOps() && len(ids) > 0 {
		rep := s.ops.Fleet.AvailabilityReport(ids, netPeriod, now)
		if hasValue(rep.Fleet) {
			out = append(out, ovChart{Title: "Routers up", Sub: "share of routers answering, last 7 days", Chart: chart.UptimeChart(rep.T, rep.Fleet, lay, "routers up", "")})
		}
	}
	if tot.HasPing {
		out = append(out, ovChart{Title: "Average latency", Sub: "ping from the routers, last 7 days", Chart: chart.LineChart(chart.LineOpts{T: tot.T, XLayout: lay, Unit: "ms (average round trip)",
			Series: []chart.LineSeries{{Name: "latency", Color: chart.ColViol, Vals: tot.LatencyMs}}})})
	}
	if tot.HasOnline {
		out = append(out, ovChart{Title: "Houses online", Sub: "average houses with traffic, last 7 days", Chart: chart.LineChart(chart.LineOpts{T: tot.T, XLayout: lay, Unit: "houses",
			Series: []chart.LineSeries{{Name: "houses online", Color: chart.ColTeal, Vals: tot.Online, Area: true}}})})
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
