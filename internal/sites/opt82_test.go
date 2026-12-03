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
		{MAC: "aa:bb:cc:dd:ee:01", Server: "odin-dhcp", CircuitID: "000000000111"},
		{MAC: "aa:bb:cc:dd:ee:02", Server: "odin-dhcp", CircuitID: "000000000211"},
		{MAC: "aa:bb:cc:dd:ee:03", Server: "odin-dhcp", CircuitID: ""},             // no tag yet — ignored
		{MAC: "aa:bb:cc:dd:ee:04", Server: "odin-dhcp", CircuitID: "000000000000"}, // all-zero → absent
	}
	if got := CircuitIDCollisions(unique); len(got) != 0 {
		t.Fatalf("unique circuit-ids reported collisions: %+v", got)
	}

	// One ONU's two interfaces (WAN + mgmt) share a circuit-id but sit on
	// DIFFERENT servers → must NOT be a collision.
	oneONU := []LiveLease{
		{MAC: "68:22:9f:12:7e:10", Server: "odin-dhcp", CircuitID: "000000000111"},     // WAN / internet
		{MAC: "68:22:9f:12:7e:11", Server: "odin-onu-dhcp", CircuitID: "000000000111"}, // mgmt / TR-069
	}
	if got := CircuitIDCollisions(oneONU); len(got) != 0 {
		t.Fatalf("one ONU's WAN+mgmt leases falsely flagged: %+v", got)
	}

	// Two distinct flats, same circuit-id, same customer server → real per-PON
	// collision. A duplicate row for one MAC must not count as two.
	shared := []LiveLease{
		{MAC: "aa:bb:cc:dd:ee:01", Server: "odin-dhcp", CircuitID: "000000000111"},
		{MAC: "aa:bb:cc:dd:ee:02", Server: "odin-dhcp", CircuitID: "000000000111"},
		{MAC: "aa:bb:cc:dd:ee:02", Server: "odin-dhcp", CircuitID: "000000000111"},     // duplicate row, same MAC
		{MAC: "zz:zz:zz:zz:zz:99", Server: "odin-onu-dhcp", CircuitID: "000000000111"}, // mgmt server — different scope, ignored
		{MAC: "aa:bb:cc:dd:ee:09", Server: "odin-dhcp", CircuitID: "000000000999"},
	}
	got := CircuitIDCollisions(shared, "odin-dhcp")
	want := []CircuitIDCollision{{Server: "odin-dhcp", CircuitID: "000000000111", MACs: []string{"aa:bb:cc:dd:ee:01", "aa:bb:cc:dd:ee:02"}}}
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

func TestHostNameMAC(t *testing.T) {
	want, _ := store.CanonMAC("68:22:9f:12:7c:87")
	for _, h := range []string{"atadevice68:22:9F:12:7C:87", "ATADEVICE68:22:9f:12:7c:87", " atadevice68-22-9f-12-7c-87 "} {
		if got := hostNameMAC(h); got != want {
			t.Errorf("hostNameMAC(%q) = %q, want %q", h, got, want)
		}
	}
	for _, h := range []string{"", "atadevice", "atadevicegarbage", "android-1234", "68:22:9F:12:7C:87", "atadevice68:22:9F"} {
		if got := hostNameMAC(h); got != "" {
			t.Errorf("hostNameMAC(%q) = %q, want empty", h, got)
		}
	}
}

