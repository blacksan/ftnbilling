package web_test

import (
	"strings"
	"testing"
	"time"

	"ispbill/internal/store"
)

// A V-SOL ONU as the New devices list sees it: label MAC ...0F (in its DHCP host-name), WAN ...10, TR-069 mgmt ...11.
const (
	vsolLabel = "68:22:9F:12:7E:0F"
	vsolWAN   = "68:22:9F:12:7E:10"
	vsolMgmt  = "68:22:9F:12:7E:11"
)

func seedUnknownONU(t *testing.T, st *store.Store, siteID, serial, leaseMAC string) {
	t.Helper()
	now := time.Now()
	if err := st.Update(func(d *store.Data) error {
		d.Settings["acs.unknown"] = store.Setting{Key: "acs.unknown", UpdatedAt: now, Value: `[{"serial":"` + serial + `","oui":"00E0DF","model":"VSOL V414","site_id":"` + siteID + `","ip":"10.6.5.9","lease_mac":"` + leaseMAC + `","first_seen":"` + now.Format(time.RFC3339) + `","last_seen":"` + now.Format(time.RFC3339) + `","count":3}]`}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func hostName(t *testing.T, st *store.Store, mac, host string) {
	t.Helper()
	if err := st.Update(func(d *store.Data) error {
		for k, dv := range d.Devices {
			if dv.MAC == mac {
				dv.HostName, dv.Online, dv.LastSeen = host, true, time.Now()
				d.Devices[k] = dv
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestNewDevicesPageLeadsWithTheONUSerial(t *testing.T) {
	a := newONUApp(t)
	a.svc.NoteDevice(a.site, vsolWAN, "10.5.50.30", "dhcp")
	hostName(t, a.st, vsolWAN, "atadevice"+vsolLabel)
	a.svc.NoteDevice(a.site, vsolMgmt, "10.6.5.9", "dhcp") // the same ONU's TR-069 mgmt MAC
	hostName(t, a.st, vsolMgmt, "atadevice"+vsolLabel)
	a.svc.NoteDevice(a.site, "AA:BB:CC:00:70:01", "10.5.50.31", "dhcp") // a phone: not an ONU
	hostName(t, a.st, "AA:BB:CC:00:70:01", "Pixel-7")
	seedUnknownONU(t, a.st, a.site, "VSOL00127E0F", vsolMgmt)

	page := a.adminGet(t, "/admin/devices")
	for _, want := range []string{"VSOL00127E0F", "00E0DF / VSOL V414 / VSOL00127E0F", "physical / stock-take", vsolWAN} {
		if !strings.Contains(page, want) {
			t.Errorf("New devices page lacks %q", want)
		}
	}
	if strings.Contains(page, "awaiting TR-069") {
		t.Error("an ONU the ACS knows must not read as awaiting TR-069")
	}
	if strings.Contains(strings.ToLower(page), "atadevice") {
		t.Error("the ONU's own host-name must never be shown")
	}
	if strings.Count(page, "physical / stock-take") != 1 || !strings.Contains(page, vsolMgmt) {
		t.Errorf("the ONU's WAN and mgmt MACs must fold into one row (mgmt listed as 'also'), got %d rows", strings.Count(page, "physical / stock-take"))
	}
	if !strings.Contains(page, "AA:BB:CC:00:70:01") || !strings.Contains(page, "Pixel-7") {
		t.Error("the non-ONU device must be listed unchanged")
	}
}

func TestNewDevicesPageMarksAnONUAwaitingTR069(t *testing.T) {
	a := newONUApp(t)
	a.svc.NoteDevice(a.site, vsolWAN, "10.5.50.30", "dhcp")
	hostName(t, a.st, vsolWAN, "atadevice"+vsolLabel)
	a.svc.NoteDevice(a.site, "AA:BB:CC:00:70:01", "10.5.50.31", "dhcp")
	hostName(t, a.st, "AA:BB:CC:00:70:01", "Pixel-7")

	page := a.adminGet(t, "/admin/devices")
	if !strings.Contains(page, "awaiting TR-069 (no serial yet)") {
		t.Error("an ONU that never contacted the ACS must be labelled awaiting TR-069")
	}
	if strings.Count(page, "awaiting TR-069") != 1 {
		t.Errorf("only the ONU is awaiting TR-069, got %d", strings.Count(page, "awaiting TR-069"))
	}
	if !strings.Contains(page, vsolLabel) {
		t.Error("an ONU with no serial yet shows its label MAC")
	}
	if strings.Contains(strings.ToLower(page), "atadevice") {
		t.Error("the ONU's own host-name must never be shown")
	}
}

func TestAPIUnregisteredCarriesTheONUSerial(t *testing.T) {
	forceACS = true
	t.Cleanup(func() { forceACS = false })
	r := newAPIRig(t)
	r.svc.NoteDevice(r.A.ID, vsolWAN, "10.5.50.30", "dhcp")
	hostName(t, r.st, vsolWAN, "atadevice"+vsolLabel)
	r.svc.NoteDevice(r.A.ID, "68:22:9F:99:00:0F", "10.5.50.32", "dhcp") // a second V-SOL box: never contacted the ACS
	hostName(t, r.st, "68:22:9F:99:00:0F", "atadevice68:22:9F:99:00:0F")
	r.svc.NoteDevice(r.A.ID, "AA:BB:CC:00:70:01", "10.5.50.31", "dhcp")
	seedUnknownONU(t, r.st, r.A.ID, "VSOL00127E0F", vsolMgmt)

	items := r.call(r.view.Access, "GET", "/unregistered", nil, nil).JSON(t)["items"].([]any)
	by := map[string]map[string]any{}
	for _, it := range items {
		m := it.(map[string]any)
		by[m["mac"].(string)] = m
	}
	onu := by[vsolWAN]
	if onu == nil || onu["serial"] != "VSOL00127E0F" || onu["device_id"] != "00E0DF / VSOL V414 / VSOL00127E0F" || onu["device_oui"] != "00E0DF" ||
		onu["device_class"] != "VSOL V414" || onu["tr069_state"] != "known" || onu["host_name"] != "" || onu["label_mac"] != vsolLabel {
		t.Errorf("the ONU entry lacks its serial identity: %v", onu)
	}
	if w := by["68:22:9F:99:00:0F"]; w == nil || w["serial"] != "" || w["tr069_state"] != "awaiting" {
		t.Errorf("an ONU with no Inform must be awaiting: %v", w)
	}
	phone := by["AA:BB:CC:00:70:01"]
	if phone == nil || phone["serial"] != "" || phone["tr069_state"] != "" || phone["mac"] == nil {
		t.Errorf("a non-ONU device must carry no ONU identity: %v", phone)
	}
}
