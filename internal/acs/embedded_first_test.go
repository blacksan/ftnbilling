package acs

import (
	"strings"
	"testing"

	"ispbill/internal/store"
)

// The bench, 27 Dec 2026: with "registered ONUs only" a V-SOL ONU of the inventory (GPON SN VSOL060313) informed under its
// other serial (prefix + label MAC) and was listed as unknown, so the owner had to link every ONU by hand.
func TestFirstContactUnderTheEmbeddedMACSerial(t *testing.T) {
	const ip, reported = "10.6.3.20", "1234502000A060313" // 02:00:0A:06:03:13; the box calls from ...:14
	newBox := func(t *testing.T, f *fixture) *cpe {
		c := newZTE(t, f, reported, ip)
		c.OUI = "02000A"
		return c
	}
	t.Run("registered and called from its own MAC", func(t *testing.T) {
		f := newFixture(t)
		f.strict(true)
		f.inventory("V2605X", "VSOL00060313", nearMAC20, "a1")
		c := newBox(t, f)
		setupLinked(t, c)
		if o := f.onuBySerial(reported); o.ID == "" || o.AccountID != "a1" || o.EquipmentID == "" {
			t.Fatalf("not taken as the house's ONU: %+v", o)
		}
		if l := f.svc.UnknownONUs(""); len(l) != 0 || f.alertCount() != 0 {
			t.Fatalf("listed as unknown: %+v %v", l, f.alerts)
		}
	})
	for name, set := range map[string]func(*fixture){
		"the address is another box's": func(f *fixture) { f.setLease(ip, farMAC20) },
		"the item has a TR-069 serial already": func(f *fixture) {
			_ = f.st.Update(func(d *store.Data) error {
				for id, e := range d.Equipment {
					if e.GPONSerial == "VSOL00060313" {
						e.TR069Serial = "ANOTHER1"
						d.Equipment[id] = e
					}
				}
				return nil
			})
		},
		"the item has a box in service": func(f *fixture) {
			_ = f.st.Update(func(d *store.Data) error {
				d.ONUs["old"] = store.ONU{ID: "old", Serial: "VSOL00060313", OUI: "02000A", SiteID: "s1"}
				return nil
			})
		},
		"the item is retired": func(f *fixture) {
			_ = f.st.Update(func(d *store.Data) error {
				for id, e := range d.Equipment {
					if e.GPONSerial == "VSOL00060313" {
						e.Status, e.AccountID = store.EqRetired, ""
						d.Equipment[id] = e
					}
				}
				return nil
			})
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			f.strict(true)
			f.inventory("V2605X", "VSOL00060313", nearMAC20, "a1")
			c := newBox(t, f)
			set(f)
			_ = c.session("0 BOOTSTRAP")
			n := 0
			if strings.Contains(name, "in service") {
				n = 1
			}
			if f.onuCount() != n || len(f.svc.UnknownONUs("")) != 1 || c.setCount() != 0 {
				t.Fatalf("taken as registered: %d devices, unknown %+v", f.onuCount(), f.svc.UnknownONUs(""))
			}
		})
	}
	t.Run("the router is at its limit", func(t *testing.T) {
		f := newFixture(t)
		f.strict(true)
		f.svc.cfg.ACSMaxPerRouter = 0
		f.inventory("V2605X", "VSOL00060313", nearMAC20, "a1")
		_ = newBox(t, f).session("0 BOOTSTRAP")
		f.st.View(func(d *store.Data) {
			for _, e := range d.Equipment {
				if e.TR069Serial != "" {
					t.Errorf("the item was changed: %+v", e)
				}
			}
		})
	})
}
