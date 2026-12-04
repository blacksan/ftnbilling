package acs

import (
	"testing"
	"time"

	"ispbill/internal/store"
)

func (f *fixture) equipment(id string) store.Equipment {
	var e store.Equipment
	f.st.View(func(d *store.Data) { e = d.Equipment[id] })
	return e
}

// An Inform whose DeviceID serial is exactly an ONT of the register binds the box to it.
func TestInformWithExactSerialLinksTheEquipment(t *testing.T) {
	f := newFixture(t)
	f.strict(true)
	f.inventory("SNEXACT", "", nearMAC20, "")
	c := newZTE(t, f, "SNEXACT", "10.6.3.20")
	if err := c.session("0 BOOTSTRAP"); err != nil {
		t.Fatal(err)
	}
	o, e := f.onuBySerial("SNEXACT"), f.equipment("eq-SNEXACT")
	if o.ID == "" || o.EquipmentID != "eq-SNEXACT" || o.IdentState != store.IdentLinked {
		t.Fatalf("onu not linked: equipment %q state %q", o.EquipmentID, o.IdentState)
	}
	if e.BoundBy != store.BoundExact || e.BoundAt.IsZero() || e.DeviceOUI != "0019C6" || e.DeviceClass != "F670L" {
		t.Fatalf("equipment: %+v", e)
	}
	if len(f.svc.UnknownONUs("")) != 0 {
		t.Fatal("a registered serial was listed as unknown")
	}
	// a later Inform keeps the binding and does not move the state back or rewrite BoundAt
	at := e.BoundAt
	f.advance(2 * time.Hour)
	if err := c.session("2 PERIODIC"); err != nil {
		t.Fatal(err)
	}
	if e2 := f.equipment("eq-SNEXACT"); !e2.BoundAt.Equal(at) || f.onuBySerial("SNEXACT").IdentState != store.IdentLinked {
		t.Fatalf("binding changed: %+v", e2)
	}
}

// A serial the register does not know is listed for the owner and binds nothing, with the registered-only setting on or off.
func TestInformWithUnknownSerialIsListedAndBindsNothing(t *testing.T) {
	f := newFixture(t)
	f.strict(true)
	f.inventory("SNKNOWN", "", nearMAC20, "")
	c := newZTE(t, f, "SNSTRANGER", "10.6.3.20")
	if err := c.session("0 BOOTSTRAP"); err != nil {
		t.Fatal(err)
	}
	l := f.svc.UnknownONUs("")
	if len(l) != 1 || l[0].Serial != "SNSTRANGER" || l[0].OUI != "0019C6" || l[0].Model != "F670L" || l[0].FirstSeen.IsZero() || l[0].LastSeen.IsZero() {
		t.Fatalf("unknown list: %+v", l)
	}
	if e := f.equipment("eq-SNKNOWN"); e.BoundBy != "" || e.DeviceOUI != "" || e.DeviceClass != "" || !e.BoundAt.IsZero() {
		t.Fatalf("an unknown serial touched the register: %+v", e)
	}
	f.strict(false)
	c2 := newZTE(t, f, "SNSTRANGER2", "10.6.3.30")
	_ = c2.session("0 BOOTSTRAP")
	if o := f.onuBySerial("SNSTRANGER2"); o.EquipmentID != "" || o.IdentState == store.IdentLinked {
		t.Fatalf("an unknown serial was bound: %+v", o)
	}
	if e := f.equipment("eq-SNKNOWN"); e.BoundBy != "" {
		t.Fatalf("bound: %+v", e)
	}
	f.st.View(func(d *store.Data) {
		if len(d.Equipment) != 1 {
			t.Fatalf("an Inform created %d register items", len(d.Equipment))
		}
	})
}

// The management MAC equals the register item's WAN MAC, but the serial differs: nothing binds.
func TestMACNeverBinds(t *testing.T) {
	f := newFixture(t)
	for _, strict := range []bool{true, false} {
		f.strict(strict)
		f.inventory("SNHASMAC", "", leaseMAC20, "")
		c := newZTE(t, f, "SNOTHERBOX", "10.6.3.20") // leased exactly the item's MAC
		_ = c.session("0 BOOTSTRAP")
		if e := f.equipment("eq-SNHASMAC"); e.BoundBy != "" || !e.BoundAt.IsZero() {
			t.Fatalf("strict=%v: bound by MAC: %+v", strict, e)
		}
		if o := f.onuBySerial("SNOTHERBOX"); o.EquipmentID != "" {
			t.Fatalf("strict=%v: ONU linked by MAC to %s", strict, o.EquipmentID)
		}
	}
}

// A preregistered serial (one the register item did not carry) binds when the box checks in.
func TestPreregisteredSerialBindsOnContact(t *testing.T) {
	f := newFixture(t)
	f.strict(true)
	f.inventory("SNLABEL", "", nearMAC20, "")
	if _, err := f.svc.Preregister("owner", "1.2.3.4", "eq-SNLABEL", "sn expected1", "0019c6", "F670L"); err != nil {
		t.Fatal(err)
	}
	if e := f.equipment("eq-SNLABEL"); e.TR069Serial != "SNEXPECTED1" || e.DeviceOUI != "0019C6" || e.BoundBy != "" {
		t.Fatalf("after preregister: %+v", e)
	}
	c := newZTE(t, f, "SNEXPECTED1", "10.6.3.20")
	if err := c.session("0 BOOTSTRAP"); err != nil {
		t.Fatal(err)
	}
	o, e := f.onuBySerial("SNEXPECTED1"), f.equipment("eq-SNLABEL")
	if o.EquipmentID != "eq-SNLABEL" || o.IdentState != store.IdentLinked || e.BoundBy != store.BoundExact || e.DeviceClass != "F670L" {
		t.Fatalf("not bound: onu %+v equipment %+v", o.EquipmentID, e)
	}
	// a taken serial, an empty one and a missing item are refused
	f.inventory("SNOTHER", "", "", "")
	if _, err := f.svc.Preregister("owner", "", "eq-SNOTHER", "SNLABEL", "", ""); err != ErrSerialTaken {
		t.Fatalf("taken serial: %v", err)
	}
	if _, err := f.svc.Preregister("owner", "", "eq-SNOTHER", " ", "", ""); err != ErrNoSerial {
		t.Fatalf("empty serial: %v", err)
	}
	if _, err := f.svc.Preregister("owner", "", "nope", "X1", "", ""); err != ErrNoItem {
		t.Fatalf("missing item: %v", err)
	}
}

func TestIdentForwardNeverGoesBack(t *testing.T) {
	if identForward(store.IdentProvisioned, store.IdentLinked) != store.IdentProvisioned {
		t.Fatal("moved back")
	}
	if identForward("", store.IdentContacted) != store.IdentContacted || identForward(store.IdentAuthorised, store.IdentLinked) != store.IdentLinked {
		t.Fatal("did not move forward")
	}
}
