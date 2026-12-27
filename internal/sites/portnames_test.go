package sites

import (
	"context"
	"errors"
	"testing"
	"time"

	"ispbill/internal/routeros"
	"ispbill/internal/store"
)

func ifComment(m *routeros.Mock, port string) string {
	for _, r := range m.Table("/interface") {
		if r["name"] == port {
			return r["comment"]
		}
	}
	return "(no port)"
}

func (f *fixture) putOLT(t *testing.T, siteID, id, name, port string) {
	t.Helper()
	if err := f.st.Update(func(d *store.Data) error {
		d.Equipment[id] = store.Equipment{ID: id, Kind: store.KindOLT, Status: store.EqInstalled, Name: name, SiteID: siteID, RouterPort: port}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestOLTPortsCarryTheOLTsNames(t *testing.T) {
	f, s, m := cpRig(t, "ether5", 100)
	// As on the bench: the management VLANs on the OLT port hold addresses.
	for _, v := range [][2]string{{"vlan99-onu", "10.6.1.1/24"}, {"vlan98-olt", "10.7.1.1/29"}} {
		m.SeedRow("/interface", R{"name": v[0], "type": "vlan", "running": "true"})
		m.SeedRow("/interface/vlan", R{"name": v[0], "interface": "sfp-sfpplus1", "comment": "odin: mgmt"})
		m.SeedRow("/ip/address", R{"address": v[1], "interface": v[0], "comment": "odin: mgmt gateway"})
	}
	pass := func() { t.Helper(); f.m.EnsureCustomerPort(context.Background(), s.ID, true) }
	for _, r := range m.Table("/interface") { // a person's own comment
		if r["name"] == "ether4" {
			m.SetRow(context.Background(), "/interface", r[routeros.RowID], map[string]string{"comment": "to the roof"})
		}
	}
	f.putOLT(t, s.ID, "o1", "MgoneOLT1", "") // no port set: the only one, so it is on the OLT uplink
	f.putOLT(t, s.ID, "o2", "MgoneOLT2", "Ether3")
	f.putOLT(t, s.ID, "o3", "MgoneOLT3", "ether4")
	f.putOLT(t, s.ID, "o4", "Wrong OLT", "ether1") // the uplink is never written
	pass()
	want := func(port, c string) {
		t.Helper()
		if got := ifComment(m, port); got != c {
			t.Errorf("%s: comment %q, want %q", port, got, c)
		}
	}
	want("sfp-sfpplus1", "MgoneOLT1 [odin]")
	want("ether3", "MgoneOLT2 [odin]")
	want("ether4", "to the roof")
	want("ether1", "")
	want("ether5", "")
	m.ResetWrites()
	pass()
	if n := m.Writes(); n != 0 {
		t.Errorf("a second pass wrote %d times: %v", n, m.WrittenPaths())
	}
	// Renamed, and moved to another port: the old port loses the name.
	f.putOLT(t, s.ID, "o2", "Mgone OLT 2", "ether5")
	pass()
	want("ether3", "")
	want("ether5", "Mgone OLT 2 [odin]")
	if hasEvent(f, s.ID, "named ether5 Mgone OLT 2") == false {
		t.Error("no event")
	}
}

func TestOLTPortNameWithTwoOLTsWithoutAPort(t *testing.T) {
	d := &store.Data{Equipment: map[string]store.Equipment{
		"a": {ID: "a", Kind: store.KindOLT, SiteID: "s", Name: "A"}, "b": {ID: "b", Kind: store.KindOLT, SiteID: "s", Name: "B"}}}
	if got := oltPortNames(d, store.Site{ID: "s", OLTInterface: "ether3"}); len(got) != 0 {
		t.Errorf("guessed: %v", got)
	}
	d.Equipment["c"] = store.Equipment{ID: "c", Kind: store.KindOLT, SiteID: "s", Name: "Bl\u00f6ck \"1\"\n", RouterPort: "ether4"}
	if got := oltPortNames(d, store.Site{ID: "s", OLTInterface: "ether3"})["ether4"]; got != "Blck 1 [odin]" {
		t.Errorf("%q", got)
	}
}

func TestFixWriterPortNameAllowlist(t *testing.T) {
	w := &fixWriter{rt: routeros.NewMock(), wan: "ether1", portNames: map[string]string{"ether3": "A [odin]", "ether1": "A [odin]"}}
	try := func(name, comment string, diff map[string]string) error {
		return w.setRow(context.Background(), "/interface", routeros.Row{routeros.RowID: "*1", "name": name, "type": "ether", "comment": comment}, diff)
	}
	for what, err := range map[string]error{
		"another text":     try("ether3", "", map[string]string{"comment": "B [odin]"}),
		"a person's words": try("ether3", "mine", map[string]string{"comment": "A [odin]"}),
		"the uplink":       try("ether1", "", map[string]string{"comment": "A [odin]"}),
		"another port":     try("ether4", "", map[string]string{"comment": "A [odin]"}),
		"switching it off": try("ether3", "", map[string]string{"disabled": "yes"}),
		"a second value":   try("ether3", "", map[string]string{"comment": "A [odin]", "disabled": "yes"}),
	} {
		if !errors.Is(err, ErrFixNotAllowed) {
			t.Errorf("%s was allowed: %v", what, err)
		}
	}
}

// Saving an OLT writes the name and nothing else, and nothing at all while the automatic fixes are paused.
func TestNameOLTPortsWritesOnlyNames(t *testing.T) {
	f, s, m := cpRig(t, "ether5", 100)
	m.SeedRow("/interface", R{"name": "ether6", "type": "ether", "running": "true"}) // on, and not enabled by the owner
	f.putOLT(t, s.ID, "o1", "MgoneOLT1", "")
	off := func() bool { return isYes(rowNamed(m, "ether6")["disabled"]) }
	if err := f.m.SetAutoFixPause(s.ID, true, time.Time{}, "owner"); err != nil {
		t.Fatal(err)
	}
	f.m.NameOLTPorts(s.ID)
	f.m.cport.wg.Wait()
	if off() || ifComment(m, "sfp-sfpplus1") != "" {
		t.Error("wrote while paused")
	}
	if err := f.m.SetAutoFixPause(s.ID, false, time.Time{}, "owner"); err != nil {
		t.Fatal(err)
	}
	f.m.NameOLTPorts(s.ID)
	f.m.cport.wg.Wait()
	if off() || ifComment(m, "sfp-sfpplus1") != "MgoneOLT1 [odin]" {
		t.Errorf("off=%v comment=%q", off(), ifComment(m, "sfp-sfpplus1"))
	}
}

func rowNamed(m *routeros.Mock, name string) routeros.Row {
	for _, r := range m.Table("/interface") {
		if r["name"] == name {
			return r
		}
	}
	return nil
}
