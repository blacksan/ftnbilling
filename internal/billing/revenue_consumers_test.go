package billing

import (
	"strings"
	"testing"
	"time"

	"ispbill/internal/store"
)

// revenueFixture stores payments around EAT midnight on the 1st of a month, with the clock at now, and
// returns building B's id. Payments are on building A unless named.
func revenueFixture(t *testing.T, e *env, now time.Time, extra ...store.Payment) string {
	t.Helper()
	e.now = now
	siteB, _ := e.addSite(t, "Block B")
	eat := func(m time.Month, d, h, min, s int) time.Time { return time.Date(2026, m, d, h, min, s, 0, EAT) }
	pay := func(key, site, acct string, kes int, at time.Time, method, status string) store.Payment {
		return store.Payment{Key: key, SiteID: site, AccountID: acct, Method: method, Status: status, AmountKES: kes, PaidAt: at, CreatedAt: at}
	}
	pays := []store.Payment{
		pay("R1", e.site, "ra", 100, eat(11, 30, 23, 59, 59), "mpesa-c2b", store.PayApplied), // last second of yesterday and of last month
		pay("R2", e.site, "ra", 200, eat(12, 1, 0, 0, 0), "mpesa-stk", store.PayApplied),     // first second of today and of this month
		pay("R3", e.site, "ra", 400, eat(12, 1, 0, 20, 0), "cash", store.PayApplied),
		pay("R4", e.site, "ra", 800, eat(11, 25, 0, 0, 0), "mpesa-c2b", store.PayApplied),    // 6 days back: first spark day, in the week
		pay("R5", e.site, "ra", 1600, eat(11, 24, 23, 59, 0), "mpesa-c2b", store.PayApplied), // 7 days back: out of the week
		pay("R6", e.site, "ra", 3200, eat(10, 31, 23, 0, 0), "mpesa-c2b", store.PayApplied),  // two months back
		pay("R7", e.site, "ra", 5000, eat(12, 1, 0, 10, 0), "voucher", store.PayApplied),     // not revenue
		pay("R8", e.site, "", 7000, eat(12, 1, 0, 10, 0), "mpesa-c2b", store.PayUnmatched),   // not revenue
		pay("R9", siteB, "rb", 10000, eat(12, 1, 0, 5, 0), "mpesa-c2b", store.PayApplied),    // building B
	}
	if err := e.st.Update(func(d *store.Data) error {
		d.Accounts["ra"] = store.Account{ID: "ra", SiteID: e.site, Code: "RA", Flat: "Flat A", CreatedAt: now.AddDate(0, -3, 0)}
		d.Accounts["rb"] = store.Account{ID: "rb", SiteID: siteB, Code: "RB", Flat: "Flat B", CreatedAt: now.AddDate(0, -3, 0)}
		for _, p := range append(pays, extra...) {
			d.Payments[p.Key] = p
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return siteB
}

// Every money figure of the billing package counts by EAT day and calendar month: at 00:30 EAT on
// 1 Dec (21:30 UTC on 30 Nov) a payment at 23:59:59 EAT is yesterday and last month, one at 00:00:00 today.
func TestRevenueFiguresAtEATMidnight(t *testing.T) {
	e := newEnv(t)
	siteB := revenueFixture(t, e, time.Date(2026, 12, 1, 0, 30, 0, 0, EAT).UTC())
	r := e.svc.Overview(OverviewInput{SiteID: e.site}).Revenue
	if r.TodayKES != 600 || r.YesterdayKES != 100 || r.MonthKES != 600 || !equalInts(r.Spark7d, []int{800, 0, 0, 0, 0, 100, 600}) {
		t.Errorf("overview A: %+v", r)
	}
	all := e.svc.Overview(OverviewInput{}).Revenue
	if all.TodayKES != 10600 || all.MonthKES != 10600 {
		t.Errorf("overview all: %+v", all)
	}
	if f := e.svc.LiveFacts(e.site); f.TodayKES != 600 || f.MonthKES != 600 {
		t.Errorf("live facts A: today %d month %d", f.TodayKES, f.MonthKES)
	}
	if f := e.svc.LiveFacts(siteB); f.TodayKES != 10000 || f.MonthKES != 10000 {
		t.Errorf("live facts B: today %d month %d", f.TodayKES, f.MonthKES)
	}
	b, ok := e.svc.Building(e.site)
	if !ok || b.ThisMonth != 600 || b.LastMonth != 2500 || b.Months[0] != (MonthRevenue{"2026-12", 2, 600}) ||
		b.Months[1] != (MonthRevenue{"2026-11", 3, 2500}) || b.Months[2] != (MonthRevenue{"2026-10", 1, 3200}) {
		t.Errorf("building A: %+v", b.Months[:3])
	}
}

// A payment dated more than FutureSlack after now counts in no figure; one exactly at the limit counts.
// This was the rule of the Overview's "today" and the Money charts only; it now holds everywhere.
func TestFutureDatedPaymentsCountNowhere(t *testing.T) {
	e := newEnv(t)
	now := time.Date(2026, 12, 1, 0, 30, 0, 0, EAT)
	pay := func(key string, kes int, at time.Time) store.Payment {
		return store.Payment{Key: key, SiteID: e.site, AccountID: "ra", Method: "mpesa-c2b", Status: store.PayApplied, AmountKES: kes, PaidAt: at, CreatedAt: now}
	}
	siteB := revenueFixture(t, e, now.UTC(),
		pay("F1", 50, now.Add(FutureSlack)),                        // at the limit: today
		pay("F2", 90000, now.Add(FutureSlack+time.Second)),         // beyond: nowhere
		pay("F3", 90000, time.Date(2026, 12, 20, 9, 0, 0, 0, EAT)), // later this month: nowhere
	)
	ov := e.svc.Overview(OverviewInput{SiteID: e.site})
	payments := 0
	for _, it := range ov.Today {
		if it.Kind == "payment" {
			payments++
			if strings.Contains(it.Text, "90,000") {
				t.Errorf("today's feed lists a future-dated payment: %+v", it)
			}
		}
	}
	if payments != 3 { // R2, R3 and F1 (at the limit)
		t.Errorf("today's feed: %d payments, %+v", payments, ov.Today)
	}
	r := ov.Revenue
	if r.TodayKES != 650 || r.MonthKES != 650 || !equalInts(r.Spark7d, []int{800, 0, 0, 0, 0, 100, 650}) {
		t.Errorf("overview: %+v", r)
	}
	if f := e.svc.LiveFacts(e.site); f.TodayKES != 650 || f.MonthKES != 650 {
		t.Errorf("live facts: today %d month %d", f.TodayKES, f.MonthKES)
	}
	if b, _ := e.svc.Building(e.site); b.ThisMonth != 650 || b.Months[0].Payments != 3 {
		t.Errorf("building: %+v", b.Months[0])
	}
	var sum Revenue
	var by map[string]Revenue
	var pays []store.Payment
	e.st.View(func(d *store.Data) {
		sum = RevenueSummary(d, func(string) bool { return true }, now)
		by = RevenueBySite(d, now)
		for _, p := range d.Payments {
			pays = append(pays, p)
		}
	})
	if sum.TodayKES != 10650 || sum.WeekKES != 11550 || sum.MonthKES != 10650 || sum.LastMonthKES != 2500 || sum.MonthMpesaKES != 10250 {
		t.Errorf("summary: %+v", sum)
	}
	if by[e.site].TodayKES != 650 || by[siteB].TodayKES != 10000 || by[siteB].MonthKES != 10000 {
		t.Errorf("by site: %+v", by)
	}
	if m := MoneySeries(pays, nil, now); m.Days[29] != 10650 || m.Months[11] != 10650 {
		t.Errorf("money series: today %d, month %d", m.Days[29], m.Months[11])
	}
}

// Within the slack, a payment dated after midnight while it is still yesterday in EAT belongs to
// tomorrow: it is in neither today nor (on the last day of a month) this month.
func TestPaymentDatedJustPastMidnightIsNotToday(t *testing.T) {
	now := time.Date(2026, 11, 30, 23, 30, 0, 0, EAT)
	d := &store.Data{Payments: map[string]store.Payment{
		"A": {Key: "A", SiteID: "s", Method: "mpesa-c2b", Status: store.PayApplied, AmountKES: 70, PaidAt: time.Date(2026, 12, 1, 0, 10, 0, 0, EAT)},
		"B": {Key: "B", SiteID: "s", Method: "mpesa-c2b", Status: store.PayApplied, AmountKES: 30, PaidAt: time.Date(2026, 11, 30, 0, 0, 0, 0, EAT)},
	}}
	r := RevenueSummary(d, func(string) bool { return true }, now)
	if r.TodayKES != 30 || r.MonthKES != 30 || r.WeekKES != 30 || r.Months[0] != (MonthRevenue{"2026-11", 1, 30}) {
		t.Errorf("%+v", r)
	}
}

// The Overview's "Today" feed lists today's EAT day only: at 23:30 EAT a payment dated 00:10 tomorrow
// (within the hour of slack) is counted tomorrow by the tiles, so it is not listed today either.
func TestTodayFeedStopsAtMidnight(t *testing.T) {
	e := newEnv(t)
	e.now = time.Date(2026, 11, 30, 23, 30, 0, 0, EAT)
	if err := e.st.Update(func(d *store.Data) error {
		d.Accounts["ra"] = store.Account{ID: "ra", SiteID: e.site, Code: "RA", Flat: "Flat A", CreatedAt: e.now.AddDate(0, -1, 0)}
		for _, p := range []store.Payment{
			{Key: "T1", SiteID: e.site, AccountID: "ra", Method: "mpesa-c2b", Status: store.PayApplied, AmountKES: 70, PaidAt: time.Date(2026, 12, 1, 0, 10, 0, 0, EAT)},
			{Key: "T2", SiteID: e.site, AccountID: "ra", Method: "mpesa-c2b", Status: store.PayApplied, AmountKES: 30, PaidAt: time.Date(2026, 11, 30, 23, 0, 0, 0, EAT)},
		} {
			p.CreatedAt = e.now
			d.Payments[p.Key] = p
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	o := e.svc.Overview(OverviewInput{})
	var texts []string
	for _, it := range o.Today {
		if it.Kind == "payment" {
			texts = append(texts, it.Text)
		}
	}
	if len(texts) != 1 || !strings.Contains(texts[0], "KES 30") || o.Revenue.TodayKES != 30 {
		t.Errorf("feed %v, today %d", texts, o.Revenue.TodayKES)
	}
}
