package web_test

import (
	"net/url"
	"strings"
	"testing"

	"ispbill/internal/store"
)

// The pay page and the home page offer the plans on sale: the building's override price and hidden flag
// count on the pay page (the home page shows the shared list), disabled and deleted plans are left out,
// and so is a KES 0 plan, which nobody can pay for with M-Pesa.
func TestPlansOnSaleOnThePayAndHomePages(t *testing.T) {
	c := newCaptive(t, true)
	hour, day, week := c.pkg("1 Hour"), c.pkg("1 Day"), c.pkg("1 Week")
	if err := c.st.Update(func(d *store.Data) error {
		s := d.Sites[c.site.ID]
		s.PkgOverrides = map[string]store.PkgOverride{hour: {PriceKES: 30}, day: {Hidden: true}}
		d.Sites[c.site.ID] = s
		w := d.Packages[week]
		w.Disabled = true
		d.Packages[week] = w
		d.Packages["free"] = store.Package{ID: "free", Name: "Staff pass", Slug: "staff", DurationMin: 60, SpeedMbps: 5, Sort: 1}
		d.Packages["gone"] = store.Package{ID: "gone", Name: "Old pass", Slug: "old", DurationMin: 60, SpeedMbps: 5, PriceKES: 7, Deleted: true, Disabled: true, Sort: 2}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	_, html, _ := c.pay(t, "/pay/find", url.Values{"code": {c.acct.Code}})
	offered := func(id string) bool { return strings.Contains(html, `name="package" value="`+id+`"`) }
	if !offered(hour) || !strings.Contains(html, "KES 30") {
		t.Errorf("1 Hour at this building's price KES 30 expected")
	}
	for id, why := range map[string]string{day: "hidden here", week: "disabled", "gone": "deleted", "free": "KES 0"} {
		if offered(id) {
			t.Errorf("pay page offers a plan that is %s", why)
		}
	}
	// A plan with no shared price but a price at this router ("Router pass") is on sale here, so the pay
	// page offers it; the home page shows the shared price list, where it has no price, and leaves it out.
	if err := c.st.Update(func(d *store.Data) error {
		d.Packages["site"] = store.Package{ID: "site", Name: "Router pass", Slug: "router-pass", DurationMin: 120, SpeedMbps: 5, Sort: 3}
		s := d.Sites[c.site.ID]
		s.PkgOverrides["site"] = store.PkgOverride{PriceKES: 35}
		d.Sites[c.site.ID] = s
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	_, html, _ = c.pay(t, "/pay/find", url.Values{"code": {c.acct.Code}})
	if !offered("site") || !strings.Contains(html, "KES 35") {
		t.Error("pay page lacks the plan priced at this router")
	}
	_, home := c.get(t, "/", "isp.ftw.co.ke", "192.0.2.9")
	for name, want := range map[string]bool{">1 Hour<": true, ">1 Day<": true, ">1 Week<": false, ">Old pass<": false, ">Staff pass<": false, ">Router pass<": false} {
		if strings.Contains(home, name) != want {
			t.Errorf("home page lists %s: %v, want %v", name, !want, want)
		}
	}
}
