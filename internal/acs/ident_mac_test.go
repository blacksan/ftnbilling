package acs

import (
	"testing"

	"ispbill/internal/store"
)

// A V-SOL ONU reports a TR-069 serial that embeds its label MAC as the trailing OUI + 6 hex. macFromSerial recovers it.
func TestMACFromSerial(t *testing.T) {
	cases := []struct{ oui, serial, want string }{
		{"68229F", "1234568229F127C87", "68:22:9F:12:7C:87"}, // prefix + OUI + last 3 MAC bytes
		{"68229F", "1234568229F127E0F", "68:22:9F:12:7E:0F"},
		{"68229F", "68229F127C87", "68:22:9F:12:7C:87"}, // serial is exactly OUI + MAC tail
		{"68229F", "V26051300488", ""},                  // operator label serial: carries no MAC
		{"68229F", "1234500AABB127C87", ""},             // trailing 12 hex do not start with the OUI
		{"", "1234568229F127C87", ""},                   // no OUI to anchor on
		{"68229F", "127C87", ""},                        // too short to hold a MAC
		{"68229F", "12345 68229F127C8G", ""},            // trailing run is not hex
	}
	for _, c := range cases {
		if got := macFromSerial(c.oui, c.serial); got != c.want {
			t.Errorf("macFromSerial(%q, %q) = %q, want %q", c.oui, c.serial, got, c.want)
		}
	}
}

func TestSerialTail6(t *testing.T) {
	cases := []struct{ serial, want string }{
		{"1234568229F127C87", "127C87"}, // TR-069 serial tail
		{"VSOL00127C87", "127C87"},      // GPON SN tail — same 3 MAC bytes
		{"vsol00127c87", "127C87"},      // case folded
		{"V26051300488", "300488"},      // label serial: a tail, but not the MAC's
		{"ABC", ""},                     // too short
	}
	for _, c := range cases {
		if got := serialTail6(c.serial); got != c.want {
			t.Errorf("serialTail6(%q) = %q, want %q", c.serial, got, c.want)
		}
	}
}

// An informing serial that matches nothing directly is tied to the one register ONT it points at: by the ONT's
// stock-take MAC, or, failing that, by the tail of the ONT's GPON SN. Ambiguity and retired items bind nothing.
func TestONTByEmbeddedMAC(t *testing.T) {
	ont := func(id, mac, gpon, status string) store.Equipment {
		return store.Equipment{ID: id, Kind: store.KindONT, Status: status, MAC: mac, GPONSerial: gpon}
	}
	d := &store.Data{Equipment: map[string]store.Equipment{
		"bymac":   ont("bymac", "68:22:9F:12:7C:87", "VSOL00127C87", store.EqInstalled),
		"bygpon":  ont("bygpon", "", "VSOL00127E0F", store.EqInStock),
		"retired": ont("retired", "68:22:9F:12:7C:87", "", store.EqRetired),
		"other":   ont("other", "68:22:9F:AA:BB:CC", "VSOL00AABBCC", store.EqInStock),
	}}

	// the serial carries 68:22:9F:12:7C:87 -> matches the ONT whose stock-take MAC is that
	if e, ok := ontByEmbeddedMAC(d, "68229F", "1234568229F127C87"); !ok || e.ID != "bymac" {
		t.Fatalf("by MAC: got %q ok=%v", e.ID, ok)
	}
	// the serial carries 68:22:9F:12:7E:0F; no ONT has that stock-take MAC, so fall back to the GPON SN tail 127E0F
	if e, ok := ontByEmbeddedMAC(d, "68229F", "1234568229F127E0F"); !ok || e.ID != "bygpon" {
		t.Fatalf("by GPON tail: got %q ok=%v", e.ID, ok)
	}
	// an operator label serial carries no MAC and its tail (300488) matches no GPON SN
	if e, ok := ontByEmbeddedMAC(d, "68229F", "V26051300488"); ok {
		t.Fatalf("label serial bound %q", e.ID)
	}
	// a well-formed embedded MAC that no register ONT holds (and whose tail matches no GPON SN) binds nothing
	if e, ok := ontByEmbeddedMAC(d, "68229F", "1234568229F1999999"); ok {
		t.Fatalf("unknown MAC bound %q", e.ID)
	}
}
