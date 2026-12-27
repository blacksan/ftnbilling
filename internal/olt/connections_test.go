package olt

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"ispbill/internal/store"
)

// The bench, 27 Dec 2026: the OLT answers the WAN lines of an ONU that is not online as fine and drops them, so they are
// sent once the ONU is online, and committed.

func priLines(l []string) []string {
	var out []string
	for _, x := range l {
		if strings.HasPrefix(x, "onu 1 pri ") {
			out = append(out, x)
		}
	}
	return out
}

func newONUEnv(t *testing.T, looks int) *env {
	t.Helper()
	e := bootEnv(t, base)
	e.svc.o.OnlineEvery, e.svc.o.OnlineWait = time.Millisecond, 30*time.Second
	e.f.AutoFind = [][2]string{{"1", "VSOL00000001"}}
	e.f.Offline = map[string]int{"VSOL00000001": looks}
	return e
}

func TestNewONUsConnectionsWaitUntilItIsOnline(t *testing.T) {
	e := newONUEnv(t, 3)
	e.poll(t)
	run := e.f.Running()
	for _, want := range []string{"onu 1 pri wan_adv index 1 route mode internet mtu 1500", "onu 1 pri wan_adv index 2 route mode tr069", "onu 1 pri tr069_mng enable"} {
		if !strings.Contains(run, want) {
			t.Errorf("the OLT did not keep %q", want)
		}
	}
	l := priLines(e.f.Lines())
	if n := len(l); n < 2 || l[n-2] != "onu 1 pri wan_adv commit" {
		t.Fatalf("no commit after the WANs: %s", Redact(strings.Join(l, "\n")))
	}
	e.f.AutoFind = nil
	e.f.Reset()
	e.poll(t)
	if w := e.writes(); len(w) != 0 {
		t.Fatalf("a second pass wrote again: %s", Redact(strings.Join(w, "\n")))
	}
}

func TestAnONUThatStaysOfflineGetsItsConnectionsLater(t *testing.T) {
	for _, boot := range []bool{true, false} {
		t.Run(fmt.Sprintf("bootstrap %v", boot), func(t *testing.T) { laterONU(t, boot) })
	}
}

func laterONU(t *testing.T, boot bool) {
	e := newONUEnv(t, -1)
	e.svc.o.TR069Bootstrap = boot
	e.svc.o.OnlineWait = 10 * time.Millisecond
	e.poll(t)
	joined := strings.Join(e.f.Lines(), "\n")
	if !strings.Contains(joined, "onu add 1 ") || len(priLines(e.f.Lines())) != 0 {
		t.Fatalf("want the ONU authorised and no connection line sent:\n%s", Redact(joined))
	}
	// still switched off: nothing is written, however often it is polled
	e.f.AutoFind = nil
	e.f.Reset()
	e.poll(t)
	e.poll(t)
	if w := e.writes(); len(w) != 0 {
		t.Fatalf("wrote to an offline ONU: %s", Redact(strings.Join(w, "\n")))
	}
	// online: the next poll sends all of it
	e.f.Offline = nil
	e.poll(t)
	if run := e.f.Running(); !strings.Contains(run, "onu 1 pri wan_adv index 1 route mode internet") || !strings.Contains(run, "onu 1 pri tr069_mng enable") {
		t.Fatalf("its connections were not sent once it was online:\n%s", Redact(run))
	}
	e.poll(t)
	if p := e.state().Settings.Pending; len(p) != 0 {
		t.Fatalf("still pending: %v", p)
	}
}

// The state table lists an ONU that waits for authorisation under a temporary id: that is not its place.
func TestTemporaryIDOfAWaitingONUIsNoPlacement(t *testing.T) {
	e := newEnv(t)
	e.svc.record(oltID, pollResult{onus: ontRows("VSOL00000001", 63), found: []Found{{PON: 1, Serial: "VSOL00000001"}}})
	if eq := e.ont1(); eq.OnuID == 63 {
		t.Fatalf("placed at the temporary id: %+v", eq)
	}
	e.svc.record(oltID, pollResult{onus: ontRows("VSOL00000001", 2)})
	if eq := e.ont1(); eq.OnuID != 2 || eq.PONPort != 1 {
		t.Fatalf("not placed: %+v", eq)
	}
}

func ontRows(serial string, id int) []store.OLTONU {
	return []store.OLTONU{{PON: 1, ID: id, Serial: serial, State: "syncmib"}}
}

func (e *env) ont1() (eq store.Equipment) {
	e.st.View(func(d *store.Data) { eq = d.Equipment["ont1"] })
	return eq
}

