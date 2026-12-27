package billing

import (
	"testing"

	"ispbill/internal/routeros"
	"ispbill/internal/store"
)

// The two ONUs of the bench (27 Dec 2026): the label MAC is on the account, the internet WAN asks with label+1.
const (
	lab907, wan907, mng907 = "68:22:9F:12:7C:87", "68:22:9F:12:7C:88", "68:22:9F:12:7C:89"
	lab909, wan909         = "68:22:9F:12:7E:0F", "68:22:9F:12:7E:10"
	host907                = "atadevice68229F127C87"
	host909                = "atadevice68229F127E0F"
)

func dynLease(e *env, mac, ip, host, server string) {
	e.rt.SeedRow(pathLease, routeros.Row{"mac-address": mac, "active-mac-address": mac, "address": ip, "active-address": ip,
		"host-name": host, "status": "bound", "dynamic": "true", "server": server})
}

// dropLease removes the ONU's dynamic lease, as RouterOS does when it runs out.
func dropLease(t *testing.T, e *env, mac string) {
	t.Helper()
	for _, r := range e.rt.Table(pathLease) {
		if r["mac-address"] == mac && r["dynamic"] == "true" {
			if err := e.rt.RemoveRow(t.Context(), pathLease, r[routeros.RowID]); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func (e *env) staticLease(t *testing.T, a store.Account) routeros.Row {
	t.Helper()
	return find(t, e.rt.Table(pathLease), "comment", AcctComment(a.Code, a.Flat))
}

func TestHouseLeaseFollowsTheMACTheONUPresents(t *testing.T) {
	e := newEnv(t)
	h907, h909 := e.flat(t, "907", lab907), e.flat(t, "909", lab909)
	e.payAt(t, h907, "1 Day")
	e.payAt(t, h909, "1 Day")
	// A router set up earlier: the leases are on the label MACs, and nobody uses them.
	e.reconcile(t)
	if got := e.staticLease(t, e.get(h907))["mac-address"]; got != lab907 {
		t.Fatalf("with nothing seen the label MAC is used, got %s", got)
	}
	// The ONUs come up: walled range, WAN MACs, and the management WAN of one of them.
	dynLease(e, wan907, "10.5.50.59", host907, DHCPServerName)
	dynLease(e, wan909, "10.5.50.58", host909, DHCPServerName)
	dynLease(e, mng907, "10.6.1.20", host907, onuMgmtDHCPServer)
	e.reconcile(t)
	for _, c := range []struct {
		id         store.Account
		wan, label string
	}{{h907, wan907, lab907}, {h909, wan909, lab909}} {
		a := e.get(c.id)
		if a.MAC != c.label {
			t.Errorf("the account's MAC changed to %s", a.MAC)
		}
		if r := e.staticLease(t, a); r["mac-address"] != c.wan || r["address"] != a.IP {
			t.Errorf("house %s: lease %s -> %s, want %s -> %s", a.Unit, r["mac-address"], r["address"], c.wan, a.IP)
		}
		for _, r := range e.rt.Table(pathLease) {
			if r["mac-address"] == c.wan && r["dynamic"] == "true" {
				t.Errorf("house %s: the walled dynamic lease %s is still there", a.Unit, r["address"])
			}
		}
	}
	if len(rowsBy(e.rt.Table(pathLease), "mac-address", mng907)) != 1 {
		t.Error("the management lease was touched")
	}
	// No ONU MAC of a house is listed as a new device.
	e.st.View(func(d *store.Data) {
		for _, m := range []string{wan907, wan909} {
			if dv, ok := d.Devices[store.DeviceKey(e.site, m)]; ok {
				t.Errorf("%s is listed as a device: %+v", m, dv)
			}
		}
	})
	if n := e.pass(t); n != 0 {
		t.Errorf("the next pass wrote %d times", n)
	}
}

// Switched off, the ONU has no live lease: the row stays on the MAC it used, it does not flip back to the label.
func TestHouseLeaseKeepsTheONUsMACWhileItIsOff(t *testing.T) {
	e := newEnv(t)
	id := e.flat(t, "907", lab907)
	e.payAt(t, id, "1 Day")
	dynLease(e, wan907, "10.5.50.59", host907, DHCPServerName)
	e.reconcile(t)
	dropLease(t, e, wan907)
	if n := e.pass(t); n != 0 {
		t.Errorf("wrote %d times with the ONU off", n)
	}
	if got := e.staticLease(t, e.get(id))["mac-address"]; got != wan907 {
		t.Errorf("the lease went back to %s", got)
	}
}

// Nothing but the ONU's own label in the host-name moves a lease.
func TestHouseLeaseIsNotMovedByANeighbour(t *testing.T) {
	for name, seed := range map[string]func(e *env){
		"a near MAC with no host-name":        func(e *env) { dynLease(e, wan907, "10.5.50.59", "", DHCPServerName) },
		"a near MAC with another label":       func(e *env) { dynLease(e, wan907, "10.5.50.59", host909, DHCPServerName) },
		"this label from an unrelated MAC":    func(e *env) { dynLease(e, "AA:BB:CC:00:00:01", "10.5.50.59", host907, DHCPServerName) },
		"this label on the management server": func(e *env) { dynLease(e, mng907, "10.6.1.20", host907, onuMgmtDHCPServer) },
	} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			id := e.flat(t, "907", lab907)
			e.payAt(t, id, "1 Day")
			seed(e)
			e.reconcile(t)
			if got := e.staticLease(t, e.get(id))["mac-address"]; got != lab907 {
				t.Errorf("lease moved to %s", got)
			}
		})
	}
}

