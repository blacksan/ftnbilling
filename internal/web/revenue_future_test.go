package web_test

import (
	"strings"
	"testing"
	"time"

	"ispbill/internal/store"
)

// A payment dated more than an hour ahead (a callback with a wrong clock, a mistyped manual payment)
// counts in no money figure: not the API dashboard, not the API overview, not the payments page.
// One paid now counts everywhere.
func TestFutureDatedPaymentCountsNowhere(t *testing.T) {
	r := newAPIRig(t)
	a := r.acct(t, r.A, "Flat 1", "AA:BB:CC:DD:EE:01")
	now := time.Now()
	if err := r.st.Update(func(d *store.Data) error {
		for _, p := range []store.Payment{
			{Key: "NOW0000001", SiteID: r.A.ID, AccountID: a.ID, Method: "mpesa-c2b", Status: store.PayApplied, AmountKES: 1234, PaidAt: now, CreatedAt: now},
			{Key: "LATER00001", SiteID: r.A.ID, AccountID: a.ID, Method: "mpesa-c2b", Status: store.PayApplied, AmountKES: 98765, PaidAt: now.Add(3 * time.Hour), CreatedAt: now},
		} {
			d.Payments[p.Key] = p
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{"", "?site=" + r.A.ID} {
		rev := r.call(r.view.Access, "GET", "/dashboard"+q, nil, nil).JSON(t)["revenue"].(map[string]any)
		if rev["today_kes"] != float64(1234) || rev["month_kes"] != float64(1234) || rev["last_month_kes"] != float64(0) {
			t.Errorf("dashboard%s: %v", q, rev)
		}
		ov := r.call(r.view.Access, "GET", "/overview"+q, nil, nil).JSON(t)["revenue"].(map[string]any)
		if ov["today_kes"] != float64(1234) || ov["month_kes"] != float64(1234) {
			t.Errorf("overview%s: %v", q, ov)
		}
	}
	// The tiles (today, 7 days, month). The ledger below still lists the row, and its "money received
	// in this view" totals the rows it lists.
	html := r.adminGet(t, "/admin/payments")
	i := strings.Index(html, `<div class="stats">`)
	j := strings.Index(html[max(i, 0):], "Showing ")
	if i < 0 || j < 0 {
		t.Fatal("payments page layout changed: no stats before the ledger")
	}
	if tiles := html[i : i+j]; strings.Count(tiles, "KES 1,234") != 3 || strings.Contains(tiles, "99,999") {
		t.Errorf("payments page tiles: %s", tiles)
	}
}
