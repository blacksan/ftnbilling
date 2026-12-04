package web_test

import (
	"testing"
	"time"

	"ispbill/internal/store"
)

func asMap(t *testing.T, v any) map[string]any {
	t.Helper()
	m, ok := v.(map[string]any)
	if !ok {
		t.Fatalf("not an object: %#v", v)
	}
	return m
}

// Every ONU of the API carries its serial-first identity next to the fields it had: the register item, the ACS ONU list
// and the equipment tree. The MAC fields stay.
func TestAPIONUSerialIdentityFields(t *testing.T) {
	forceACS = true
	t.Cleanup(func() { forceACS = false })
	r := newAPIRig(t)
	now := time.Now()
	if err := r.st.Update(func(d *store.Data) error {
		s := d.Sites[r.A.ID]
		s.ONUMgmtN = 4
		d.Sites[r.A.ID] = s
		d.Equipment["eqa1"] = store.Equipment{ID: "eqa1", Kind: store.KindONT, Serial: "LABELA1", TR069Serial: "ZTEGAPI001", MAC: "AA:BB:CC:00:20:01",
			Status: store.EqInstalled, SiteID: r.A.ID, CreatedAt: now, DeviceOUI: "0019C6", DeviceClass: "F670L", BoundBy: store.BoundExact, BoundAt: now}
		d.ONUs["oa1"] = store.ONU{ID: "oa1", Serial: "ZTEGAPI001", OUI: "0019C6", ProductClass: "F670L", Manufacturer: "ZTE", Root: store.RootTR098, SiteID: r.A.ID,
			MgmtIP: "10.6.4.9", MACs: []string{"AA:BB:CC:00:20:01"}, EquipmentID: "eqa1", IdentState: store.IdentLinked, LastInform: now, FirstSeen: now}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	// the register
	list := r.call(r.view.Access, "GET", "/equipment?kind=ont", nil, nil)
	if list.Status != 200 {
		t.Fatalf("%d %s", list.Status, list.Raw)
	}
	var item map[string]any
	for _, x := range list.JSON(t)["items"].([]any) {
		if m := asMap(t, x); str(m, "id") == "eqa1" {
			item = m
		}
	}
	if item == nil {
		t.Fatalf("item missing: %s", list.Raw)
	}
	for k, want := range map[string]string{"primary_serial": "ZTEGAPI001", "device_id": "0019C6 / F670L / ZTEGAPI001", "device_oui": "0019C6", "device_class": "F670L",
		"ident_state": "linked", "ident_class": "linked", "ident_class_title": "Linked", "bound_by": "exact", "mac": "AA:BB:CC:00:20:01", "serial": "LABELA1"} {
		if got := str(item, k); got != want {
			t.Errorf("register %s = %q, want %q", k, got, want)
		}
	}
	if str(item, "bound_at") == "" {
		t.Error("register bound_at missing")
	}

	// the ACS ONU list
	onus := r.call(r.view.Access, "GET", "/onus", nil, nil)
	if onus.Status != 200 {
		t.Fatalf("%d %s", onus.Status, onus.Raw)
	}
	var onu map[string]any
	for _, x := range onus.JSON(t)["items"].([]any) {
		if m := asMap(t, x); str(m, "id") == "oa1" {
			onu = m
		}
	}
	if onu == nil {
		t.Fatalf("ONU missing: %s", onus.Raw)
	}
	for k, want := range map[string]string{"primary_serial": "ZTEGAPI001", "serial": "ZTEGAPI001", "device_id": "0019C6 / F670L / ZTEGAPI001", "device_oui": "0019C6",
		"device_class": "F670L", "ident_state": "linked", "ident_class": "linked", "bound_by": "exact"} {
		if got := str(onu, k); got != want {
			t.Errorf("onu %s = %q, want %q", k, got, want)
		}
	}
	if str(onu, "bound_at") == "" {
		t.Error("onu bound_at missing")
	}
	if macs, _ := onu["macs"].([]any); len(macs) != 1 {
		t.Errorf("onu macs dropped: %v", onu["macs"])
	}

	// an ONU the register does not know: no bind, class unknown, serial still primary
	r.st.Update(func(d *store.Data) error {
		d.ONUs["oa2"] = store.ONU{ID: "oa2", Serial: "STRANGE002", OUI: "00AABB", ProductClass: "X1", SiteID: r.A.ID, MgmtIP: "10.6.4.10", LastInform: now, FirstSeen: now}
		return nil
	})
	for _, x := range r.call(r.view.Access, "GET", "/onus", nil, nil).JSON(t)["items"].([]any) {
		if m := asMap(t, x); str(m, "id") == "oa2" {
			if str(m, "primary_serial") != "STRANGE002" || str(m, "ident_class") != "unknown" || str(m, "bound_by") != "" || m["bound_at"] != nil {
				t.Errorf("unknown ONU identity: %v", m)
			}
		}
	}

	// the equipment tree (an unplaced ONU is in unplaced_onus)
	tree := r.call(r.view.Access, "GET", "/equipment/tree", nil, nil).JSON(t)
	found := false
	for _, x := range tree["unplaced_onus"].([]any) {
		if m := asMap(t, x); str(m, "id") == "eqa1" {
			found = true
			if str(m, "primary_serial") != "ZTEGAPI001" || str(m, "device_id") != "0019C6 / F670L / ZTEGAPI001" || str(m, "ident_class") != "linked" ||
				str(m, "bound_by") != "exact" || str(m, "mac") != "AA:BB:CC:00:20:01" {
				t.Errorf("tree ONU identity: %v", m)
			}
		}
	}
	if !found {
		t.Errorf("ONU not in the tree: %v", tree["unplaced_onus"])
	}
}
