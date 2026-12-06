package web_test

import (
	"strings"
	"testing"
	"time"

	"ispbill/internal/store"
)

// The TR-069 page lists the ONUs that informed (serial, DeviceID, state), the unknown serials, and says so when the
// ACS is off. It changes nothing.
func TestTR069PageListsInformedAndUnknown(t *testing.T) {
	a := newONUApp(t)
	a.seedONU(t, "oidt1", "TRSERIAL0001", "", "AA:BB:CC:00:00:01")
	now := time.Now()
	if err := a.st.Update(func(d *store.Data) error {
		o := d.ONUs["oidt1"]
		o.OUI, o.IdentState = "0019C6", store.IdentContacted
		d.ONUs["oidt1"] = o
		d.ONUs["oidt2"] = store.ONU{ID: "oidt2", Serial: "TRWAITING002", SiteID: a.site, IdentState: store.IdentAuthorised, FirstSeen: now}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	seedUnknownONU(t, a.st, a.site, "TRSTRANGE099", "")
	var before int
	a.st.View(func(d *store.Data) { before = len(d.Equipment) + len(d.ONUs) })

	page := mainOf(a.adminGet(t, "/admin/tr069"))
	for _, want := range []string{"TRSERIAL0001", "0019C6 / F670L / TRSERIAL0001", `data-ident-state="contacted"`, "Contacted",
		"TRSTRANGE099", `data-n="informed">1<`, `data-n="unknown">1<`, `data-n="awaiting">1<`, "/admin/ident", "option 43", "10.99."} {
		if !strings.Contains(page, want) {
			t.Errorf("page lacks %q", want)
		}
	}
	if strings.Contains(page, "TRWAITING002") {
		t.Error("an ONU that never informed is listed as having contacted the ACS")
	}
	if !strings.Contains(navOf(a.adminGet(t, "/admin/tr069")), `href="/admin/tr069"`) {
		t.Error("no TR-069 item in the sidebar")
	}
	var after int
	a.st.View(func(d *store.Data) { after = len(d.Equipment) + len(d.ONUs) })
	if before != after {
		t.Fatal("the page changed the store")
	}
}

// With ONU management off there is no ACS: the page says so and lists nothing.
func TestTR069PageWhenACSIsOff(t *testing.T) {
	a := newApp(t, false)
	page := mainOf(a.adminGet(t, "/admin/tr069"))
	if !strings.Contains(page, "ACS not configured") || !strings.Contains(page, `data-acs-state="off"`) {
		t.Errorf("no off notice: %s", page)
	}
}
