package olt

import (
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
	e := newONUEnv(t, -1)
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
