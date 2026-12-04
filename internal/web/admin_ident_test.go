package web_test

import (
	"strings"
	"testing"
	"time"

	"ispbill/internal/store"
)

// The serial-identity panel lists every class as a section with the serial and what each channel says, and it
// changes nothing.
func TestIdentPanelShowsClassesAndEvidence(t *testing.T) {
	a := newONUApp(t)
	now := time.Now()
	if err := a.st.Update(func(d *store.Data) error {
		d.Equipment["eqid1"] = store.Equipment{ID: "eqid1", Kind: store.KindONT, Serial: "IDENTWAIT01", Status: store.EqInstalled, SiteID: a.site, CreatedAt: now}
		d.Equipment["eqid2"] = store.Equipment{ID: "eqid2", Kind: store.KindONT, Serial: "IDENTGOOD02", Status: store.EqInstalled, SiteID: a.site, CreatedAt: now,
			DeviceOUI: "0019C6", DeviceClass: "F670L", BoundBy: store.BoundExact, BoundAt: now}
		d.ONUs["oid2"] = store.ONU{ID: "oid2", Serial: "IDENTGOOD02", OUI: "0019C6", ProductClass: "F670L", SiteID: a.site, EquipmentID: "eqid2",
			IdentState: store.IdentLinked, LastInform: now, FirstSeen: now}
		d.ONUs["oid3"] = store.ONU{ID: "oid3", Serial: "IDENTSTRANGE03", SiteID: a.site, IdentState: store.IdentContacted, LastInform: now, FirstSeen: now, MgmtIP: "10.6.5.77"}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	var before int
	a.st.View(func(d *store.Data) { before = len(d.Equipment) + len(d.ONUs) })

	page := mainOf(a.adminGet(t, "/admin/ident"))
	for _, want := range []string{"Serial mismatch", "Placement mismatch", "Contacted, not in inventory", "Authorised, not contacted", "Linked",
		"IDENTWAIT01", "IDENTGOOD02", "IDENTSTRANGE03", "never heard", "10.6.5.77", "inventory, ACS and placement agree"} {
		if !strings.Contains(page, want) {
			t.Errorf("panel lacks %q", want)
		}
	}
	var after int
	a.st.View(func(d *store.Data) { after = len(d.Equipment) + len(d.ONUs) })
	if before != after {
		t.Fatal("the panel changed the store")
	}
}
