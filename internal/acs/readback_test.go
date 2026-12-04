package acs

import (
	"testing"
	"time"

	"ispbill/internal/store"
)

func TestWanUp(t *testing.T) {
	t0 := time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC)
	m := func(conn string, at time.Time) store.ONUMetrics {
		return store.ONUMetrics{Updated: at, WAN: &store.ONUWAN{Conn: conn}}
	}
	for _, tc := range []struct {
		name string
		m    store.ONUMetrics
		want bool
	}{
		{"connected", m("Connected", t0), true},
		{"up, any case", m(" up ", t0), true},
		{"connecting", m("Connecting", t0), false},
		{"no status read", m("", t0), false},
		{"no wan", store.ONUMetrics{Updated: t0}, false},
		{"sample from before this session", m("Connected", t0.Add(-time.Minute)), false},
		{"never sampled", store.ONUMetrics{WAN: &store.ONUWAN{Conn: "Connected"}}, false},
	} {
		if got := wanUp(tc.m, t0); got != tc.want {
			t.Errorf("%s: got %v", tc.name, got)
		}
	}
}

func TestConfirmable(t *testing.T) {
	want := store.WiFiDesired{Set: true, SSID: "Home 2G", SSID5: "Home 5G"}
	box := func(ssid24, ssid5, fw string) store.ONU {
		return store.ONU{AccountID: "a1", SWVersion: fw, WiFi: []store.ONUWiFi{
			{Path: "x.1.", Band: "2.4", SSID: ssid24, Enabled: true}, {Path: "x.5.", Band: "5", SSID: ssid5, Enabled: true}}}
	}
	for _, tc := range []struct {
		name string
		o    store.ONU
		e    store.Equipment
		w    store.WiFiDesired
		want bool
	}{
		{"names match, register names no firmware", box("Home 2G", "Home 5G", "V1"), store.Equipment{}, want, true},
		{"names and firmware match", box("Home 2G", "Home 5G", "v1 "), store.Equipment{Firmware: "V1"}, want, true},
		{"one name for both bands", box("Home", "Home", "V1"), store.Equipment{}, store.WiFiDesired{Set: true, Same: true, SSID: "Home"}, true},
		{"2.4 differs", box("Other", "Home 5G", "V1"), store.Equipment{}, want, false},
		{"5 differs", box("Home 2G", "Other", "V1"), store.Equipment{}, want, false},
		{"firmware differs", box("Home 2G", "Home 5G", "V2"), store.Equipment{Firmware: "V1"}, want, false},
		{"no house choice saved", box("Home 2G", "Home 5G", "V1"), store.Equipment{}, store.WiFiDesired{}, false},
		{"2.4 name not read", box("", "Home 5G", "V1"), store.Equipment{}, want, false},
		{"not linked to a house", store.ONU{WiFi: box("Home 2G", "Home 5G", "V1").WiFi}, store.Equipment{}, want, false},
	} {
		if got, why := confirmable(tc.o, tc.e, tc.w); got != tc.want || (!got && why == "") {
			t.Errorf("%s: got %v (%q)", tc.name, got, why)
		}
	}
}

