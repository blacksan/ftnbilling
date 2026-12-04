package term

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

// oltLimits are the OLT rules at a scale a test can wait for.
func oltLimits() Limits {
	l := fast()
	l.OLTLife, l.ExtendBy, l.Warn, l.OLTShells = 600*time.Millisecond, 600*time.Millisecond, 300*time.Millisecond, 1
	l.MaxLife = time.Hour
	return l
}

func (p *fakePeer) sawCtl(typ string) (ctl, bool) {
	for _, c := range p.ctls() {
		if c.T == typ {
			return c, true
		}
	}
	return ctl{}, false
}

func (p *fakePeer) extend() {
	b, _ := json.Marshal(map[string]string{"t": "extend"})
	p.in <- Frame{Text: true, Data: b}
}

func TestDefaultOLTLimits(t *testing.T) {
	l := DefaultLimits()
	if l.OLTLife != 15*time.Minute || l.ExtendBy != 15*time.Minute || l.Warn != 2*time.Minute || l.OLTShells != 1 || l.Idle != 10*time.Minute || l.MaxLife != time.Hour {
		t.Fatalf("%+v", l)
	}
	if l.life(KindRouter) != time.Hour || l.life(KindOLT) != 15*time.Minute {
		t.Fatal("the router keeps its lifetime and the OLT gets the short one")
	}
}

func TestOLTSessionEndsAtItsShortLifetimeButARouterDoesNot(t *testing.T) {
	r := newRig(oltLimits())
	p, done := r.start(t, alice, olt1, nil)
	waitDone(t, done)
	if !strings.Contains(p.endMsg(), "session length limit") {
		t.Fatalf("end: %q", p.endMsg())
	}
	if _, ok := p.sawCtl("warn"); !ok {
		t.Fatal("no warning before the end")
	}
	// the router, same limits: still open after the OLT life has passed
	r2 := newRig(oltLimits())
	p2, done2 := r2.start(t, alice, rtr1, nil)
	time.Sleep(900 * time.Millisecond)
	select {
	case <-done2:
		t.Fatal("a router session ended at the OLT lifetime")
	default:
	}
	if _, ok := p2.sawCtl("warn"); ok {
		t.Fatal("a router session was warned")
	}
	p2.in <- Frame{Text: true, Data: []byte(`{"t":"bye"}`)}
	waitDone(t, done2)
}

