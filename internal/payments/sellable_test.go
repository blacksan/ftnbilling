package payments_test

import (
	"testing"

	"ispbill/internal/store"
)

// Paybill validation refuses an amount below the cheapest plan on sale at the account's building: the
// building's override price and hidden flag count, a disabled, deleted or KES 0 plan does not.
func TestC2BValidationCheapestIsTheCheapestPlanOnSaleHere(t *testing.T) {
	r := newRig(t)
	hour, day := r.pkg("1 Hour").ID, r.pkg("1 Day").ID
	set := func(f func(d *store.Data)) {
		t.Helper()
		if err := r.st.Update(func(d *store.Data) error { f(d); return nil }); err != nil {
			t.Fatal(err)
		}
	}
	accepts := func(amount string) bool {
		return r.mp.HandleC2BValidation(c2b("V"+amount, r.acct.Code, amount)).ResultCode == "0"
	}
	check := func(why, below, at string) {
		t.Helper()
		if accepts(below) {
			t.Errorf("%s: %s accepted", why, below)
		}
		if !accepts(at) {
			t.Errorf("%s: %s refused", why, at)
		}
	}
	check("shared prices", "9.00", "10.00")
	set(func(d *store.Data) {
		s := d.Sites[r.site]
		s.PkgOverrides = map[string]store.PkgOverride{hour: {PriceKES: 30}}
		d.Sites[r.site] = s
	})
	check("override price", "29.00", "30.00")
	set(func(d *store.Data) {
		s := d.Sites[r.site]
		s.PkgOverrides = map[string]store.PkgOverride{hour: {Hidden: true, PriceKES: 30}}
		d.Sites[r.site] = s
	})
	check("hidden here", "49.00", "50.00")
	set(func(d *store.Data) {
		p := d.Packages[day]
		p.Disabled = true
		d.Packages[day] = p
	})
	check("disabled", "249.00", "250.00")
	set(func(d *store.Data) {
		d.Packages["free"] = store.Package{ID: "free", Name: "Staff", Slug: "staff", DurationMin: 60, SpeedMbps: 5, PriceKES: 0, Sort: 1}
		d.Packages["gone"] = store.Package{ID: "gone", Name: "Old", Slug: "old", DurationMin: 60, SpeedMbps: 5, PriceKES: 5, Deleted: true, Disabled: true, Sort: 2}
		d.Packages["odd"] = store.Package{ID: "odd", Name: "Odd", Slug: "odd", DurationMin: 60, SpeedMbps: 5, PriceKES: 6, Deleted: true, Sort: 3} // deleted, never disabled (hand-edited data)
	})
	check("free, deleted", "249.00", "250.00")
}
