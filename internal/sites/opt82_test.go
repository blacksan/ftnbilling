package sites

import (
	"reflect"
	"testing"
	"time"

	"ispbill/internal/store"
)

func TestNormOpt82(t *testing.T) {
	cases := map[string]string{
		"":             "",
		"   ":          "",
		"000000000000": "", // all-zero is a real "empty" Option 82 tag
		"000000000111": "000000000111",
		"0000ABCD0111": "0000abcd0111", // lower-cased
		"  00Ab  ":     "00ab",
	}
	for in, want := range cases {
		if got := normOpt82(in); got != want {
			t.Errorf("normOpt82(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCircuitIDCollisions(t *testing.T) {
	// Each circuit-id unique to one MAC → per-ONU, no collisions.
	unique := []LiveLease{
		{MAC: "aa:bb:cc:dd:ee:01", CircuitID: "000000000111"},
		{MAC: "aa:bb:cc:dd:ee:02", CircuitID: "000000000211"},
		{MAC: "aa:bb:cc:dd:ee:03", CircuitID: ""},             // no tag yet — ignored
		{MAC: "aa:bb:cc:dd:ee:04", CircuitID: "000000000000"}, // all-zero → absent
	}
	if got := CircuitIDCollisions(unique); len(got) != 0 {
		t.Fatalf("unique circuit-ids reported collisions: %+v", got)
	}

	// Same circuit-id on two distinct MACs → per-PON signature, one collision.
	shared := []LiveLease{
		{MAC: "aa:bb:cc:dd:ee:01", CircuitID: "000000000111"},
		{MAC: "aa:bb:cc:dd:ee:02", CircuitID: "000000000111"},
		{MAC: "aa:bb:cc:dd:ee:02", CircuitID: "000000000111"}, // duplicate row, same MAC — not a collision on its own
		{MAC: "aa:bb:cc:dd:ee:09", CircuitID: "000000000999"},
	}
	got := CircuitIDCollisions(shared)
	want := []CircuitIDCollision{{CircuitID: "000000000111", MACs: []string{"aa:bb:cc:dd:ee:01", "aa:bb:cc:dd:ee:02"}}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("collisions = %+v, want %+v", got, want)
	}
}

func TestMergeClientsCapturesCircuitID(t *testing.T) {
	now := time.Now().UTC()
	// Lease MACs are canonicalised by the real lease-parser; mirror that so the
	// account's canonical MAC matches the lease key in MergeClients.
	mac, _ := store.CanonMAC("68:22:9f:12:7e:10")
	tb := LiveTables{Leases: []LiveLease{
		{IP: "10.5.50.10", MAC: mac, Status: "bound", CircuitID: "000000000111", RemoteID: "000000000111"},
	}}
	all := MergeClients(ClientInput{Now: now, Tables: tb,
		Accounts: []ClientAccount{{ID: "a1", Code: "AAA", Flat: "Flat 1", MAC: mac, InSync: true}},
	})
	if len(all) != 1 {
		t.Fatalf("got %d clients, want 1", len(all))
	}
	if all[0].CircuitID != "000000000111" {
		t.Fatalf("flat circuit-id = %q, want 000000000111", all[0].CircuitID)
	}
}
