package sites

import (
	"testing"
	"time"

	"ispbill/internal/store"
)

func macs3(t *testing.T) (label, svc, mgmt string) {
	t.Helper()
	label, _ = store.CanonMAC("68:22:9F:12:7C:87")
	var ok1, ok2 bool
	svc, ok1 = MACPlus(label, 1)
	mgmt, ok2 = MACPlus(label, 2)
	if !ok1 || !ok2 || svc != "68:22:9F:12:7C:88" || mgmt != "68:22:9F:12:7C:89" {
		t.Fatalf("MACPlus: %q %q", svc, mgmt)
	}
	return
}

func TestMACPlus(t *testing.T) {
	if got, ok := MACPlus("00:00:00:00:00:FF", 1); !ok || got != "00:00:00:00:01:00" {
		t.Fatalf("carry: %q %v", got, ok)
	}
	if _, ok := MACPlus("FF:FF:FF:FF:FF:FF", 1); ok {
		t.Fatal("overflow accepted")
	}
	if _, ok := MACPlus("nope", 1); ok {
		t.Fatal("bad MAC accepted")
	}
}

// All three MACs of an ONU (label, +1, +2) share one host-name and resolve to the one flat, whichever
// anchors the account (own MAC, or only the serial-linked equipment's MAC).
func TestMACSetThreeMACsOneSubscriber(t *testing.T) {
	now := time.Now().UTC()
	label, svc, mgmt := macs3(t)
	host := "atadevice" + label
	leases := []LiveLease{
		{IP: "10.6.1.10", MAC: mgmt, Host: host, Status: "bound", Server: ONUMgmtDHCPServer},
		{IP: "10.5.50.10", MAC: svc, Host: host, Status: "bound", Server: "ftn-dhcp"},
		{IP: "10.5.50.11", MAC: label, Host: host, Status: "waiting", Server: "ftn-dhcp"},
	}
	for name, a := range map[string]ClientAccount{
		"own label":      {ID: "a1", Flat: "1", MAC: label},
		"own mgmt":       {ID: "a1", Flat: "1", MAC: mgmt},
		"serial anchors": {ID: "a1", Flat: "1", EquipmentID: "e1", AnchorMACs: []string{label}},
	} {
		all := MergeClients(ClientInput{Now: now, Tables: LiveTables{Leases: leases}, Accounts: []ClientAccount{a}})
		if len(all) != 1 || all[0].Kind != "flat" {
			t.Fatalf("%s: want exactly the one flat, got %+v", name, all)
		}
		c := all[0]
		set := NewMACSet(c.EquipmentID, nil, nil)
		set.MACs = c.MACSet
		for _, m := range []string{label, svc, mgmt} {
			if !set.Has(m) {
				t.Fatalf("%s: %s missing from MACSet %v", name, m, c.MACSet)
			}
		}
		if c.IP != "10.5.50.10" || c.LeaseStatus != "bound" {
			t.Fatalf("%s: ip=%q lease=%q", name, c.IP, c.LeaseStatus)
		}
		if name == "serial anchors" && c.EquipmentID != "e1" {
			t.Fatalf("set not keyed by the serial-linked equipment: %q", c.EquipmentID)
		}
	}
}

// A MAC that is in no ONU's set does not bind to any subscriber: it stays an unregistered device. A MAC
// numerically adjacent to the label but with no matching host-name is not guessed into the set either.
func TestMACSetForeignMACDoesNotBind(t *testing.T) {
	now := time.Now().UTC()
	label, svc, _ := macs3(t)
	plus3, _ := MACPlus(label, 3)
	other, _ := store.CanonMAC("AA:BB:CC:00:00:01")
	acct := ClientAccount{ID: "a1", Flat: "1", MAC: label, EquipmentID: "e1", AnchorMACs: []string{label}}
	leases := []LiveLease{
		{IP: "10.5.50.10", MAC: svc, Host: "atadevice" + label, Status: "bound", Server: "ftn-dhcp"},
		{IP: "10.5.50.20", MAC: other, Host: "atadevice" + other, Status: "bound", Server: "ftn-dhcp"}, // another ONU
		{IP: "10.5.50.21", MAC: plus3, Host: "laptop", Status: "bound", Server: "ftn-dhcp"},            // adjacent MAC, other host-name
	}
	all := MergeClients(ClientInput{Now: now, Tables: LiveTables{Leases: leases}, Accounts: []ClientAccount{acct}})
	var flat Client
	un := map[string]bool{}
	for _, c := range all {
		if c.Kind == "flat" {
			flat = c
		} else {
			un[c.MAC] = true
		}
	}
	if !un[other] || !un[plus3] || len(un) != 2 {
		t.Fatalf("foreign MACs must stay unregistered: %v", un)
	}
	for _, m := range flat.MACSet {
		if m == other || m == plus3 {
			t.Fatalf("foreign MAC %s in the flat's set %v", m, flat.MACSet)
		}
	}
	if flat.IP != "10.5.50.10" {
		t.Fatalf("flat ip = %q", flat.IP)
	}
}

// A fourth MAC (label+3, a later VLAN) under the same host-name joins the same subscriber with no other change.
func TestMACSetFourthMACJoins(t *testing.T) {
	now := time.Now().UTC()
	label, svc, mgmt := macs3(t)
	plus3, _ := MACPlus(label, 3)
	host := "atadevice" + label
	acct := ClientAccount{ID: "a1", Flat: "1", MAC: svc}
	leases := []LiveLease{
		{IP: "10.5.50.10", MAC: svc, Host: host, Status: "bound", Server: "ftn-dhcp"},
		{IP: "10.6.1.10", MAC: mgmt, Host: host, Status: "bound", Server: ONUMgmtDHCPServer},
		{IP: "10.7.1.10", MAC: plus3, Host: host, Status: "bound", Server: "iptv-dhcp"},
	}
	all := MergeClients(ClientInput{Now: now, Tables: LiveTables{Leases: leases}, Accounts: []ClientAccount{acct}})
	if len(all) != 1 {
		t.Fatalf("4th MAC listed as a new device: %+v", all)
	}
	set := MACSet{MACs: all[0].MACSet}
	if !set.Has(plus3) || !set.Has(mgmt) || !set.Has(svc) {
		t.Fatalf("MACSet %v lacks label+3", all[0].MACSet)
	}
	if len(all[0].GroupMACs) != 2 {
		t.Fatalf("group macs = %v, want mgmt and label+3", all[0].GroupMACs)
	}
}
