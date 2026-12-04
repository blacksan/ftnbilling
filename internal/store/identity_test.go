package store

import (
	"strings"
	"testing"
)

func identData(eq ...Equipment) *Data {
	d := &Data{}
	d.init()
	for _, e := range eq {
		d.Equipment[e.ID] = e
	}
	return d
}

func TestONTByIdentity(t *testing.T) {
	d := identData(
		Equipment{ID: "e1", Kind: KindONT, Status: EqInStock, Serial: "ZTEG0001", GPONSerial: "HWTC1234ABCD"},
		Equipment{ID: "e2", Kind: KindONT, Status: EqInStock, Serial: "S2", TR069Serial: "12345 aabbccddeeff"},
		Equipment{ID: "e3", Kind: KindONT, Status: EqRetired, Serial: "GONE"},
		Equipment{ID: "e4", Kind: KindRouter, Status: EqInStock, Serial: "RTR1"},
	)
	if e, ok := d.ONTByIdentity("", "", " hwtc1234abcd "); !ok || e.ID != "e1" {
		t.Fatalf("gpon serial: %v %v", e.ID, ok)
	}
	if e, ok := d.ONTByIdentity("", "", "12345AABBCCDDEEFF"); !ok || e.ID != "e2" {
		t.Fatalf("tr069 serial: %v %v", e.ID, ok)
	}
	if e, ok := d.ONTByIdentity("", "", "zteg0001"); !ok || e.ID != "e1" {
		t.Fatalf("serial: %v %v", e.ID, ok)
	}
	for _, s := range []string{"", "NOPE", "GONE", "RTR1"} {
		if e, ok := d.ONTByIdentity("", "", s); ok {
			t.Fatalf("%q should miss, got %s", s, e.ID)
		}
	}
}

func TestONTByIdentityOUIDisambiguates(t *testing.T) {
	d := identData(
		Equipment{ID: "ea", Kind: KindONT, Status: EqInStock, Serial: "SAME1", DeviceOUI: "00259E", DeviceClass: "HG8310M"},
		Equipment{ID: "eb", Kind: KindONT, Status: EqInStock, GPONSerial: "SAME1", DeviceOUI: "AABBCC"},
		Equipment{ID: "ec", Kind: KindONT, Status: EqInStock, Serial: "OPEN1"},
	)
	// GPONSerial is tried before Serial, so with no OUI given eb wins.
	if e, _ := d.ONTByIdentity("", "", "SAME1"); e.ID != "eb" {
		t.Fatalf("no oui: %s", e.ID)
	}
	// A 00259E box cannot be eb (recorded AABBCC), so it falls through to ea.
	if e, ok := d.ONTByIdentity("00259e", "HG8310M", "SAME1"); !ok || e.ID != "ea" {
		t.Fatalf("oui 00259E: %s %v", e.ID, ok)
	}
	if _, ok := d.ONTByIdentity("00259E", "OTHER", "SAME1"); ok {
		t.Fatal("a different product class must not match")
	}
	// an item that recorded no OUI still matches any box
	if e, ok := d.ONTByIdentity("112233", "X", "OPEN1"); !ok || e.ID != "ec" {
		t.Fatalf("open item: %s %v", e.ID, ok)
	}
	// within one field an exact OUI match beats a bare one
	d.Equipment["ed"] = Equipment{ID: "ed", Kind: KindONT, Status: EqInStock, Serial: "OPEN1", DeviceOUI: "112233"}
	if e, _ := d.ONTByIdentity("112233", "", "OPEN1"); e.ID != "ed" {
		t.Fatalf("exact oui: %s", e.ID)
	}
}

func problemsWith(d *Data, sub string) bool {
	for _, p := range Validate(d) {
		if strings.Contains(p, sub) {
			return true
		}
	}
	return false
}

func TestValidateSerialIdentityRules(t *testing.T) {
	ok := identData(
		Equipment{ID: "e1", Kind: KindONT, Status: EqInStock, Serial: "A1", GPONSerial: "a1", OLTID: "", PONPort: 1, OnuID: 1},
		Equipment{ID: "e2", Kind: KindONT, Status: EqInStock, Serial: "A2", PONPort: 1, OnuID: 2, BoundBy: BoundOwner},
	)
	if p := Validate(ok); len(p) != 0 {
		t.Fatalf("clean data flagged: %v", p)
	}

	// the same normalised serial across different fields of two ONTs
	d := identData(
		Equipment{ID: "e1", Kind: KindONT, Status: EqInStock, Serial: "A1"},
		Equipment{ID: "e2", Kind: KindONT, Status: EqInStock, GPONSerial: " a1 "},
	)
	if !problemsWith(d, "answer to the serial A1") {
		t.Fatalf("cross-field serial: %v", Validate(d))
	}

	// the same ONU id on one PON port of one OLT; a different port is fine; OnuID 0 is never a clash
	d = identData(
		Equipment{ID: "e1", Kind: KindONT, Status: EqInStock, Serial: "A1", OLTID: "olt", PONPort: 1, OnuID: 5},
		Equipment{ID: "e2", Kind: KindONT, Status: EqInStock, Serial: "A2", OLTID: "olt", PONPort: 1, OnuID: 5},
		Equipment{ID: "e3", Kind: KindONT, Status: EqInStock, Serial: "A3", OLTID: "olt", PONPort: 2, OnuID: 5},
		Equipment{ID: "e4", Kind: KindONT, Status: EqInStock, Serial: "A4", OLTID: "olt", PONPort: 1},
		Equipment{ID: "e5", Kind: KindONT, Status: EqInStock, Serial: "A5", OLTID: "olt", PONPort: 1},
	)
	n := 0
	for _, p := range Validate(d) {
		if strings.Contains(p, "ONU id 5 on PON port 1") {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("slot clash reported %d times: %v", n, Validate(d))
	}

	// one ONU row per (OUI, serial)
	d = identData()
	d.ONUs["o1"] = ONU{ID: "o1", OUI: "00259E", Serial: "S1"}
	d.ONUs["o2"] = ONU{ID: "o2", OUI: "00259e", Serial: " s1"}
	d.ONUs["o3"] = ONU{ID: "o3", OUI: "AABBCC", Serial: "S1"}
	if !problemsWith(d, "same OUI and serial S1") {
		t.Fatalf("onu duplicate: %v", Validate(d))
	}
	delete(d.ONUs, "o2")
	if p := Validate(d); len(p) != 0 {
		t.Fatalf("same serial under another OUI flagged: %v", p)
	}

	// closed sets
	d = identData(Equipment{ID: "e1", Kind: KindONT, Status: EqInStock, Serial: "A1", BoundBy: "mac_near"})
	if !problemsWith(d, "unknown bound_by") {
		t.Fatalf("bound_by: %v", Validate(d))
	}
	d = identData()
	d.ONUs["o1"] = ONU{ID: "o1", Serial: "S1", IdentState: "bogus"}
	if !problemsWith(d, "unknown ident_state") {
		t.Fatalf("ident_state: %v", Validate(d))
	}
}
