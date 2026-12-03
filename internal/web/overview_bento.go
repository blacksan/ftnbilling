package web

import (
	"fmt"
	"html/template"
	"math"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"ispbill/internal/billing"
	"ispbill/internal/chart"
	"ispbill/internal/metrics"
)

// The Overview's Today view: a bento grid of cards. Every number here comes from what the page
// already reads (billing.Overview, the Money series, the routers' in-memory series and the fleet
// monitor); nothing is stored or fetched for it.

// ovView is one of the Overview's three views (Today, Money, Network): the switch above the grid.
type ovView struct{ Key, Title string }

var ovViews = []ovView{{"today", "Today"}, {"money", "Money"}, {"network", "Network"}}

// ovRow is one line of the Today card: a payment, an unmatched payment or an event.
type ovRow struct {
	Title, Sub, Amt, Pill, Href string
}

// ovNextIcon is the icon of a "what's next" item, by its kind.
var ovNextIcon = map[string]string{
	"routers_offline": "sites", "unmatched_payments": "unmatched", "new_devices": "devices", "registrations": "accounts",
	"renewals": "clock", "mac_conflicts": "warn", "no_plan": "packages", "router_tasks": "set-tools",
}

type ovMix struct {
	Name, KES string
	Pct, Tone int
}

type bento struct {
	View string

	TodayNum, Day string // today's revenue without "KES" ("4,500"); today as 2006-01-02 for the payments link

	// Revenue
	RevDays, RevMonths   template.HTML
	DaysFrom, MonthsFrom string
	Delta                int
	DeltaDown            bool
	PayCount             int
	Mix                  []ovMix
	MixBar               template.HTML
	// Throughput (all routers in scope): now and today by hour
	HasNow         bool
	DownNow, UpNow string
	Thr            template.HTML
	// Houses
	Ring template.HTML
	// Routers: availability today
	HasUptime bool
	UptimePct string
	Strip     template.HTML
	// Latency today
	HasLatency bool
	LatAvg     string
	LatSpark   template.HTML
	Rows       []ovRow
}

// ovViewOf reads ?view= (today when missing or unknown).
func ovViewOf(v string) string {
	for _, x := range ovViews {
		if x.Key == v {
			return v
		}
	}
	return "today"
}