// The state moves one step at a time, from the state the box is in, and never back.
func TestAdvanceIdentForwardOnly(t *testing.T) {
	f := newFixture(t)
	seed := func(id, state, eq string) {
		if err := f.st.Update(func(d *store.Data) error {
			d.ONUs[id] = store.ONU{ID: id, Serial: "S" + id, IdentState: state, EquipmentID: eq}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	state := func(id string) (s string) {
		f.st.View(func(d *store.Data) { s = d.ONUs[id].IdentState })
		return
	}
	seed("o1", store.IdentLinked, "eq1")
	if !f.svc.advanceIdent("o1", store.IdentLinked, store.IdentProvisioned) || state("o1") != store.IdentProvisioned {
		t.Fatalf("Linked -> Provisioned: %q", state("o1"))
	}
	if f.svc.advanceIdent("o1", store.IdentLinked, store.IdentProvisioned) || state("o1") != store.IdentProvisioned {
		t.Fatal("a stale 'from' moved the state")
	}
	if f.svc.advanceIdent("o1", store.IdentProvisioned, store.IdentLinked) || state("o1") != store.IdentProvisioned {
		t.Fatal("the state went back")
	}
	if !f.svc.advanceIdent("o1", store.IdentProvisioned, store.IdentConfirmed) || state("o1") != store.IdentConfirmed {
		t.Fatalf("Provisioned -> Confirmed: %q", state("o1"))
	}
	if f.svc.advanceIdent("o1", store.IdentConfirmed, store.IdentProvisioned) || state("o1") != store.IdentConfirmed {
		t.Fatal("Confirmed went back")
	}
	seed("o2", store.IdentLinked, "eq2")
	if f.svc.advanceIdent("o2", store.IdentLinked, store.IdentConfirmed) || state("o2") != store.IdentLinked {
		t.Fatal("a step was skipped")
	}
	seed("o3", store.IdentContacted, "")
	if f.svc.advanceIdent("o3", store.IdentContacted, store.IdentLinked) || state("o3") != store.IdentContacted {
		t.Fatal("only the bind moves a box to Linked")
	}
	seed("o4", store.IdentLinked, "")
	if f.svc.advanceIdent("o4", store.IdentLinked, store.IdentProvisioned) || state("o4") != store.IdentLinked {
		t.Fatal("a box bound to no register item was advanced")
	}
}

// A bound box whose WAN is up becomes Provisioned; it becomes Confirmed only when the Wi-Fi names read back match the
// house and the register's firmware matches. A mismatch changes nothing and sends nothing.
func TestReadBackProvisionsThenConfirms(t *testing.T) {
	f := newFixture(t)
	c := vsolMetricsBox(t, f)
	c.set(c.root+"WANDevice.1.WANConnectionDevice.1.WANIPConnection.1.ConnectionStatus", "Connected")
	c.maxReq = 1000
	f.inventory(c.Serial, "", testAccountMAC, "a1")
	setupLinked(t, c)
	state := func() string { return f.onuBySerial(c.Serial).IdentState }
	round := func() {
		f.svc.Wait()
		f.advance(2 * time.Hour)
		if err := c.session("2 PERIODIC"); err != nil {
			t.Fatal(err)
		}
		f.svc.Wait()
	}
	round()
	eventually(t, "provisioned by the WAN read-back", func() bool { return state() == store.IdentProvisioned })

	// The house's choice is saved as already applied (the ACS must not push it), the 5 GHz name is wrong, the firmware too.
	o := f.onuBySerial(c.Serial)
	if o.AccountID == "" {
		t.Fatal("the box is not linked to a house")
	}
	save := func(ssid5, firmware string) {
		at := f.now
		if err := f.st.Update(func(d *store.Data) error {
			a := d.Accounts[o.AccountID]
			a.HomeWiFi = store.WiFiDesired{Set: true, SSID: "VSOL-2G", SSID5: ssid5, UpdatedAt: at}
			d.Accounts[a.ID] = a
			x := d.ONUs[o.ID]
			x.State.AppliedFor, x.State.AppliedAt = a.ID, at
			d.ONUs[x.ID] = x
			e := d.Equipment[o.EquipmentID]
			e.Firmware = firmware
			d.Equipment[e.ID] = e
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	save("Other-5G", "V1.2.3")
	setsBefore := len(c.allSets())
	round()
	if s := state(); s != store.IdentProvisioned {
		t.Fatalf("a Wi-Fi mismatch changed the state to %q", s)
	}
	save("VSOL-5G", "V9.9.9")
	round()
	if s := state(); s != store.IdentProvisioned {
		t.Fatalf("a firmware mismatch changed the state to %q", s)
	}
	save("VSOL-5G", "V1.2.3")
	round()
	eventually(t, "confirmed by the read-back", func() bool { return state() == store.IdentConfirmed })
	if len(c.allSets()) != setsBefore {
		t.Fatalf("the read-back wrote parameters: %v", c.allSets())
	}
	// and it never goes back, whatever the box reports later
	c.set(c.root+"WANDevice.1.WANConnectionDevice.1.WANIPConnection.1.ConnectionStatus", "Disconnected")
	save("Changed-5G", "V1.2.3")
	round()
	if s := state(); s != store.IdentConfirmed {
		t.Fatalf("Confirmed moved to %q", s)
	}
}
