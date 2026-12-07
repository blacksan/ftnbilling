package olt

import (
	"context"
	"strings"
	"testing"
	"time"

	"ispbill/internal/store"
)

const (
	bootSerial   = "VSOL99999999"
	mngLineStart = "tr069_mng enable acs_server url http://10.99.0.1:7547/ username " + testACSUser + " password " + testACSPass
)

// bootEnv is an env with provisioning on, an ACS and the bootstrap on.
func bootEnv(t *testing.T, running string) *env {
	t.Helper()
	e := newEnv(t)
	e.withACS()
	e.svc.o.TR069Bootstrap = true
	e.f.SetRunning(running)
	e.enable(t)
	return e
}

type tally struct{ equipment, onus, accounts int }

func (e *env) counts() tally {
	var c tally
	e.st.View(func(d *store.Data) { c = tally{len(d.Equipment), len(d.ONUs), len(d.Accounts)} })
	return c
}

func (e *env) writes() []string {
	var w []string
	for _, l := range e.f.Lines() {
		if writeLine(l) {
			w = append(w, l)
		}
	}
	return w
}

func (e *env) poll(t *testing.T) {
	t.Helper()
	if err := e.svc.Poll(context.Background(), oltID, true); err != nil {
		t.Fatal(err)
	}
}

// An ONU the OLT finds that is not in the inventory is authorised with the full per-ONU config (both WANs and tr069_mng),
// creates no inventory item or customer record, and a second pass sends nothing.
func TestBootstrapAuthorisesUnknownONUWithFullConfig(t *testing.T) {
	e := bootEnv(t, base)
	e.f.AutoFind = [][2]string{{"1", bootSerial}}
	before := e.counts()
	e.poll(t)
	joined := strings.Join(e.f.Lines(), "\n")
	for _, want := range []string{
		"onu add 1 profile default sn " + bootSerial,
		"onu 1 profile line name line_hgu", "onu 1 profile srv name srv_hgu",
		"onu 1 pri wan_adv index 1 route mode internet mtu 1500", "onu 1 pri wan_adv index 1 vlan tag wan_vlan 100 0 qos enable",
		"onu 1 pri wan_adv index 2 route mode tr069", "onu 1 pri wan_adv index 2 vlan tag wan_vlan 99 0",
		"onu 1 pri " + mngLineStart + " certificate disable inform enable inform_interval 300",
		"write",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("missing %q in\n%s", Redact(want), Redact(joined))
		}
	}
	if strings.Contains(joined, "desc") {
		t.Errorf("a not-yet-customer ONU was given a description:\n%s", Redact(joined))
	}
	if after := e.counts(); after != before {
		t.Fatalf("the bootstrap changed the inventory/customer records: %+v -> %+v", before, after)
	}
	st := e.state()
	if len(st.Backups) == 0 || st.Backups[0].Why != "before automatic ONU add" {
		t.Errorf("no backup before the write: %+v", st.Backups)
	}
	found := false
	for _, f := range st.Found {
		if f.Serial == bootSerial {
			found = true
			if f.Verdict != store.OLTFoundAdded || f.EquipmentID != "" {
				t.Errorf("found entry: %+v", f)
			}
		}
	}
	if !found {
		t.Error("the found ONU is not listed")
	}
	if !strings.Contains(e.alertText(), "TR-069 bootstrap") {
		t.Errorf("no alert about the bootstrap add:\n%s", e.alertText())
	}
	e.noSecretsAnywhere(t, e.auditText(), e.alertText())

	// Idempotent: the ONU is on the OLT with its tr069_mng now (the fake still lists it as found): nothing is sent again.
	e.f.Reset()
	e.poll(t)
	if w := e.writes(); len(w) != 0 {
		t.Fatalf("a second pass wrote again: %v", Redact(strings.Join(w, "\n")))
	}
}