// buildBento fills the Today cards from what the Overview handler already holds.
func (s *Server) buildBento(sc scope, now time.Time, ov billing.Overview, md ovMoney, o *overview) bento {
	b := bento{PayCount: md.TodayPay, Delta: ov.Revenue.TodayKES - ov.Revenue.YesterdayKES,
		TodayNum: groupInt(ov.Revenue.TodayKES), Day: now.In(billing.EAT).Format("2006-01-02")}
	if b.Delta < 0 {
		b.Delta, b.DeltaDown = -b.Delta, true
	}
	m := md.M
	var days, months []chart.VBar
	for i, v := range m.Days {
		d := m.DayStart.AddDate(0, 0, i)
		days = append(days, chart.VBar{Label: d.Format("2 Jan"), Value: float64(v), Hint: d.Format("Mon 2 Jan") + ": " + kesText(v)})
	}
	for i, v := range m.Months {
		d := m.MonthStart.AddDate(0, i, 0)
		months = append(months, chart.VBar{Label: d.Format("Jan"), Value: float64(v), Hint: d.Format("January 2006") + ": " + kesText(v)})
	}
	b.RevDays = chart.RevenueBars(days, 7, "Revenue per day over the last 30 days, with the 7-day average")
	b.RevMonths = chart.RevenueBars(months, 0, "Revenue per month over the last 12 months")
	b.DaysFrom, b.MonthsFrom = m.DayStart.Format("2 Jan"), m.MonthStart.Format("Jan 2006")

	// revenue by plan, last 30 days: the three biggest plans and the rest together
	type kv struct {
		name string
		kes  int
	}
	var plans []kv
	total := 0
	for k, v := range m.ByPlan {
		plans = append(plans, kv{md.planName(k), v[0]})
		total += v[0]
	}
	sort.SliceStable(plans, func(i, j int) bool {
		if plans[i].kes != plans[j].kes {
			return plans[i].kes > plans[j].kes
		}
		return plans[i].name < plans[j].name
	})
	if len(plans) > 4 {
		rest := 0
		for _, p := range plans[3:] {
			rest += p.kes
		}
		plans = append(plans[:3], kv{"Other plans", rest})
	}
	if total > 0 {
		var parts []float64
		for i, p := range plans {
			b.Mix = append(b.Mix, ovMix{Name: p.name, KES: kesText(p.kes), Pct: int(math.Round(100 * float64(p.kes) / float64(total))), Tone: i + 1})
			parts = append(parts, float64(p.kes))
		}
		b.MixBar = chart.SplitBar(parts, "Revenue by plan over the last 30 days")
	}

	var ids []string
	for _, st := range sc.Sites {
		if sc.Has(st.ID) {
			ids = append(ids, st.ID)
		}
	}
	// throughput and latency: now, and today hour by hour
	var parts []metrics.NetSeries
	var live []metrics.NetNow
	for _, id := range ids {
		if col := s.mgr.Collector(id); col != nil {
			parts = append(parts, col.NetSeriesWANPing(metrics.PeriodToday, now))
			live = append(live, col.NetNow(now))
		}
	}
	if dn, up, _ := metrics.SumNetNow(live); !math.IsNaN(dn) {
		b.HasNow, b.DownNow, b.UpNow = true, mbpsText(dn/1e6), mbpsText(up/1e6)
	}
	tot := metrics.SumNet(parts, metrics.T5)
	hours := make([]int, len(tot.T))
	for i, t := range tot.T {
		hours[i] = t.In(billing.EAT).Hour()
		if t.In(billing.EAT).YearDay() != now.In(billing.EAT).YearDay() {
			hours[i] = -1
		}
	}
	if tot.HasWAN {
		b.Thr = chart.DayChart(chart.DayOpts{A: chart.HourMeans(hours, tot.Down), B: chart.HourMeans(hours, tot.Up), Unit: "Mbps",
			Label: "Throughput of all routers today, download and upload, by hour"})
	}
	if tot.HasPing {
		var sum float64
		var n int
		var spark []float64
		for _, v := range chart.HourMeans(hours, tot.LatencyMs) {
			if !math.IsNaN(v) {
				spark = append(spark, v)
			}
		}
		for _, v := range tot.LatencyMs {
			if !math.IsNaN(v) {
				sum += v
				n++
			}
		}
		if n > 0 {
			b.HasLatency, b.LatAvg = true, fmt.Sprintf("%.0f", sum/float64(n))
			b.LatSpark = chart.Spark(spark, 240, 54, "Average latency today, by hour")
		}
	}

	// availability today, hour by hour
	if s.hasOps() && len(ids) > 0 {
		rep := s.ops.Fleet.AvailabilityReport(ids, metrics.PeriodToday, now)
		if !math.IsNaN(rep.FleetOverall) {
			rh := make([]int, len(rep.T))
			for i, t := range rep.T {
				rh[i] = t.In(billing.EAT).Hour()
			}
			b.HasUptime, b.UptimePct = true, strings.TrimSuffix(fmt.Sprintf("%.1f", rep.FleetOverall), ".0")
			b.Strip = chart.HourStrip(chart.HourMeans(rh, rep.Fleet), "Routers up today, by hour")
		}
	}

	pct := 0.0
	if o.TotalAccts > 0 {
		pct = 100 * float64(o.Active) / float64(o.TotalAccts)
	}
	b.Ring = chart.Ring(pct, 96, fmt.Sprintf("%d of %d houses active", o.Active, o.TotalAccts))

	// the Today list: the latest payments and events, with the payment method where it is known
	type pk struct {
		acct string
		at   int64
		kes  int
	}
	method := map[pk]string{}
	for _, p := range md.Pays {
		method[pk{p.AccountID, p.PaidAt.Unix(), p.AmountKES}] = payMethodName(p.Method)
	}
	for _, f := range ov.Today {
		if len(b.Rows) >= 5 {
			break
		}
		at, _ := time.Parse(time.RFC3339, f.Time)
		hm := at.In(billing.EAT).Format("15:04")
		r := ovRow{}
		amt, rest := "", f.Text
		if mm := feedAmount.FindStringSubmatch(f.Text); mm != nil {
			amt, rest = mm[1], mm[2]
		}
		kes := 0
		fmt.Sscanf(strings.ReplaceAll(strings.TrimPrefix(amt, "KES "), ",", ""), "%d", &kes)
		how := method[pk{f.AccountID, at.Unix(), kes}]
		switch f.Kind {
		case "payment":
			r.Title, r.Amt, r.Pill, r.Href = strings.TrimPrefix(rest, " from "), amt, "matched", "/admin/payments"
			if a, ok := s.svc.GetAccount(f.AccountID); ok && a.Tenant != "" {
				r.Title += " · " + a.Tenant
			}
			if how == "" {
				how = "Payment"
			}
			r.Sub = how + " · " + hm
		case "unmatched":
			r.Title, r.Amt, r.Pill, r.Href = "Not matched to a house yet", amt, "unmatched", "/admin/payments?tab=unmatched"
			if how == "" {
				how = "Payment"
			}
			r.Sub = how + " · " + hm
		default:
			r.Title, r.Sub = upperFirst(f.Text), statusLabel(f.Kind)+" · "+hm // the message as written: statusLabel would turn "A-2" and "->" into spaces
			if f.AccountID != "" {
				r.Href = s.accountURL(f.AccountID)
			}
		}
		b.Rows = append(b.Rows, r)
	}
	return b
}

// upperFirst capitalises the first letter of a sentence and leaves the rest alone.
func upperFirst(s string) string {
	r, n := utf8.DecodeRuneInString(s)
	if n == 0 {
		return s
	}
	return string(unicode.ToUpper(r)) + s[n:]
}

// mbpsText writes a rate in Mbps with one decimal ("84.2"), or a whole number from 100 up.
func mbpsText(v float64) string {
	if v >= 100 {
		return fmt.Sprintf("%.0f", v)
	}
	return fmt.Sprintf("%.1f", v)
}