// Two ONUs with labels one apart: the MAC that is the neighbour's label is never taken for this house.
func TestHouseLeaseNeverTakesAnotherONUsLabel(t *testing.T) {
	e := newEnv(t)
	a, b := e.flat(t, "907", lab907), e.flat(t, "908", wan907)
	e.payAt(t, a, "1 Day")
	e.payAt(t, b, "1 Day")
	dynLease(e, wan907, "10.5.50.59", host907, DHCPServerName)
	e.reconcile(t)
	if got := e.staticLease(t, e.get(a))["mac-address"]; got != lab907 {
		t.Errorf("907 got %s", got)
	}
	if got := e.staticLease(t, e.get(b))["mac-address"]; got != wan907 {
		t.Errorf("908 got %s", got)
	}
}

// A device that borrowed the ONU's next MAC and its host-name while it was off loses the house when the ONU is back.
func TestHouseLeaseComesBackToTheONU(t *testing.T) {
	e := newEnv(t)
	a := e.flat(t, "907", lab907)
	e.payAt(t, a, "1 Day")
	dynLease(e, wan907, "10.5.50.59", host907, DHCPServerName)
	e.reconcile(t)
	dropLease(t, e, wan907)
	dynLease(e, mng907, "10.5.50.57", host907, DHCPServerName)
	e.reconcile(t)
	dynLease(e, wan907, "10.5.50.59", host907, DHCPServerName)
	e.reconcile(t)
	if got := e.staticLease(t, e.get(a))["mac-address"]; got != wan907 {
		t.Errorf("the house stays on %s", got)
	}
}

// The choice does not depend on the order of the router's rows, and a clone of the label MAC does not take a house online.
func TestServiceMACDoesNotDependOnRowOrder(t *testing.T) {
	labels := map[string]bool{lab907: true, lab909: true}
	for _, c := range []struct {
		live []string
		want string
	}{
		{[]string{lab907, wan907}, wan907}, {[]string{wan907, lab907}, wan907},
		{[]string{mng907, wan907}, wan907}, {[]string{wan907, mng907}, wan907},
		{[]string{lab907}, lab907}, {[]string{mng907}, mng907},
		{[]string{"68:22:9F:12:7C:8A"}, ""}, {[]string{"68:22:9F:12:7C:86"}, ""}, {nil, ""},
	} {
		if got := pickServiceMAC(lab907, c.live, nil, labels); got != c.want {
			t.Errorf("%v: %q, want %q", c.live, got, c.want)
		}
	}
}

// The bench order: the ONU was seen (and listed as a new device) before the house was made.
func TestHouseONULeavesTheNewDevices(t *testing.T) {
	e := newEnv(t)
	dynLease(e, wan907, "10.5.50.59", host907, DHCPServerName)
	e.reconcile(t)
	listed := func() (ok bool) {
		e.st.View(func(d *store.Data) { _, ok = d.Devices[store.DeviceKey(e.site, wan907)] })
		return ok
	}
	if !listed() {
		t.Fatal("the ONU is not listed before it has a house")
	}
	a := e.flat(t, "907", lab907)
	e.payAt(t, a, "1 Day")
	e.reconcile(t)
	if listed() {
		t.Error("a house's own ONU is still offered as a new device")
	}
}