// An ONU that is authorised already but lacks tr069_mng (the bench's ONU 2) gets exactly that line, nothing else (no
// profile bind, no WAN); the ONU that has it (ONU 1) is left alone; a second pass sends nothing.
func TestBootstrapTopsUpOnlyTheMissingTR069Mng(t *testing.T) {
	running := base + "interface gpon 0/1\n" +
		"  onu add 1 profile default sn VSOL00127e0f\n" +
		"  onu 1 profile line name line_hgu\n  onu 1 profile srv name srv_hgu\n" +
		"  onu 1 pri wan_adv add route\n  onu 1 pri wan_adv index 1 route mode internet mtu 1500\n" +
		"  onu 1 pri wan_adv add route\n  onu 1 pri wan_adv index 2 route mode tr069\n" +
		"  onu 1 pri " + mngLineStart + " certificate disable inform enable inform_interval 300 reverse_connection username " + testACSUser + " password " + testACSPass + "\n" +
		"  onu add 2 profile default sn VSOL00127c87\n" +
		"  onu 2 pri wan_adv add route\n  onu 2 pri wan_adv index 2 route mode tr069\n  onu 2 pri wan_adv index 2 vlan tag wan_vlan 99 0\n"
	e := bootEnv(t, running)
	before := e.counts()
	e.poll(t)
	w := e.writes()
	var onuLines []string
	for _, l := range w {
		if strings.HasPrefix(l, "onu ") {
			onuLines = append(onuLines, l)
		}
	}
	if len(onuLines) != 1 || !strings.HasPrefix(onuLines[0], "onu 2 pri "+mngLineStart) {
		t.Fatalf("want exactly the tr069_mng line of ONU 2, got:\n%s", Redact(strings.Join(onuLines, "\n")))
	}
	if strings.Contains(strings.Join(w, "\n"), "profile line name") || strings.Contains(strings.Join(w, "\n"), "onu add") {
		t.Fatalf("a profile bind or an add was sent for an ONU the server does not own:\n%s", Redact(strings.Join(w, "\n")))
	}
	if e.counts() != before {
		t.Fatal("the top-up changed the inventory/customer records")
	}
	e.f.Reset()
	e.poll(t)
	if w := e.writes(); len(w) != 0 {
		t.Fatalf("a second pass wrote again: %v", Redact(strings.Join(w, "\n")))
	}
}

// An authorised ONU with no WAN of any kind is not guessed at.
func TestBootstrapLeavesAnONUWithNoWANAlone(t *testing.T) {
	e := bootEnv(t, base+"interface gpon 0/1\n  onu add 5 profile default sn VSOL00127c99\n")
	e.poll(t)
	if w := e.writes(); len(w) != 0 {
		t.Fatalf("wrote: %v", Redact(strings.Join(w, "\n")))
	}
}

// Nothing happens with no ACS, with an ACS login the OLT line cannot carry, or with the flag off.
func TestBootstrapNoOpWithoutACSOrWithFlagOff(t *testing.T) {
	cases := map[string]func(e *env){
		"no ACS": func(e *env) { e.svc.o.ACS = func() *ACS { return nil } },
		"invalid ACS": func(e *env) {
			e.svc.o.ACS = func() *ACS { return &ACS{URL: "http://10.99.0.1:7547/", User: "a b", Pass: "x", InformSeconds: 300} }
		},
		"flag off": func(e *env) { e.svc.o.TR069Bootstrap = false },
	}
	for name, mod := range cases {
		t.Run(name, func(t *testing.T) {
			e := bootEnv(t, base+"interface gpon 0/1\n  onu add 2 profile default sn VSOL00127c87\n  onu 2 pri wan_adv add route\n  onu 2 pri wan_adv index 2 route mode tr069\n")
			mod(e)
			e.f.AutoFind = [][2]string{{"1", bootSerial}}
			before := e.counts()
			e.poll(t)
			if w := e.writes(); len(w) != 0 {
				t.Fatalf("%s: wrote %v", name, Redact(strings.Join(w, "\n")))
			}
			if e.counts() != before {
				t.Fatalf("%s: records changed", name)
			}
		})
	}
}

// The router has no ONU management network (no VLAN 99): an ONU would be authorised with no TR-069 lines, so nothing is added.
func TestBootstrapNeedsTheManagementVLAN(t *testing.T) {
	e := bootEnv(t, base)
	_ = e.st.Update(func(d *store.Data) error {
		s := d.Sites[siteID]
		s.ONUMgmtN = 0
		d.Sites[siteID] = s
		return nil
	})
	e.f.AutoFind = [][2]string{{"1", bootSerial}}
	e.poll(t)
	if w := e.writes(); len(w) != 0 {
		t.Fatalf("wrote: %v", Redact(strings.Join(w, "\n")))
	}
}

