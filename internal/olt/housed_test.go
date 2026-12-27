package olt

import (
	"strings"
	"testing"

	"ispbill/internal/store"
)

// house1 is the bench case of 27 Dec 2026: an ONU that belongs to a house, authorised by hand with a TR-069 WAN but no
// tr069_mng line.
const house1 = "interface gpon 0/1\n  onu add 1 profile default sn VSOL00000001\n" +
	"  onu 1 pri wan_adv add route\n  onu 1 pri wan_adv index 1 route mode internet mtu 1500\n" +
	"  onu 1 pri wan_adv add route\n  onu 1 pri wan_adv index 2 route mode tr069\n  onu 1 pri wan_adv index 2 vlan tag wan_vlan 99 0\n"

func (e *env) placeONT1(t *testing.T) {
	t.Helper()
	if err := e.st.Update(func(d *store.Data) error {
		x := d.Equipment["ont1"]
		x.OLTID, x.PONPort, x.OnuID = oltID, 1, 1
		d.Equipment["ont1"] = x
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestAHousesONUGetsItsMissingTR069Line(t *testing.T) {
	e := bootEnv(t, base+house1)
	e.placeONT1(t)
	e.poll(t)
	var onu []string
	for _, l := range e.writes() {
		if strings.HasPrefix(l, "onu ") {
			onu = append(onu, l)
		}
	}
	// Exactly that line: no profile bind on an ONU that is in service.
	if len(onu) != 1 || !strings.HasPrefix(onu[0], "onu 1 pri "+mngLineStart) {
		t.Fatalf("want exactly the tr069_mng line, got:\n%s", Redact(strings.Join(onu, "\n")))
	}
	e.f.Reset()
	e.poll(t)
	if w := e.writes(); len(w) != 0 {
		t.Fatalf("a second pass wrote again: %s", Redact(strings.Join(w, "\n")))
	}
}

func TestAHousesONUIsLeftAlone(t *testing.T) {
	t.Run("no WAN of its own", func(t *testing.T) {
		e := bootEnv(t, base+"interface gpon 0/1\n  onu add 1 profile default sn VSOL00000001\n")
		e.placeONT1(t)
		e.poll(t)
		if w := e.writes(); len(w) != 0 {
			t.Fatalf("wrote: %s", Redact(strings.Join(w, "\n")))
		}
	})
	t.Run("provisioning off", func(t *testing.T) {
		e := bootEnv(t, base+house1)
		e.placeONT1(t)
		if err := e.svc.SetProvisioning(oltID, false, "owner"); err != nil {
			t.Fatal(err)
		}
		e.poll(t)
		if w := e.writes(); len(w) != 0 {
			t.Fatalf("wrote: %s", Redact(strings.Join(w, "\n")))
		}
	})
}

// One cable: the OLT's address is in the router's OLT network, so the plan manages it on VLAN 98 over the uplink even though
// the router still has an OLT management port.
func TestPlanUsesVLAN98WhenTheOLTsAddressIsThere(t *testing.T) {
	e := newEnv(t)
	var in, out Desired
	e.st.View(func(d *store.Data) {
		s := d.Sites[siteID]
		s.OLTMgmtPort = "ether6"
		d.Sites[siteID] = s
		o := d.Equipment[oltID]
		o.MgmtIP = "10.7.1.2"
		s.ONUMgmtN = 1
		d.Sites[siteID] = s
		in, _, _ = BuildDesired(d, o, e.state(), nil, nil, false, VSOL(), nil)
		o.MgmtIP = "192.168.8.200"
		out, _, _ = BuildDesired(d, o, e.state(), nil, nil, false, VSOL(), nil)
	})
	if in.MgmtVLAN != store.DefaultOLTMgmtVLAN || in.MgmtIP != "10.7.1.2" || in.MgmtGateway != "10.7.1.1" {
		t.Errorf("one cable: %+v", in)
	}
	if out.MgmtVLAN != 0 || out.MgmtIP != "" {
		t.Errorf("factory address on the management port: %+v", out)
	}
}

// The adoption checklist of a one-cable OLT asks for no second port, with or without the role on the router.
func TestAdoptViewOfAOneCableOLT(t *testing.T) {
	for _, port := range []string{"", "ether6"} {
		e := newEnv(t)
		if err := e.st.Update(func(d *store.Data) error {
			s := d.Sites[siteID]
			s.ONUMgmtN, s.OLTMgmtPort = 1, port
			d.Sites[siteID] = s
			o := d.Equipment[oltID]
			o.MgmtIP = "10.7.1.2"
			d.Equipment[oltID] = o
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		v, ok := e.svc.AdoptView(oltID)
		if !ok || !v.OneCable || v.VLAN != 98 || len(v.Steps) != 1 || v.Steps[0].State != "ok" {
			t.Errorf("port %q: %+v", port, v)
		}
	}
}