const (
	own1  = "  onu %d profile line name line_hgu\n  onu %d profile srv name srv_hgu\n"
	wan1a = "  onu 1 pri wan_adv add route\n  onu 1 pri wan_adv index 1 route mode internet mtu 1500\n"
	wan1b = "  onu 1 pri wan_adv index 1 route ipv4 dhcp nat enable\n  onu 1 pri wan_adv index 1 vlan tag wan_vlan 100 0 qos enable\n" +
		"  onu 1 pri wan_adv index 1 bind lan lan1 lan2 lan3 lan4\n  onu 1 pri wan_adv index 1 bind ssid ssid1\n"
	wan2 = "  onu 1 pri wan_adv add route\n  onu 1 pri wan_adv index 2 route mode tr069\n  onu 1 pri wan_adv index 2 route ipv4 dhcp\n  onu 1 pri wan_adv index 2 vlan tag wan_vlan 99 0\n"
)

func ownONU(id int, serial string) string {
	return fmt.Sprintf("  onu add %d profile default sn %s\n"+own1, id, serial, id, id)
}

// A set that was cut short is finished from where it stopped, and always committed.
func TestAPartlySentSetIsFinished(t *testing.T) {
	for name, tc := range map[string]struct {
		have string
		want []string
	}{
		"after the first line of WAN 1": {wan1a, []string{"index 1 vlan tag wan_vlan 100", "index 1 bind lan", "add route", "index 2 route mode tr069", "wan_adv commit", "tr069_mng enable"}},
		"before the commit":             {wan1a + wan1b + wan2, []string{"wan_adv commit", "tr069_mng enable"}},
	} {
		t.Run(name, func(t *testing.T) {
			e := bootEnv(t, base+"interface gpon 0/1\n"+ownONU(1, "VSOL00000001")+tc.have)
			e.placeONT1(t)
			e.poll(t)
			l := priLines(e.writes())
			got := strings.Join(l, "\n")
			for _, w := range tc.want {
				if !strings.Contains(got, w) {
					t.Errorf("not sent: %s\n%s", w, Redact(got))
				}
			}
			if strings.Contains(got, "index 1 route mode") || strings.Count(got, "add route") > 1 {
				t.Errorf("sent again what was there:\n%s", Redact(got))
			}
			e.f.Reset()
			e.poll(t)
			if w := e.writes(); len(w) != 0 {
				t.Errorf("wrote again: %s", Redact(strings.Join(w, "\n")))
			}
		})
	}
}

// WANs that are not the server's are not rewritten, also on an ONU with its profiles.
func TestOtherWANsAreNotRewritten(t *testing.T) {
	e := bootEnv(t, base+"interface gpon 0/1\n"+ownONU(1, "VSOL00000001")+
		"  onu 1 pri wan_adv add route\n  onu 1 pri wan_adv index 1 route mode internet mtu 1492\n  onu 1 pri wan_adv index 1 vlan tag wan_vlan 200 0\n")
	e.placeONT1(t)
	e.poll(t)
	if got := strings.Join(priLines(e.writes()), "\n"); strings.Contains(got, "index 1 ") {
		t.Fatalf("rewrote WAN 1:\n%s", Redact(got))
	}
}

// Plugging in a neighbour changes nothing on an ONU that somebody set up with other profiles.
func TestAddingAnONULeavesAHandMadeOneAlone(t *testing.T) {
	e := bootEnv(t, base+"interface gpon 0/1\n  onu add 1 profile default sn VSOL00000001\n")
	e.placeONT1(t)
	e.f.AutoFind = [][2]string{{"1", bootSerial}}
	e.poll(t)
	joined := strings.Join(e.writes(), "\n")
	if !strings.Contains(joined, "onu add 2 ") || !strings.Contains(joined, "onu 2 pri wan_adv commit") {
		t.Fatalf("the new ONU was not set up:\n%s", Redact(joined))
	}
	if strings.Contains(joined, "onu 1 ") {
		t.Fatalf("touched ONU 1:\n%s", Redact(joined))
	}
}

// ONUs that are switched off do not use up the limit of a pass.
func TestOfflineONUsDoNotBlockTheOthers(t *testing.T) {
	cfg := base + "interface gpon 0/1\n"
	off := map[string]int{}
	var all []string
	for i := 1; i <= bootstrapMax+1; i++ {
		s := fmt.Sprintf("VSOL000000%02d", 50+i)
		cfg += ownONU(i, s)
		all = append(all, s)
		if i <= bootstrapMax {
			off[s] = -1
		}
	}
	e := bootEnv(t, cfg)
	e.f.Offline = off
	e.pend(t, all...)
	e.poll(t)
	if got := strings.Join(e.writes(), "\n"); !strings.Contains(got, fmt.Sprintf("onu %d pri wan_adv commit", bootstrapMax+1)) || strings.Contains(got, "onu 1 pri") {
		t.Fatalf("the online ONU was not served:\n%s", Redact(got))
	}
}