// The retry wait of the found list is honoured: a candidate tried a minute ago waits; after the wait it is authorised.
func TestBootstrapHonoursTheRetryWait(t *testing.T) {
	e := bootEnv(t, base)
	e.f.AutoFind = [][2]string{{"1", bootSerial}}
	now := time.Now()
	if err := e.svc.upd(oltID, func(d *store.Data, eq store.Equipment, st *store.OLTState) {
		st.Found = []store.OLTFound{{PON: 1, Serial: bootSerial, FirstSeen: now, LastSeen: now, Verdict: store.OLTFoundFailed, TriedAt: now.Add(-time.Minute)}}
	}); err != nil {
		t.Fatal(err)
	}
	e.poll(t)
	if w := e.writes(); len(w) != 0 {
		t.Fatalf("tried again inside the wait: %v", Redact(strings.Join(w, "\n")))
	}
	e.svc.o.Now = func() time.Time { return now.Add(bootstrapRetry + time.Minute) }
	e.poll(t)
	if !strings.Contains(strings.Join(e.f.Lines(), "\n"), "onu add 1 profile default sn "+bootSerial) {
		t.Fatalf("not authorised after the wait:\n%s", Redact(strings.Join(e.f.Lines(), "\n")))
	}
}

// Only a box that is stock in the inventory (not given to a house, not on an OLT) is taken in as a bootstrap ONU; a box that
// belongs to a house on another PON stays held, as before. The stock item's record is not touched by the add.
func TestBootstrapTakesStockBoxesNotHousedOnes(t *testing.T) {
	e := bootEnv(t, base)
	e.f.AutoFind = [][2]string{{"1", "VSOL00000003"}, {"1", "VSOL00000002"}}
	before := e.counts()
	var stock store.Equipment
	e.st.View(func(d *store.Data) { stock = d.Equipment["ont3"] })
	e.poll(t)
	adds := strings.Join(addLines(e.f.Lines()), "\n")
	if !strings.Contains(adds, "sn VSOL00000003") || strings.Contains(adds, "VSOL00000002") {
		t.Fatalf("adds:\n%s", adds)
	}
	var after store.Equipment
	e.st.View(func(d *store.Data) { after = d.Equipment["ont3"] })
	if after.OLTID != "" || after.AccountID != "" || after.OnuID != 0 || after.PONPort != stock.PONPort {
		t.Fatalf("the stock item was changed by the bootstrap: %+v", after)
	}
	if e.counts() != before {
		t.Fatal("records created")
	}
}

// A retired item's serial is never brought back by the bootstrap.
func TestBootstrapSkipsRetiredSerials(t *testing.T) {
	e := bootEnv(t, base)
	_ = e.st.Update(func(d *store.Data) error {
		d.Equipment["ont9"] = store.Equipment{ID: "ont9", Kind: store.KindONT, Serial: bootSerial, Status: store.EqRetired}
		return nil
	})
	e.f.AutoFind = [][2]string{{"1", bootSerial}}
	e.poll(t)
	if w := e.writes(); len(w) != 0 {
		t.Fatalf("wrote: %v", Redact(strings.Join(w, "\n")))
	}
}

// A ready (housed) ONU still goes through the normal path, with its description, next to a bootstrap ONU.
func TestBootstrapAlongsideAReadyONU(t *testing.T) {
	e := bootEnv(t, base)
	e.f.AutoFind = [][2]string{{"1", "VSOL00000001"}, {"1", bootSerial}}
	e.poll(t)
	joined := strings.Join(e.f.Lines(), "\n")
	for _, want := range []string{"onu add 1 profile default sn VSOL00000001", "onu 1 desc Maple_Gardens_A1", "onu add 2 profile default sn " + bootSerial, "onu 2 pri wan_adv index 2 route mode tr069"} {
		if !strings.Contains(joined, want) {
			t.Errorf("missing %q in\n%s", want, Redact(joined))
		}
	}
	if strings.Contains(joined, "onu 2 desc") {
		t.Errorf("the bootstrap ONU got a description:\n%s", Redact(joined))
	}
}
