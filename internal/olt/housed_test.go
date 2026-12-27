package olt

import (
	"errors"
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
	// The commit of the WANs that are there and that line: no profile bind on an ONU that is in service.
	if len(onu) != 2 || onu[0] != "onu 1 pri wan_adv commit" || !strings.HasPrefix(onu[1], "onu 1 pri "+mngLineStart) {
		t.Fatalf("want exactly the commit and the tr069_mng line, got:\n%s", Redact(strings.Join(onu, "\n")))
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
		if !ok || !v.OneCable || v.VLAN != 98 || len(v.Steps) < 5 || v.Steps[0].State != "ok" {
			t.Errorf("port %q: %+v", port, v)
		}
		for _, st := range v.Steps {
			if st.Label != "Cable and port" && st.Label != "Credentials" && st.State == "ok" {
				t.Errorf("port %q: %s says done and nothing was checked", port, st.Label)
			}
		}
		if err := e.svc.StartCheck(oltID, "owner"); !errors.Is(err, ErrOneCable) {
			t.Errorf("port %q: check now: %v", port, err)
		}
	}
}

// An ONU the OLT refuses does not keep its neighbour from getting its line, and is tried less and less often.
func TestARefusedONUDoesNotBlockTheOthers(t *testing.T) {
	two := house1 + strings.ReplaceAll(strings.ReplaceAll(strings.TrimPrefix(house1, "interface gpon 0/1\n"), "VSOL00000001", "VSOL00000002"), "onu 1 ", "onu 2 ")
	two = strings.ReplaceAll(two, "onu add 1 profile default sn VSOL00000002", "onu add 2 profile default sn VSOL00000002")
	e := bootEnv(t, base+two)
	e.placeONT1(t)
	if err := e.st.Update(func(d *store.Data) error {
		x := d.Equipment["ont2"]
		x.OLTID, x.PONPort, x.OnuID = oltID, 1, 2
		d.Equipment["ont2"] = x
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	e.f.FailOn = "onu 1 pri tr069_mng"
	e.poll(t)
	sent := func(id string) (n int) {
		for _, l := range e.writes() {
			if strings.HasPrefix(l, "onu "+id+" pri tr069_mng") {
				n++
			}
		}
		return n
	}
	if sent("2") != 1 {
		t.Fatalf("ONU 2 did not get its line:\n%s", Redact(strings.Join(e.writes(), "\n")))
	}
	k := bootKey(oltID, 1, "VSOL00000001")
	first := e.svc.bootTried[k]
	e.svc.backOffTopups(oltID, []DesiredONU{{PON: 1, Serial: "VSOL00000001"}})
	if !e.svc.bootTried[k].After(first.Add(bootstrapRetry / 2)) {
		t.Errorf("the wait did not grow: %v then %v", first, e.svc.bootTried[k])
	}
	e.f.Reset()
	e.poll(t)
	if w := e.writes(); len(w) != 0 {
		t.Errorf("wrote again before the wait was over: %v", len(w))
	}
}