func TestOLTWarnsBeforeTheEndAndExtendKeepsItOpenAndIsLogged(t *testing.T) {
	r := newRig(oltLimits())
	p, done := r.start(t, alice, olt1, nil)
	waitFor(t, "the warning", func() bool { _, ok := p.sawCtl("warn"); return ok })
	w, _ := p.sawCtl("warn")
	if !w.Extend || w.Until == 0 || !strings.Contains(w.Msg, "ends in") {
		t.Fatalf("warn %+v", w)
	}
	if !strings.Contains(p.shown(), "This OLT session ends in") {
		t.Fatalf("no line printed in the terminal: %q", p.shown())
	}
	p.extend()
	waitFor(t, "the extension", func() bool { _, ok := p.sawCtl("extended"); return ok })
	e, _ := p.sawCtl("extended")
	if e.Until <= w.Until {
		t.Fatalf("the end did not move: %d -> %d", w.Until, e.Until)
	}
	// extending again at once is refused: the window is not open
	p.extend()
	time.Sleep(100 * time.Millisecond)
	n := 0
	for _, c := range p.ctls() {
		if c.T == "extended" {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("extended %d times outside the warning window", n)
	}
	// it is still open past the first end, and warns again, and can be extended again
	time.Sleep(time.Until(time.UnixMilli(w.Until)) + 100*time.Millisecond)
	select {
	case <-done:
		t.Fatal("the session ended although it was extended")
	default:
	}
	waitFor(t, "the second warning", func() bool {
		c := 0
		for _, x := range p.ctls() {
			if x.T == "warn" {
				c++
			}
		}
		return c == 2
	})
	p.extend()
	waitFor(t, "the second extension", func() bool {
		c := 0
		for _, x := range p.ctls() {
			if x.T == "extended" {
				c++
			}
		}
		return c == 2
	})
	ev := r.log.eventList()
	if len(ev) != 2 || !strings.Contains(ev[0], "alice: terminal session") || !strings.Contains(ev[0], "extended by") {
		t.Fatalf("audit events: %q", ev)
	}
	p.in <- Frame{Text: true, Data: []byte(`{"t":"bye"}`)}
	waitDone(t, done)
}

func TestRouterCannotBeExtended(t *testing.T) {
	l := oltLimits()
	r := newRig(l)
	p, done := r.start(t, alice, rtr1, nil)
	waitFor(t, "connected", func() bool { _, ok := p.sawCtl("state"); return ok })
	p.extend()
	time.Sleep(100 * time.Millisecond)
	if _, ok := p.sawCtl("extended"); ok || len(r.log.eventList()) != 0 {
		t.Fatal("a router session was extended")
	}
	p.in <- Frame{Text: true, Data: []byte(`{"t":"bye"}`)}
	waitDone(t, done)
}

func TestOnlyOneOLTShellServerWideAndTheMessageNamesTheHolder(t *testing.T) {
	r := newRig(oltLimits())
	p, done := r.start(t, alice, olt1, nil)
	waitFor(t, "alice's session", func() bool { return r.m.ActiveCount() == 1 })
	bob := Who{UserID: "u2", User: "bob", IP: "203.0.113.6", SessionID: "s2"}
	other := Target{Kind: KindOLT, ID: "e2", Label: "Beta OLT", EquipmentID: "e2"}
	for _, f := range []func() error{
		func() error { return r.m.Admit(bob.UserID, other) },
		func() error { _, _, err := r.m.Issue(bob, other); return err },
	} {
		err := f()
		var he *OLTShellError
		if !errors.As(err, &he) {
			t.Fatalf("second OLT shell allowed or wrong error: %v", err)
		}
		msg := err.Error()
		for _, want := range []string{"alice", "Alpha OLT", "since", "Only one OLT terminal"} {
			if !strings.Contains(msg, want) {
				t.Errorf("message %q lacks %q", msg, want)
			}
		}
		if !strings.Contains(msg, time.Now().In(time.FixedZone("EAT", 3*3600)).Format("2 Jan 2006")) {
			t.Errorf("no EAT date in %q", msg)
		}
	}
	// a pass minted before the first session started cannot be redeemed into a second one
	r2 := newRig(oltLimits())
	tok1, _, _ := r2.m.Issue(alice, olt1)
	tokB, _, _ := r2.m.Issue(bob, other)
	a1, err := r2.m.Redeem(tok1, alice, olt1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r2.m.Redeem(tokB, bob, other); err == nil {
		t.Fatal("redeemed a second OLT session")
	}
	a1.Release()
	// routers are not affected: a router and several more routers open beside the OLT shell
	rt := Target{Kind: KindRouter, ID: "site2", Label: "Block B"}
	if err := r.m.Admit(bob.UserID, rt); err != nil {
		t.Fatalf("router refused: %v", err)
	}
	p.in <- Frame{Text: true, Data: []byte(`{"t":"bye"}`)}
	waitDone(t, done)
	// the slot is free again afterwards
	if err := r.m.Admit(bob.UserID, other); err != nil {
		t.Fatalf("not released: %v", err)
	}
}

func TestBreakGlassCloseEndsASessionAndIsAudited(t *testing.T) {
	r := newRig(oltLimits())
	p, done := r.start(t, alice, olt1, nil)
	waitFor(t, "connected", func() bool { _, ok := p.sawCtl("state"); return ok })
	ss := r.m.Sessions()
	if len(ss) != 1 || ss[0].User != "alice" || ss[0].Key != "olt:e1" || ss[0].Label != "Alpha OLT" || ss[0].Started.IsZero() {
		t.Fatalf("sessions %+v", ss)
	}
	boss := Who{UserID: "u9", User: "boss", IP: "203.0.113.9"}
	if err := r.m.Close("nope", boss); !errors.Is(err, ErrNoSession) {
		t.Fatalf("unknown id: %v", err)
	}
	if err := r.m.Close(ss[0].ID, boss); err != nil {
		t.Fatal(err)
	}
	waitDone(t, done)
	if m := p.endMsg(); !strings.Contains(m, "closed by boss") {
		t.Fatalf("the session was not told: %q", m)
	}
	ev := r.log.eventList()
	if len(ev) != 1 || !strings.HasPrefix(ev[0], "boss: ") || !strings.Contains(ev[0], "opened by alice") || !strings.Contains(ev[0], "closed by boss") {
		t.Fatalf("audit: %q", ev)
	}
	if _, ends := r.log.snapshot(); len(ends) != 1 || !strings.Contains(ends[0].Reason, "closed by boss") {
		t.Fatalf("ends %+v", ends)
	}
	if len(r.m.Sessions()) != 0 {
		t.Fatal("still listed")
	}
}

func TestSessionsReportIdleTime(t *testing.T) {
	r := newRig(oltLimits())
	p, done := r.start(t, alice, rtr1, nil)
	waitFor(t, "connected", func() bool { _, ok := p.sawCtl("state"); return ok })
	time.Sleep(150 * time.Millisecond)
	if ss := r.m.Sessions(); len(ss) != 1 || ss[0].Idle < 100*time.Millisecond {
		t.Fatalf("%+v", ss)
	}
	p.type_("x")
	time.Sleep(20 * time.Millisecond)
	if ss := r.m.Sessions(); ss[0].Idle > 100*time.Millisecond {
		t.Fatalf("typing did not reset the idle time: %v", ss[0].Idle)
	}
	p.in <- Frame{Text: true, Data: []byte(`{"t":"bye"}`)}
	waitDone(t, done)
}
