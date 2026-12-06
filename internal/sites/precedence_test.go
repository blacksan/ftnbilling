package sites

import (
	"testing"
	"time"

	"ispbill/internal/store"
)

func flatOf(t *testing.T, all []Client, id string) Client {
	t.Helper()
	for _, c := range all {
		if c.Kind == "flat" && c.AccountID == id {
			return c
		}
	}
	t.Fatalf("no flat for %s in %+v", id, all)
	return Client{}
}

// Two ONUs (groups A and B). The account's serial link points at A, but its account MAC is stale and belongs to
// B. The serial link wins: the flat is A's, B's MACs are not in its set.
func TestSerialLinkBeatsStaleAccountMAC(t *testing.T) {
	now := time.Now().UTC()
	labelA, svcA, _ := macs3(t)
	labelB, _ := store.CanonMAC("AA:BB:CC:00:10:00")
	svcB, _ := MACPlus(labelB, 1)
	leases := []LiveLease{
		{IP: "10.5.50.10", MAC: svcA, Host: "atadevice" + labelA, Status: "bound", Server: "ftn-dhcp"},
		{IP: "10.5.50.20", MAC: svcB, Host: "atadevice" + labelB, Status: "bound", Server: "ftn-dhcp"},
	}
	acct := ClientAccount{ID: "a1", Flat: "1", MAC: labelB, EquipmentID: "e1", AnchorMACs: []string{labelA}}
	all := MergeClients(ClientInput{Now: now, Tables: LiveTables{Leases: leases}, Accounts: []ClientAccount{acct}})
	c := flatOf(t, all, "a1")
	if c.IP != "10.5.50.10" || c.LabelMAC != labelA || c.HostName != "" {
		t.Fatalf("serial link must win: ip=%q label=%q host=%q (the ONU's own host-name is never surfaced)", c.IP, c.LabelMAC, c.HostName)
	}
	set := MACSet{MACs: c.MACSet}
	if !set.Has(labelA) || !set.Has(svcA) || set.Has(labelB) || set.Has(svcB) {
		t.Fatalf("MACSet %v must be A's only", c.MACSet)
	}
	if c.EquipmentID != "e1" {
		t.Fatalf("equipment = %q", c.EquipmentID)
	}
	if len(c.GroupIPs) != 0 && c.GroupIPs[0] == "10.5.50.20" {
		t.Fatalf("B's lease leaked into the group: %v", c.GroupIPs)
	}
}

// With no serial link the account MAC / host-name heuristic still resolves the group, as before.
func TestNoSerialLinkFallsBackToHeuristic(t *testing.T) {
	now := time.Now().UTC()
	labelB, _ := store.CanonMAC("AA:BB:CC:00:10:00")
	svcB, _ := MACPlus(labelB, 1)
	leases := []LiveLease{
		{IP: "10.5.50.20", MAC: svcB, Host: "atadevice" + labelB, Status: "bound", Server: "ftn-dhcp"},
	}
	acct := ClientAccount{ID: "a1", Flat: "1", MAC: labelB}
	all := MergeClients(ClientInput{Now: now, Tables: LiveTables{Leases: leases}, Accounts: []ClientAccount{acct}})
	c := flatOf(t, all, "a1")
	if c.IP != "10.5.50.20" || !(MACSet{MACs: c.MACSet}).Has(svcB) {
		t.Fatalf("heuristic fallback broken: ip=%q set=%v", c.IP, c.MACSet)
	}
}

// A linked account whose equipment presents no lease group yet keeps the heuristic (nothing to disagree with).
func TestSerialLinkWithoutLeasesKeepsHeuristic(t *testing.T) {
	now := time.Now().UTC()
	labelA, _, _ := macs3(t)
	labelB, _ := store.CanonMAC("AA:BB:CC:00:10:00")
	svcB, _ := MACPlus(labelB, 1)
	leases := []LiveLease{
		{IP: "10.5.50.20", MAC: svcB, Host: "atadevice" + labelB, Status: "bound", Server: "ftn-dhcp"},
	}
	acct := ClientAccount{ID: "a1", Flat: "1", MAC: labelB, EquipmentID: "e1", AnchorMACs: []string{labelA}}
	all := MergeClients(ClientInput{Now: now, Tables: LiveTables{Leases: leases}, Accounts: []ClientAccount{acct}})
	if c := flatOf(t, all, "a1"); c.IP != "10.5.50.20" {
		t.Fatalf("ip = %q", c.IP)
	}
}

// A plain exact-MAC account whose lease has no atadevice host-name is unaffected.
func TestPlainExactMACUnaffected(t *testing.T) {
	now := time.Now().UTC()
	mac, _ := store.CanonMAC("11:22:33:44:55:66")
	leases := []LiveLease{{IP: "10.5.50.30", MAC: mac, Host: "router", Status: "bound", Server: "ftn-dhcp"}}
	acct := ClientAccount{ID: "a1", Flat: "1", MAC: mac}
	all := MergeClients(ClientInput{Now: now, Tables: LiveTables{Leases: leases}, Accounts: []ClientAccount{acct}})
	c := flatOf(t, all, "a1")
	if c.IP != "10.5.50.30" || c.LeaseStatus != "bound" || c.HostName != "router" {
		t.Fatalf("exact-MAC match changed: %+v", c)
	}
}
