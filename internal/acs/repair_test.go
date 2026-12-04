package acs

import (
	"testing"
	"time"

	"ispbill/internal/store"
)

// seedRepairBox stores a register item, a house and a box bound to the item whose 2.4 GHz name differs from the house's.
func seedRepairBox(t *testing.T, f *fixture, mutate func(d *store.Data)) {
	t.Helper()
	if err := f.st.Update(func(d *store.Data) error {
		d.Equipment["eq1"] = store.Equipment{ID: "eq1", Kind: store.KindONT, Serial: "SN1", Status: store.EqInstalled, AccountID: "a1", SiteID: "s1",
			DeviceOUI: "A0B1C2", DeviceClass: "V2802-RWZ", CreatedAt: f.now}
		a := d.Accounts["a1"]
		a.HomeWiFi = store.WiFiDesired{Set: true, Same: true, SSID: "Home", PassEnc: "sealed", UpdatedAt: f.now}
		d.Accounts["a1"] = a
		d.ONUs["o1"] = store.ONU{ID: "o1", Serial: "SN1", OUI: "A0B1C2", ProductClass: "V2802-RWZ", SiteID: "s1", AccountID: "a1",
			EquipmentID: "eq1", IdentState: store.IdentProvisioned, WiFi: []store.ONUWiFi{{Path: "x.1.", Band: "2.4", SSID: "Other", Enabled: true}}}
		if mutate != nil {
			mutate(d)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func autoTasks(f *fixture, onuID string) (n int) {
	f.st.View(func(d *store.Data) {
		for _, t := range d.ONUTasksOf(onuID) {
			if t.Kind == store.TaskWiFi && t.By == repairBy {
				n++
			}
		}
	})
	return
}

func endTasks(f *fixture, onuID string) {
	f.svc.setTask(f.lastTask(onuID).ID, func(x *store.ONUTask) { x.Status, x.FinishedAt = store.TaskAccepted, f.now })
}

// Drift on a fully identified box queues the house's Wi-Fi; a box that already matches gets nothing.
func TestRepairQueuesOnDriftOnly(t *testing.T) {
	f := newFixture(t)
	seedRepairBox(t, f, nil)
	r := f.svc.repairWiFi("o1")
	if r.Outcome != PushQueued || r.TaskID == "" {
		t.Fatalf("drift not repaired: %+v", r)
	}
	if tk := f.lastTask("o1"); tk.Kind != store.TaskWiFi || tk.By != repairBy || tk.ONUID != "o1" || tk.Status != store.TaskPending {
		t.Fatalf("task: %+v", tk)
	}
	// the names match: nothing is queued
	f2 := newFixture(t)
	seedRepairBox(t, f2, func(d *store.Data) {
		o := d.ONUs["o1"]
		o.WiFi[0].SSID = "Home"
		d.ONUs["o1"] = o
	})
	if r := f2.svc.repairWiFi("o1"); r.Outcome != PushInSync || autoTasks(f2, "o1") != 0 {
		t.Fatalf("a matching box was pushed: %+v", r)
	}
	// nothing saved to push (no password): nothing is queued
	f3 := newFixture(t)
	seedRepairBox(t, f3, func(d *store.Data) {
		a := d.Accounts["a1"]
		a.HomeWiFi.PassEnc = ""
		d.Accounts["a1"] = a
	})
	if r := f3.svc.repairWiFi("o1"); r.Outcome != PushInSync || autoTasks(f3, "o1") != 0 {
		t.Fatalf("pushed with no saved password: %+v", r)
	}
}

// An unknown, conflicting, held or half-linked box is never repaired.
func TestRepairNeverForUntrusted(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mutate func(d *store.Data)
	}{
		{"class conflicts with the register", func(d *store.Data) { o := d.ONUs["o1"]; o.ProductClass = "OTHER"; d.ONUs["o1"] = o }},
		{"OUI conflicts with the register", func(d *store.Data) { o := d.ONUs["o1"]; o.OUI = "FFFFFF"; d.ONUs["o1"] = o }},
		{"serial not in the register", func(d *store.Data) { delete(d.Equipment, "eq1") }},
		{"bound to another item than its serial's", func(d *store.Data) {
			e := d.Equipment["eq1"]
			e.ID, e.Serial = "eq2", "OTHER"
			d.Equipment["eq2"] = e
			o := d.ONUs["o1"]
			o.EquipmentID = "eq2"
			d.ONUs["o1"] = o
		}},
		{"not bound", func(d *store.Data) { o := d.ONUs["o1"]; o.EquipmentID = ""; d.ONUs["o1"] = o }},
		{"only contacted", func(d *store.Data) { o := d.ONUs["o1"]; o.IdentState = store.IdentContacted; d.ONUs["o1"] = o }},
		{"quarantined", func(d *store.Data) { o := d.ONUs["o1"]; o.Sec.Quarantine.Active = true; d.ONUs["o1"] = o }},
		{"held for the MAC check", func(d *store.Data) { o := d.ONUs["o1"]; o.Sec.MACCheck = store.MACWaiting; d.ONUs["o1"] = o }},
		{"returned", func(d *store.Data) { o := d.ONUs["o1"]; o.State.Returned = true; d.ONUs["o1"] = o }},
		{"no house", func(d *store.Data) { o := d.ONUs["o1"]; o.AccountID = ""; d.ONUs["o1"] = o }},
		{"item retired", func(d *store.Data) {
			e := d.Equipment["eq1"]
			e.Status, e.AccountID = store.EqRetired, ""
			d.Equipment["eq1"] = e
		}},
		{"a second record of the item", func(d *store.Data) {
			d.ONUs["o2"] = store.ONU{ID: "o2", Serial: "sn1", OUI: "A0B1C2", ProductClass: "V2802-RWZ"}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			seedRepairBox(t, f, tc.mutate)
			if r := f.svc.repairWiFi("o1"); r.Outcome != PushRefused || r.Reason == "" {
				t.Fatalf("not refused: %+v", r)
			}
			if _, err := f.svc.PushBySerial("", "SN1"); err != nil {
				t.Fatal(err)
			}
			f.svc.Wait()
			if n := autoTasks(f, "o1"); n != 0 {
				t.Fatalf("%d repair task(s) queued for a box that may not be repaired", n)
			}
		})
	}
}

// No push storm: not while one is pending, not within the cooldown, and not more than repairDayMax a day.
func TestRepairRateLimit(t *testing.T) {
	f := newFixture(t)
	seedRepairBox(t, f, nil)
	if r := f.svc.repairWiFi("o1"); r.Outcome != PushQueued {
		t.Fatalf("first: %+v", r)
	}
	if r := f.svc.repairWiFi("o1"); r.Outcome != PushPending || autoTasks(f, "o1") != 1 {
		t.Fatalf("a second push while one is pending: %+v", r)
	}
	endTasks(f, "o1")
	f.advance(time.Hour)
	if r := f.svc.repairWiFi("o1"); r.Outcome != PushCooling || autoTasks(f, "o1") != 1 {
		t.Fatalf("a push inside the cooldown: %+v", r)
	}
	for i := 0; i < 2; i++ { // the pushes at 8h and 15h
		f.advance(7 * time.Hour)
		if r := f.svc.repairWiFi("o1"); r.Outcome != PushQueued {
			t.Fatalf("push %d after the cooldown: %+v", i+2, r)
		}
		endTasks(f, "o1")
	}
	f.advance(7 * time.Hour) // 22h: three pushes in the last 24 hours
	if r := f.svc.repairWiFi("o1"); r.Outcome != PushCooling || autoTasks(f, "o1") != 3 {
		t.Fatalf("a fourth push inside 24 hours: %+v", r)
	}
	f.advance(3 * time.Hour) // the first one is now older than a day
	if r := f.svc.repairWiFi("o1"); r.Outcome != PushQueued {
		t.Fatalf("after the day: %+v", r)
	}
}

// PushBySerial finds the box by its serial, queues the task on that ONU row and nothing else; an unknown serial is an error.
func TestPushBySerial(t *testing.T) {
	f := newFixture(t)
	seedRepairBox(t, f, nil)
	if _, err := f.svc.PushBySerial("", "NOPE"); err != ErrNoONU {
		t.Fatalf("unknown serial: %v", err)
	}
	r, err := f.svc.PushBySerial("A0B1C2", "SN1")
	if err != nil || r.Outcome != PushQueued {
		t.Fatalf("%+v %v", r, err)
	}
	f.svc.Wait()
	if tk := f.lastTask("o1"); tk.ID != r.TaskID || tk.ONUID != "o1" {
		t.Fatalf("task %+v for %+v", tk, r)
	}
	if r2, _ := f.svc.PushBySerial("A0B1C2", "SN1"); r2.Outcome != PushPending {
		t.Fatalf("repeat: %+v", r2)
	}
}

// End to end: the read-back of a Provisioned box finds its 5 GHz name wrong, the house's Wi-Fi is sent in that same
// session; a box that keeps the wrong name is not written to again at the next Informs.
func TestReadBackMismatchAutoRepairs(t *testing.T) {
	f := newFixture(t)
	c := vsolMetricsBox(t, f)
	c.set(c.root+"WANDevice.1.WANConnectionDevice.1.WANIPConnection.1.ConnectionStatus", "Connected")
	c.maxReq = 1000
	f.inventory(c.Serial, "", testAccountMAC, "a1")
	setupLinked(t, c)
	round := func() {
		f.svc.Wait()
		f.advance(time.Hour)
		if err := c.session("2 PERIODIC"); err != nil {
			t.Fatal(err)
		}
		f.svc.Wait()
	}
	round()
	eventually(t, "provisioned", func() bool { return f.onuBySerial(c.Serial).IdentState == store.IdentProvisioned })
	o := f.onuBySerial(c.Serial)
	enc, err := f.svc.sealPass("s3cretpass!")
	if err != nil {
		t.Fatal(err)
	}
	if err := f.st.Update(func(d *store.Data) error {
		a := d.Accounts[o.AccountID]
		a.HomeWiFi = store.WiFiDesired{Set: true, SSID: "VSOL-2G", SSID5: "Other-5G", PassEnc: enc, Pass5Enc: enc, UpdatedAt: f.now}
		d.Accounts[a.ID] = a
		x := d.ONUs[o.ID]
		x.State.AppliedFor, x.State.AppliedAt = a.ID, f.now
		d.ONUs[x.ID] = x
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	five := c.root + "LANDevice.1.WLANConfiguration.5.SSID"
	round()
	if n := autoTasks(f, o.ID); n != 1 {
		t.Fatalf("expected one automatic repair after the mismatch, got %d", n)
	}
	if st := f.lastTask(o.ID).Status; st == store.TaskPending {
		t.Fatalf("the repair was queued but not sent in the session")
	}
	// the box goes back to the wrong name: inside the cooldown nothing more is sent
	c.set(five, "VSOL-5G")
	round()
	round()
	if n := autoTasks(f, o.ID); n != 1 {
		t.Fatalf("a push storm: %d automatic tasks inside the cooldown", n)
	}
}
