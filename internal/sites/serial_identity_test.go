package sites

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"ispbill/internal/billing"
	"ispbill/internal/store"
)

func onuClassify(string) billing.DeviceClass {
	return billing.DeviceClass{Class: billing.ClassONU, Creatable: true}
}

func unregistered(all []Client) []Client {
	var out []Client
	for _, c := range all {
		if c.Kind == "unregistered" {
			out = append(out, c)
		}
	}
	return out
}

func noAta(t *testing.T, all []Client) {
	t.Helper()
	b, _ := json.Marshal(all)
	if strings.Contains(strings.ToLower(string(b)), "atadevice") {
		t.Fatalf("the clients view surfaces the ONU host-name: %s", b)
	}
}

// An ONU with no serial yet and no host-name at all: its service and mgmt MACs are MAC-near, so one row, read as
// awaiting TR-069 (never an atadevice name).
func TestONUCollapsesByMACNearWithoutSerialOrHostName(t *testing.T) {
	_, svc, mgmt := macs3(t)
	leases := []LiveLease{
		{IP: "10.6.1.10", MAC: mgmt, Status: "bound", Server: ONUMgmtDHCPServer},
		{IP: "10.5.50.10", MAC: svc, Status: "bound", Server: "ftn-dhcp"},
	}
	all := MergeClients(ClientInput{Now: time.Now().UTC(), Tables: LiveTables{Leases: leases}, Classify: onuClassify})
	u := unregistered(all)
	if len(u) != 1 {
		t.Fatalf("one ONU must be one row, got %d: %+v", len(u), u)
	}
	c := u[0]
	if c.MAC != svc || c.IP != "10.5.50.10" || len(c.GroupMACs) != 1 || c.GroupMACs[0] != mgmt || len(c.MACSet) != 2 {
		t.Fatalf("the customer-server lease must lead and carry the mgmt MAC: %+v", c)
	}
	if !c.AwaitingTR069 || c.Serial != "" || c.Identifier != svc || c.TR069State != "awaiting" {
		t.Fatalf("no serial yet: want MAC + awaiting TR-069, got %+v", c)
	}
	noAta(t, all)
}

// With the host-name label the row shows the label MAC (not the name); with a serial it shows the serial.
func TestUnregisteredONUIdentifierIsSerialElseLabelMAC(t *testing.T) {
	label, svc, mgmt := macs3(t)
	host := "atadevice" + label
	leases := []LiveLease{
		{IP: "10.6.1.10", MAC: mgmt, Host: host, Status: "bound", Server: ONUMgmtDHCPServer},
		{IP: "10.5.50.10", MAC: svc, Host: host, Status: "bound", Server: "ftn-dhcp"},
	}
	in := ClientInput{Now: time.Now().UTC(), Tables: LiveTables{Leases: leases}, Classify: onuClassify}
	all := MergeClients(in)
	if u := unregistered(all); len(u) != 1 || u[0].Identifier != label || !u[0].AwaitingTR069 || u[0].HostName != "" || u[0].LabelMAC != label {
		t.Fatalf("no serial: want the label MAC awaiting TR-069 and no host-name: %+v", u)
	}
	noAta(t, all)

	in.SerialOf = func(_ string, macs []string, lab string) (string, string) {
		if lab == label && len(macs) == 2 {
			return "VSOL00127C87", "known"
		}
		return "", "awaiting"
	}
	all = MergeClients(in)
	u := unregistered(all)
	if len(u) != 1 || u[0].Serial != "VSOL00127C87" || u[0].Identifier != "VSOL00127C87" || u[0].AwaitingTR069 || u[0].TR069State != "known" {
		t.Fatalf("with a serial the serial is the identifier: %+v", u)
	}
	noAta(t, all)
}

// Two different ONUs whose MACs are near each other are not folded when their labels differ.
func TestNearONUsWithDifferentLabelsStaySeparate(t *testing.T) {
	a, _ := store.CanonMAC("68:22:9F:12:7C:80")
	b, _ := store.CanonMAC("68:22:9F:12:7C:86")
	svcA, _ := MACPlus(a, 1)
	svcB, _ := MACPlus(b, 1)
	leases := []LiveLease{
		{IP: "10.5.50.10", MAC: svcA, Host: "atadevice" + a, Status: "bound", Server: "ftn-dhcp"},
		{IP: "10.5.50.11", MAC: svcB, Host: "atadevice" + b, Status: "bound", Server: "ftn-dhcp"},
	}
	all := MergeClients(ClientInput{Now: time.Now().UTC(), Tables: LiveTables{Leases: leases}, Classify: onuClassify})
	if u := unregistered(all); len(u) != 2 {
		t.Fatalf("two ONUs with their own labels must stay two rows, got %d", len(u))
	}
}

// A house's row: the TR-069 serial when known, else the label MAC awaiting TR-069; the data plane (lease -> subscriber)
// is the one the label group gave before.
func TestFlatIdentifierIsTheSerial(t *testing.T) {
	label, svc, mgmt := macs3(t)
	host := "atadevice" + label
	leases := []LiveLease{
		{IP: "10.6.1.10", MAC: mgmt, Host: host, Status: "bound", Server: ONUMgmtDHCPServer},
		{IP: "10.5.50.10", MAC: svc, Host: host, Status: "bound", Server: "ftn-dhcp"},
	}
	for name, serial := range map[string]string{"serial": "VSOL00127C87", "no serial": ""} {
		acct := ClientAccount{ID: "a1", Code: "AAA", Flat: "Flat 1", MAC: label, InSync: true, Serial: serial}
		all := MergeClients(ClientInput{Now: time.Now().UTC(), Tables: LiveTables{Leases: leases}, Accounts: []ClientAccount{acct}})
		if len(all) != 1 {
			t.Fatalf("%s: %d rows, want 1", name, len(all))
		}
		c := all[0]
		if c.IP != "10.5.50.10" || c.LeaseStatus != "bound" || len(c.GroupMACs) != 1 || c.GroupMACs[0] != mgmt {
			t.Fatalf("%s: data-plane grouping changed: %+v", name, c)
		}
		if c.HostName != "" {
			t.Fatalf("%s: host-name surfaced: %q", name, c.HostName)
		}
		if serial != "" && (c.Serial != serial || c.Identifier != serial || c.AwaitingTR069) {
			t.Fatalf("%s: identifier must be the serial: %+v", name, c)
		}
		if serial == "" && (c.Identifier != label || !c.AwaitingTR069) {
			t.Fatalf("%s: want label MAC awaiting TR-069: %+v", name, c)
		}
		noAta(t, all)
	}
}
