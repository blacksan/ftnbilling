package web_test

import (
	"strings"
	"testing"
	"time"

	"ispbill/internal/billing"
	"ispbill/internal/billing/onutest"
	"ispbill/internal/store"
)

// The Overview shows the Money and Network groups only with data behind them, and the router page
// and the Uptime page carry the availability chart.
func TestOverviewChartGroupsAndAvailabilityPanels(t *testing.T) {
	r := newOpsRig(t)
	a := r.joined(t, "Alpha Court", "10.99.0.2", true)
	r.joined(t, "Beta Heights", "10.99.0.3", false)
	page := body(t, r.admin("GET", "/admin", nil))
	if strings.Contains(page, "<h2>Revenue per day</h2>") {
		t.Error("Money charts without any payment")
	}
	r.probe(3)
	acct, err := onutest.Account(r.svc, billing.AccountInput{SiteID: a.ID, Flat: "B4", MAC: "AA:BB:CC:00:00:44"})
	if err != nil {
		t.Fatal(err)
	}
	// Payment keys are M-Pesa receipt codes: upper case (the Postgres store enforces it).
	if err := r.st.Update(func(d *store.Data) error {
		d.Payments["TST1ABCDEF"] = store.Payment{Key: "TST1ABCDEF", SiteID: a.ID, Method: "mpesa-c2b", Status: store.PayApplied, AmountKES: 12500, AccountID: acct.ID, PaidAt: r.svc.Now().Add(-time.Minute), CreatedAt: r.svc.Now()}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	page = body(t, r.admin("GET", "/admin", nil))
	for _, want := range []string{`id="ov-money" data-ov="money"`, "<h2>Revenue per day</h2>", "<h2>Revenue per month</h2>", "<h2>Revenue by plan</h2>", "Revenue by payment method", "New subscribers per week",
		"12,500", `data-ov="network"`, "Routers up", ">% up<"} {
		if !strings.Contains(page, want) {
			t.Errorf("overview lacks %q", want)
		}
	}
	if !strings.Contains(page, "Today") || !strings.Contains(page, "What") {
		t.Error("the existing Overview content must stay")
	}
	view := body(t, r.admin("GET", "/admin/routers/view?id="+a.ID+"&up=today", nil))
	for _, want := range []string{`id="avail"`, "Availability", ">% up<", `aria-current="page">Today<`, "100.00%"} {
		if !strings.Contains(view, want) {
			t.Errorf("router page lacks %q", want)
		}
	}
	up := body(t, r.admin("GET", "/admin/performance?tab=uptime&site="+a.ID, nil))
	if !strings.Contains(up, `id="avail"`) || !strings.Contains(up, ">% up<") || strings.Contains(up, "up=today") {
		t.Error("uptime page needs the availability chart and only its own period control")
	}
}
