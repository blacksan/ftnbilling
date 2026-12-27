package web_test

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"ispbill/internal/store"
)

// seedIdentONU stores a registered ONT that reports its own TR-069 serial (different from the label serial), its ACS
// row bound to it by serial, and a physical MAC.
func (a *app) seedIdentONU(t *testing.T) {
	t.Helper()
	now := time.Now()
	if err := a.st.Update(func(d *store.Data) error {
		d.Equipment["eqs1"] = store.Equipment{ID: "eqs1", Kind: store.KindONT, Serial: "LABELSN01", TR069Serial: "ZTEGTR069001", MAC: "AA:BB:CC:00:10:01",
			Status: store.EqInstalled, SiteID: a.site, CreatedAt: now, DeviceOUI: "0019C6", DeviceClass: "F670L", BoundBy: store.BoundExact, BoundAt: now}
		d.ONUs["os1"] = store.ONU{ID: "os1", Serial: "ZTEGTR069001", OUI: "0019C6", ProductClass: "F670L", Manufacturer: "ZTE", SiteID: a.site,
			EquipmentID: "eqs1", IdentState: store.IdentLinked, LastInform: now, FirstSeen: now}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

// The ONU register leads each row with the TR-069 serial and one muted MAC line (the DeviceID and the other serials are
// on the ONU's own page), and the identity state, reconciler class and bind provenance are shown.
func TestEquipmentONUListLeadsWithSerialIdentity(t *testing.T) {
	a := newONUApp(t)
	a.seedIdentONU(t)
	page := mainOf(a.adminGet(t, "/admin/equipment?tab=onu"))
	for _, want := range []string{`data-primary-serial><b>ZTEGTR069001</b>`, `data-physical-mac>MAC <span class="mono">`, "AA:BB:CC:00:10:01", `data-ident-class="linked"`, ">Linked<", `data-ident-state="linked"`, "since ", "matched by the exact serial"} {
		if !strings.Contains(page, want) {
			t.Errorf("ONU list lacks %q", want)
		}
	}
	for _, gone := range []string{"0019C6 / F670L / ZTEGTR069001", "LABELSN01", "stock-take"} {
		if strings.Contains(page, gone) {
			t.Errorf("ONU list still shows %q", gone)
		}
	}
	if strings.Contains(page, "<th>WAN MAC</th>") {
		t.Error("the MAC is still a column of its own")
	}
	if strings.Index(page, "ZTEGTR069001") > strings.Index(page, "AA:BB:CC:00:10:01") {
		t.Error("the MAC comes before the serial")
	}
}

// The item page names the DeviceID and the identity before the label serial and the MAC.
func TestEquipmentViewShowsDeviceID(t *testing.T) {
	a := newONUApp(t)
	a.seedIdentONU(t)
	page := mainOf(a.adminGet(t, "/admin/equipment/view?id=eqs1"))
	for _, want := range []string{"0019C6 / F670L / ZTEGTR069001", "Device ID", "Identity", `data-ident-class="linked"`, "matched by the exact serial", "Label serial", "LABELSN01", "GPON serial", "MAC (physical / stock-take)"} {
		if !strings.Contains(page, want) {
			t.Errorf("item page lacks %q", want)
		}
	}
}

// The TR-069 check-ins page shows the box's DeviceID, identity state, class and bind under its serial.
func TestONUCheckInsShowIdentity(t *testing.T) {
	a := newONUApp(t)
	a.seedIdentONU(t)
	page := mainOf(a.adminGet(t, "/admin/onus"))
	for _, want := range []string{"ZTEGTR069001", "0019C6 / F670L / ZTEGTR069001", `data-ident-class="linked"`, `data-ident-state="linked"`, "since ", "matched by the exact serial"} {
		if !strings.Contains(page, want) {
			t.Errorf("check-ins page lacks %q", want)
		}
	}
}

// Showing the identity changes nothing.
func TestIdentViewIsReadOnly(t *testing.T) {
	a := newONUApp(t)
	a.seedIdentONU(t)
	var before store.Equipment
	a.st.View(func(d *store.Data) { before = d.Equipment["eqs1"] })
	for _, p := range []string{"/admin/equipment?tab=onu", "/admin/equipment/view?id=eqs1", "/admin/onus"} {
		a.adminGet(t, p)
	}
	var after store.Equipment
	a.st.View(func(d *store.Data) { after = d.Equipment["eqs1"] })
	if !reflect.DeepEqual(before, after) {
		t.Fatalf("a read changed the item:\n%+v\n%+v", before, after)
	}
}