// What was authorised is saved before the wait, an ONU left for later is no fault, and all waits share one time limit.
func TestAuthorisedONUsAreSavedBeforeTheWait(t *testing.T) {
	e := newONUEnv(t, -1)
	e.svc.o.OnlineWait = 20 * time.Millisecond
	e.poll(t)
	l := e.f.Lines()
	add, write, look := lastIndexOf(l, "onu 1 desc Maple_Gardens_A1", len(l)), lastIndexOf(l, "write", len(l)), lastIndexOf(l, "show onu state", len(l))
	if add < 0 || write < add || look < write {
		t.Fatalf("want add, write, then the wait (%d %d %d)", add, write, look)
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, a := range e.alerts {
		if strings.Contains(a, "does not show every line") {
			t.Fatalf("a false alert: %s", a)
		}
	}
}

// Lines the OLT takes and does not keep are not sent at every poll.
func TestTopUpsThatDoNotStickBackOff(t *testing.T) {
	e := bootEnv(t, base+"interface gpon 0/1\n"+ownONU(1, "VSOL00000099"))
	e.f.DropPri = true
	e.pend(t, "VSOL00000099")
	e.poll(t)
	if len(priLines(e.writes())) == 0 {
		t.Fatal("nothing was sent the first time")
	}
	e.f.Reset()
	e.poll(t)
	if w := e.writes(); len(w) != 0 {
		t.Fatalf("sent again at the next poll: %s", Redact(strings.Join(w, "\n")))
	}
}

func (e *env) pend(t *testing.T, serials ...string) {
	t.Helper()
	if err := e.svc.upd(oltID, func(_ *store.Data, _ store.Equipment, st *store.OLTState) { st.Settings.Pending = serials }); err != nil {
		t.Fatal(err)
	}
}

// An ONU with the server's profiles and no WAN on the OLT that this server did not leave pending may have its WAN set on the
// box itself: only a plan the owner reviews gives it the server's.
func TestAnONUWithoutWANsIsNotCompletedByItself(t *testing.T) {
	e := bootEnv(t, base+"interface gpon 0/1\n"+ownONU(1, "VSOL00000001"))
	e.placeONT1(t)
	e.poll(t)
	if w := e.writes(); len(w) != 0 {
		t.Fatalf("wrote: %s", Redact(strings.Join(w, "\n")))
	}
	p, _, err := e.svc.Plan(context.Background(), oltID)
	if err != nil || !strings.Contains(strings.Join(p.Commands(), "\n"), "onu 1 pri wan_adv index 1 route mode internet") {
		t.Fatalf("the reviewed plan does not offer its connections: %v", err)
	}
}

// The TR-069 WAN of an ONU somebody else set up is finished too when it was cut short.
func TestACutShortTR069WANIsFinished(t *testing.T) {
	e := bootEnv(t, base+"interface gpon 0/1\n  onu add 1 profile default sn VSOL00000001\n"+
		"  onu 1 pri wan_adv add route\n  onu 1 pri wan_adv index 1 route mode internet mtu 1492\n"+
		"  onu 1 pri wan_adv add route\n  onu 1 pri wan_adv index 2 route mode tr069\n")
	e.placeONT1(t)
	e.poll(t)
	l := priLines(e.writes())
	if len(l) != 4 || l[1] != "onu 1 pri wan_adv index 2 vlan tag wan_vlan 99 0" || l[2] != "onu 1 pri wan_adv commit" || !strings.Contains(l[3], "tr069_mng") {
		t.Fatalf("got:\n%s", Redact(strings.Join(l, "\n")))
	}
}

// ONUs of a step that is refused half way are finished later too, also when their set was cut short.
func TestONUsOfAFailedStepAreFinished(t *testing.T) {
	e := bootEnv(t, base)
	e.svc.o.TR069Bootstrap = false
	e.f.AutoFind = [][2]string{{"1", "VSOL00000001"}}
	e.f.FailOn = "onu 1 desc"
	e.poll(t)
	e.f.AutoFind, e.f.FailOn = nil, "index 2 route mode"
	e.poll(t) // cut short
	if run := e.f.Running(); !strings.Contains(run, "onu 1 pri wan_adv index 1 bind ssid") || strings.Contains(run, "index 2 vlan") {
		t.Fatalf("want a set cut short after WAN 1:\n%s", Redact(run))
	}
	e.f.FailOn = ""
	e.svc.mu.Lock()
	clear(e.svc.bootTried)
	e.svc.mu.Unlock()
	e.poll(t)
	if run := e.f.Running(); !strings.Contains(run, "onu 1 pri wan_adv index 2 vlan tag wan_vlan 99 0") || !strings.Contains(run, "tr069_mng enable") {
		t.Fatalf("not finished:\n%s", Redact(run))
	}
}