func TestMergeClientsBindsByHostNameMAC(t *testing.T) {
	now := time.Now().UTC()
	sticker, _ := store.CanonMAC("68:22:9F:12:7C:87")
	wan, _ := store.CanonMAC("68:22:9F:12:7C:88")
	acct := ClientAccount{ID: "a1", Code: "AAA", Flat: "Flat 1", MAC: sticker, InSync: true}

	// (a) lease MAC is sticker+1, host-name carries the sticker MAC -> binds.
	tb := LiveTables{Leases: []LiveLease{
		{IP: "10.5.50.10", MAC: wan, Host: "atadevice68:22:9F:12:7C:87", Status: "bound", Server: "odin-dhcp"},
	}}
	all := MergeClients(ClientInput{Now: now, Tables: tb, Accounts: []ClientAccount{acct}})
	if len(all) != 1 {
		t.Fatalf("got %d clients, want 1 (lease must not also list as a new device)", len(all))
	}
	if all[0].IP != "10.5.50.10" || all[0].LeaseStatus != "bound" {
		t.Fatalf("flat not bound by host-name MAC: ip=%q lease=%q", all[0].IP, all[0].LeaseStatus)
	}

	// (b) exact lease-MAC match still works and wins over a host-name match.
	tb = LiveTables{Leases: []LiveLease{
		{IP: "10.5.50.20", MAC: sticker, Status: "bound"},
		{IP: "10.5.50.21", MAC: wan, Host: "atadevice68:22:9F:12:7C:87", Status: "bound"},
	}}
	all = MergeClients(ClientInput{Now: now, Tables: tb, Accounts: []ClientAccount{acct}})
	if all[0].IP != "10.5.50.20" {
		t.Fatalf("exact MAC should win, got ip %q", all[0].IP)
	}

	// (c) a garbage / non-atadevice host-name does not match.
	for _, host := range []string{"atadevicegarbage", "android-68229f127c87", "68:22:9F:12:7C:87"} {
		tb = LiveTables{Leases: []LiveLease{
			{IP: "10.5.50.30", MAC: wan, Host: host, Status: "bound"},
		}}
		all = MergeClients(ClientInput{Now: now, Tables: tb, Accounts: []ClientAccount{acct}})
		if all[0].Kind != "flat" || all[0].IP == "10.5.50.30" || all[0].LeaseStatus != "none" {
			t.Fatalf("host %q must not bind: %+v", host, all[0])
		}
	}
}

func TestMergeClientsHostNamePrefersInternetLease(t *testing.T) {
	now := time.Now().UTC()
	sticker, _ := store.CanonMAC("68:22:9F:12:7C:87")
	wan, _ := store.CanonMAC("68:22:9F:12:7C:88")
	mgmt, _ := store.CanonMAC("68:22:9F:12:7C:89")
	acct := ClientAccount{ID: "a1", Code: "AAA", Flat: "Flat 1", MAC: sticker, InSync: true}
	host := "atadevice68:22:9F:12:7C:87"
	wanL := LiveLease{IP: "10.5.50.10", MAC: wan, Host: host, Status: "bound", Server: "ftn-dhcp"}
	mgmtL := LiveLease{IP: "10.6.1.10", MAC: mgmt, Host: host, Status: "bound", Server: ONUMgmtDHCPServer}
	for name, leases := range map[string][]LiveLease{
		"mgmt first": {mgmtL, wanL},
		"wan first":  {wanL, mgmtL},
	} {
		all := MergeClients(ClientInput{Now: now, Tables: LiveTables{Leases: leases}, Accounts: []ClientAccount{acct}})
		if all[0].Kind != "flat" || all[0].IP != "10.5.50.10" {
			t.Fatalf("%s: flat IP = %q, want the internet lease 10.5.50.10", name, all[0].IP)
		}
	}
}

func TestMergeClientsGroupsONUByHostName(t *testing.T) {
	now := time.Now().UTC()
	label, _ := store.CanonMAC("68:22:9F:12:7C:87")
	svc, _ := store.CanonMAC("68:22:9F:12:7C:88")
	mgmt, _ := store.CanonMAC("68:22:9F:12:7C:89")
	host := "atadevice68:22:9F:12:7C:87"
	leases := []LiveLease{
		{IP: "10.6.1.10", MAC: mgmt, Host: host, Status: "bound", Server: ONUMgmtDHCPServer},
		{IP: "10.5.50.10", MAC: svc, Host: host, Status: "bound", Server: "ftn-dhcp"},
	}
	// The operator may have stored the label, service or mgmt MAC: all resolve to the same ONU.
	for name, stored := range map[string]string{"label": label, "service": svc, "mgmt": mgmt} {
		acct := ClientAccount{ID: "a1", Code: "AAA", Flat: "Flat 1", MAC: stored, InSync: true}
		all := MergeClients(ClientInput{Now: now, Tables: LiveTables{Leases: leases}, Accounts: []ClientAccount{acct}})
		if len(all) != 1 {
			t.Fatalf("%s: got %d clients, want 1 (no unregistered service/mgmt device): %+v", name, len(all), all)
		}
		c := all[0]
		if c.IP != "10.5.50.10" || c.LeaseStatus != "bound" {
			t.Fatalf("%s: ip=%q lease=%q, want internet lease 10.5.50.10 bound", name, c.IP, c.LeaseStatus)
		}
		if len(c.GroupMACs) != 1 || c.GroupMACs[0] != mgmt || len(c.GroupIPs) != 1 || c.GroupIPs[0] != "10.6.1.10" {
			t.Fatalf("%s: group = %v %v, want the mgmt lease", name, c.GroupMACs, c.GroupIPs)
		}
	}
}
