package billing

import (
	"math"
	"time"

	"ispbill/internal/store"
)

// Revenue figures. Every money total the admin pages, the API and the charts show is computed here, by
// one rule: a payment counts when CountsAsRevenue says so and it is not dated more than FutureSlack
// after now (a callback with a wrong clock, or a mistyped manual payment, is left out until its time
// comes instead of inflating today or this month). Days are EAT days and months EAT calendar months.

// FutureSlack is how far past now a payment may be dated and still count.
const FutureSlack = time.Hour

// CountsAsRevenueAt is CountsAsRevenue as of now: a payment dated more than FutureSlack ahead does not count.
func CountsAsRevenueAt(p store.Payment, now time.Time) bool {
	return CountsAsRevenue(p) && !p.PaidAt.After(now.Add(FutureSlack))
}

// Revenue is the money of one scope as of a moment.
type Revenue struct {
	TodayKES, YesterdayKES int
	WeekKES                int // the last 7 EAT days, today included
	MonthKES, LastMonthKES int // this and the last calendar month
	MonthMpesaKES          int // the part of MonthKES paid through M-Pesa
	Spark7d                [7]int
	Months                 [12]MonthRevenue // this month first
}

// revenueClock holds the EAT boundaries of one moment.
type revenueClock struct {
	now, today, month time.Time
}

func newRevenueClock(now time.Time) revenueClock {
	ne := now.In(EAT)
	return revenueClock{now: now, today: time.Date(ne.Year(), ne.Month(), ne.Day(), 0, 0, 0, 0, EAT), month: time.Date(ne.Year(), ne.Month(), 1, 0, 0, 0, 0, EAT)}
}

func newRevenue(c revenueClock) Revenue {
	var r Revenue
	for i := range r.Months {
		r.Months[i].Month = c.month.AddDate(0, -i, 0).Format("2006-01")
	}
	return r
}

// daysAgo is how many EAT days before today t falls (0 = today, -1 = tomorrow).
func (c revenueClock) daysAgo(t time.Time) int {
	return int(math.Round(c.today.Sub(dayStartEAT(t)).Hours() / 24))
}

// monthsAgo is how many calendar months before this one t falls (0 = this month).
func (c revenueClock) monthsAgo(t time.Time) int {
	e := t.In(EAT)
	return (c.month.Year()-e.Year())*12 + int(c.month.Month()) - int(e.Month())
}

func dayStartEAT(t time.Time) time.Time {
	e := t.In(EAT)
	return time.Date(e.Year(), e.Month(), e.Day(), 0, 0, 0, 0, EAT)
}

func (c revenueClock) add(r *Revenue, p store.Payment) {
	if !CountsAsRevenueAt(p, c.now) {
		return
	}
	if d := c.daysAgo(p.PaidAt); d >= 0 && d < 7 {
		r.Spark7d[6-d] += p.AmountKES
		r.WeekKES += p.AmountKES
		switch d {
		case 0:
			r.TodayKES += p.AmountKES
		case 1:
			r.YesterdayKES += p.AmountKES
		}
	}
	if m := c.monthsAgo(p.PaidAt); m >= 0 && m < len(r.Months) {
		r.Months[m].Payments++
		r.Months[m].KES += p.AmountKES
		switch m {
		case 0:
			r.MonthKES += p.AmountKES
			if MethodMatches("mpesa", p.Method) {
				r.MonthMpesaKES += p.AmountKES
			}
		case 1:
			r.LastMonthKES += p.AmountKES
		}
	}
}

// RevenueSummary is the revenue of the payments whose router in accepts, as of now. Call it inside a
// store View.
func RevenueSummary(d *store.Data, in func(siteID string) bool, now time.Time) Revenue {
	c := newRevenueClock(now)
	r := newRevenue(c)
	for _, p := range d.Payments {
		if in(p.SiteID) {
			c.add(&r, p)
		}
	}
	return r
}

// RevenueBySite is RevenueSummary for every router at once, by router id.
func RevenueBySite(d *store.Data, now time.Time) map[string]Revenue {
	c := newRevenueClock(now)
	out := map[string]Revenue{}
	for _, p := range d.Payments {
		if !CountsAsRevenueAt(p, now) {
			continue
		}
		r, ok := out[p.SiteID]
		if !ok {
			r = newRevenue(c)
		}
		c.add(&r, p)
		out[p.SiteID] = r
	}
	return out
}

// Money is what the Overview's Money charts show: revenue per EAT day and per calendar month,
// revenue by plan and by method over the last 30 days, and new houses per week.
type Money struct {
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

// MoneySeries builds the Money of pays and accts (already scoped) as of now.
func MoneySeries(pays []store.Payment, accts []store.Account, now time.Time) Money {
	var m Money
	c := newRevenueClock(now)
	m.DayStart = c.today.AddDate(0, 0, -29)
	m.MonthStart = c.month.AddDate(0, -11, 0)
	m.ByPlan, m.ByMethod = map[string][2]int{}, map[string][2]int{}
	for _, p := range pays {
		if !CountsAsRevenueAt(p, now) {
			continue
		}
		if d := c.daysAgo(p.PaidAt); d >= 0 && d < 30 {
			m.Days[29-d] += p.AmountKES
			m.AnyRevenue = true
			bp := m.ByPlan[p.PackageID]
			m.ByPlan[p.PackageID] = [2]int{bp[0] + p.AmountKES, bp[1] + 1}
			bm := m.ByMethod[p.Method]
			m.ByMethod[p.Method] = [2]int{bm[0] + p.AmountKES, bm[1] + 1}
		}
		if i := c.monthsAgo(p.PaidAt); i >= 0 && i < 12 {
			m.Months[11-i] += p.AmountKES
			m.AnyRevenue = true
		}
	}
	wd := (int(c.today.Weekday()) + 6) % 7 // days since Monday
	thisWeek := c.today.AddDate(0, 0, -wd)
	m.WeekStart = thisWeek.AddDate(0, 0, -7*11)
	for _, a := range accts {
		if a.CreatedAt.IsZero() || a.CreatedAt.After(now) {
			continue
		}
		d := dayStartEAT(a.CreatedAt)
		if i := int(math.Floor(d.Sub(m.WeekStart).Hours() / (24 * 7))); i >= 0 && i < 12 {
			m.Weeks[i]++
			m.AnyNew = true
		}
	}
	return m
}
