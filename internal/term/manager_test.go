package term

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// ---- fakes: nothing here reaches a device -----------------------------------------------------------------------

// fakePeer is the browser side: tests push frames in, read what the session wrote.
type fakePeer struct {
	in     chan Frame
	mu     sync.Mutex
	out    []Frame
	closed bool
	why    string
	once   sync.Once
}

func newPeer() *fakePeer { return &fakePeer{in: make(chan Frame, 64)} }

func (p *fakePeer) Read(ctx context.Context) (Frame, error) {
	select {
	case f, ok := <-p.in:
		if !ok {
			return Frame{}, io.EOF
		}
		return f, nil
	case <-ctx.Done():
		return Frame{}, ctx.Err()
	}
}
func (p *fakePeer) Write(ctx context.Context, f Frame) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return io.ErrClosedPipe
	}
	p.out = append(p.out, Frame{Text: f.Text, Data: append([]byte(nil), f.Data...)})
	return nil
}
func (p *fakePeer) Ping(ctx context.Context) error { return nil }
func (p *fakePeer) Close(why string) {
	p.once.Do(func() {
		p.mu.Lock()
		p.closed, p.why = true, why
		p.mu.Unlock()
		close(p.in)
	})
}
func (p *fakePeer) type_(s string) { p.in <- Frame{Data: []byte(s)} }
func (p *fakePeer) shown() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	var b strings.Builder
	for _, f := range p.out {
		if !f.Text {
			b.Write(f.Data)
		}
	}
	return b.String()
}
func (p *fakePeer) ctls() []ctl {
	p.mu.Lock()
	defer p.mu.Unlock()
	var out []ctl
	for _, f := range p.out {
		if f.Text {
			var c ctl
			_ = json.Unmarshal(f.Data, &c)
			out = append(out, c)
		}
	}
	return out
}
func (p *fakePeer) endMsg() string {
	for _, c := range p.ctls() {
		if c.T == "end" {
			return c.Msg
		}
	}
	return ""
}

// fakeConn is a device: it echoes what it is sent (with a CRLF on Enter), and prompts as a script wants.
type fakeConn struct {
	rd      *io.PipeReader
	wr      *io.PipeWriter
	mu      sync.Mutex
	got     []byte
	resized [][2]int
	closed  atomic.Bool
	onWrite func(c *fakeConn, b []byte)
}

func newConn() *fakeConn {
	r, w := io.Pipe()
	return &fakeConn{rd: r, wr: w}
}
func (c *fakeConn) Read(p []byte) (int, error) { return c.rd.Read(p) }
func (c *fakeConn) Write(b []byte) (int, error) {
	c.mu.Lock()
	c.got = append(c.got, b...)
	c.mu.Unlock()
	if c.onWrite != nil {
		c.onWrite(c, b)
	}
	return len(b), nil
}
func (c *fakeConn) Close() error { c.closed.Store(true); _ = c.wr.Close(); return c.rd.Close() }
func (c *fakeConn) Resize(cols, rows int) {
	c.mu.Lock()
	c.resized = append(c.resized, [2]int{cols, rows})
	c.mu.Unlock()
}
func (c *fakeConn) say(s string) { _, _ = c.wr.Write([]byte(s)) }
func (c *fakeConn) received() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return string(c.got)
}

// memLog is the transcript sink.
type memLog struct {
	mu     sync.Mutex
	begins []string
	lines  []string
	ends   []Summary
	events []string
	fail   error
}

func (l *memLog) Event(w Who, t Target, id, msg string) {
	l.mu.Lock()
	l.events = append(l.events, w.User+": "+msg)
	l.mu.Unlock()
}
func (l *memLog) eventList() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]string(nil), l.events...)
}

func (l *memLog) Begin(w Who, t Target, id string) {
	l.mu.Lock()
	l.begins = append(l.begins, w.User+"@"+t.Key())
	l.mu.Unlock()
}
func (l *memLog) Line(w Who, t Target, id, line string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.fail != nil {
		return l.fail
	}
	l.lines = append(l.lines, line)
	return nil
}
func (l *memLog) End(w Who, t Target, id string, s Summary) {
	l.mu.Lock()
	l.ends = append(l.ends, s)
	l.mu.Unlock()
}
func (l *memLog) snapshot() (lines []string, ends []Summary) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]string(nil), l.lines...), append([]Summary(nil), l.ends...)
}

type rig struct {
	m     *Manager
	log   *memLog
	opens atomic.Int32
	conn  *fakeConn
	err   error
}

func fast() Limits {
	return Limits{Idle: time.Hour, MaxLife: time.Hour, PerUser: 2, Total: 3, MaxOutput: 1 << 20, MaxLines: 100,
		TicketTTL: time.Minute, Connect: 5 * time.Second, KeepAlive: time.Hour, Recheck: time.Hour}
}

func newRig(l Limits) *rig {
	r := &rig{log: &memLog{}, conn: newConn()}
	r.m = NewManager(l, func(ctx context.Context, t Target, cols, rows int) (Conn, error) {
		r.opens.Add(1)
		if r.err != nil {
			return nil, r.err
		}
		return r.conn, nil
	}, r.log)
	return r
}

var (
	alice = Who{UserID: "u1", User: "alice", IP: "203.0.113.5", SessionID: "s1"}
	olt1  = Target{Kind: KindOLT, ID: "e1", Label: "Alpha OLT", SiteID: "site1", EquipmentID: "e1"}
	rtr1  = Target{Kind: KindRouter, ID: "site1", Label: "Block A", SiteID: "site1"}
)

func (r *rig) admit(t *testing.T, w Who, tg Target) *Admission {
	t.Helper()
	tok, _, err := r.m.Issue(w, tg)
	if err != nil {
		t.Fatal(err)
	}
	a, err := r.m.Redeem(tok, w, tg)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

// start runs a session in the background and returns its peer and a channel closed when Run returns.
func (r *rig) start(t *testing.T, w Who, tg Target, valid func() bool) (*fakePeer, <-chan struct{}) {
	t.Helper()
	a := r.admit(t, w, tg)
	p := newPeer()
	done := make(chan struct{})
	go func() { r.m.Run(context.Background(), a, p, 80, 24, valid); close(done) }()
	return p, done
}

func waitFor(t *testing.T, what string, f func() bool) {
	t.Helper()
	for i := 0; i < 400; i++ {
		if f() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func waitDone(t *testing.T, done <-chan struct{}) {
	t.Helper()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the session did not end")
	}
}

// ---- tickets ---------------------------------------------------------------------------------------------------

func TestTicketIsSingleUse(t *testing.T) {
	r := newRig(fast())
	tok, _, err := r.m.Issue(alice, olt1)
	if err != nil {
		t.Fatal(err)
	}
	a, err := r.m.Redeem(tok, alice, olt1)
	if err != nil {
		t.Fatal(err)
	}
	a.Release()
	if _, err := r.m.Redeem(tok, alice, olt1); !errors.Is(err, ErrTicket) {
		t.Fatalf("second use: %v", err)
	}
}

func TestTicketIsBoundToUserSessionAndTarget(t *testing.T) {
	r := newRig(fast())
	other := func(f func(*Who, *Target)) (Who, Target) { w, tg := alice, olt1; f(&w, &tg); return w, tg }
	for name, mut := range map[string]func(*Who, *Target){
		"another user":          func(w *Who, _ *Target) { w.UserID = "u2" },
		"another admin session": func(w *Who, _ *Target) { w.SessionID = "s2" },
		"another device":        func(_ *Who, tg *Target) { tg.ID = "e2" },
		"another kind":          func(_ *Who, tg *Target) { tg.Kind = KindRouter },
	} {
		tok, _, err := r.m.Issue(alice, olt1)
		if err != nil {
			t.Fatal(err)
		}
		w, tg := other(mut)
		if _, err := r.m.Redeem(tok, w, tg); !errors.Is(err, ErrTicket) {
			t.Errorf("%s: %v", name, err)
		}
		// a refused attempt burns the pass: the rightful owner cannot use it afterwards either
		if _, err := r.m.Redeem(tok, alice, olt1); !errors.Is(err, ErrTicket) {
			t.Errorf("%s: the pass survived a wrong attempt: %v", name, err)
		}
	}
}

func TestTicketExpires(t *testing.T) {
	r := newRig(fast())
	now := time.Now()
	r.m.Now = func() time.Time { return now }
	tok, exp, err := r.m.Issue(alice, olt1)
	if err != nil {
		t.Fatal(err)
	}
	if exp.Sub(now) != time.Minute {
		t.Fatalf("ttl %v", exp.Sub(now))
	}
	now = now.Add(time.Minute) // the pass is good for strictly less than its TTL
	if _, err := r.m.Redeem(tok, alice, olt1); !errors.Is(err, ErrTicket) {
		t.Fatalf("expired pass accepted: %v", err)
	}
}

func TestNoTicketNoSessionAndNoDeviceContact(t *testing.T) {
	r := newRig(fast())
	for _, tok := range []string{"", "garbage", "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"} {
		if _, err := r.m.Redeem(tok, alice, olt1); !errors.Is(err, ErrTicket) {
			t.Errorf("token %q: %v", tok, err)
		}
	}
	if r.opens.Load() != 0 || r.m.ActiveCount() != 0 {
		t.Fatalf("a device was contacted (%d) or a slot taken (%d) without a pass", r.opens.Load(), r.m.ActiveCount())
	}
}

// ---- limits ----------------------------------------------------------------------------------------------------

func TestSessionLimitsPerUserAndTotal(t *testing.T) {
	l := fast()
	l.PerUser, l.Total = 1, 2
	r := newRig(l)
	a1 := r.admit(t, alice, olt1)
	if _, _, err := r.m.Issue(alice, rtr1); !errors.Is(err, ErrUserLimit) {
		t.Fatalf("second session for one user: %v", err)
	}
	if err := r.m.Admit(alice.UserID, olt1); !errors.Is(err, ErrUserLimit) {
		t.Fatalf("admit: %v", err)
	}
	bob := Who{UserID: "u2", User: "bob", SessionID: "s9"}
	a2 := r.admit(t, bob, rtr1)
	carol := Who{UserID: "u3", User: "carol", SessionID: "s7"}
	if _, _, err := r.m.Issue(carol, rtr1); !errors.Is(err, ErrTotal) {
		t.Fatalf("third session in total: %v", err)
	}
	// a pass minted before the limit was reached does not get around it at the socket
	a1.Release()
	tok, _, err := r.m.Issue(carol, rtr1)
	if err != nil {
		t.Fatal(err)
	}
	a3 := r.admit(t, alice, olt1) // the freed slot is taken by somebody else meanwhile
	if _, err := r.m.Redeem(tok, carol, rtr1); !errors.Is(err, ErrTotal) {
		t.Fatalf("redeem over the limit: %v", err)
	}
	a2.Release()
	a3.Release()
	if r.m.ActiveCount() != 0 {
		t.Fatalf("slots leaked: %d", r.m.ActiveCount())
	}
}

func TestIdleTimeoutEndsTheSession(t *testing.T) {
	l := fast()
	l.Idle = 80 * time.Millisecond
	r := newRig(l)
	p, done := r.start(t, alice, olt1, nil)
	waitDone(t, done)
	if !strings.Contains(p.endMsg(), "without activity") {
		t.Fatalf("end message %q", p.endMsg())
	}
	_, ends := r.log.snapshot()
	if len(ends) != 1 || !strings.Contains(ends[0].Reason, "without activity") {
		t.Fatalf("logged end: %+v", ends)
	}
	if !r.conn.closed.Load() || r.m.ActiveCount() != 0 {
		t.Fatal("the device connection or the slot was not released")
	}
}

func TestActivityKeepsASessionAlive(t *testing.T) {
	l := fast()
	l.Idle = 250 * time.Millisecond
	r := newRig(l)
	p, done := r.start(t, alice, olt1, nil)
	for i := 0; i < 6; i++ {
		time.Sleep(80 * time.Millisecond)
		p.type_("x")
	}
	select {
	case <-done:
		t.Fatalf("ended while the person was typing: %q", p.endMsg())
	default:
	}
	p.in <- Frame{Text: true, Data: []byte(`{"t":"bye"}`)}
	waitDone(t, done)
}

func TestMaxLifeEndsTheSession(t *testing.T) {
	l := fast()
	l.MaxLife = 100 * time.Millisecond
	r := newRig(l)
	p, done := r.start(t, alice, olt1, nil)
	waitDone(t, done)
	if !strings.Contains(p.endMsg(), "session length limit") {
		t.Fatalf("end message %q", p.endMsg())
	}
}

func TestOutputCap(t *testing.T) {
	l := fast()
	l.MaxOutput = 1000
	r := newRig(l)
	p, done := r.start(t, alice, olt1, nil)
	waitFor(t, "connected", func() bool { return len(p.ctls()) >= 2 })
	go r.conn.say(strings.Repeat("A", 5000))
	waitDone(t, done)
	if !strings.Contains(p.endMsg(), "output limit") {
		t.Fatalf("end message %q", p.endMsg())
	}
	_, ends := r.log.snapshot()
	if ends[0].Out != 1000 {
		t.Fatalf("shown %d bytes, want exactly the cap", ends[0].Out)
	}
	if got := len(p.shown()) - len(Banner(olt1, l)); got != 1000 {
		t.Fatalf("the browser got %d bytes of output", got)
	}
}

func TestLineLimitEndsBeforeAnUnloggedLineIsSent(t *testing.T) {
	l := fast()
	l.MaxLines = 2
	r := newRig(l)
	p, done := r.start(t, alice, olt1, nil)
	waitFor(t, "connected", func() bool { return len(p.ctls()) >= 2 })
	p.type_("one\r")
	p.type_("two\r")
	p.type_("three\r")
	waitDone(t, done)
	if !strings.Contains(p.endMsg(), "transcript limit") {
		t.Fatalf("end message %q", p.endMsg())
	}
	lines, _ := r.log.snapshot()
	if len(lines) != 2 || strings.Contains(r.conn.received(), "three") {
		t.Fatalf("logged %q; the device got %q", lines, r.conn.received())
	}
}

func TestSignInEndingEndsTheSession(t *testing.T) {
	l := fast()
	l.Recheck = 20 * time.Millisecond
	r := newRig(l)
	var ok atomic.Bool
	ok.Store(true)
	p, done := r.start(t, alice, olt1, ok.Load)
	waitFor(t, "connected", func() bool { return len(p.ctls()) >= 2 })
	ok.Store(false)
	waitDone(t, done)
	if !strings.Contains(p.endMsg(), "sign-in ended") {
		t.Fatalf("end message %q", p.endMsg())
	}
}

func TestShutdownEndsEverySession(t *testing.T) {
	r := newRig(fast())
	p, done := r.start(t, alice, olt1, nil)
	waitFor(t, "connected", func() bool { return len(p.ctls()) >= 2 })
	r.m.Shutdown()
	waitDone(t, done)
	if !strings.Contains(p.endMsg(), "shutting down") {
		t.Fatalf("end message %q", p.endMsg())
	}
	if _, _, err := r.m.Issue(alice, olt1); err == nil {
		t.Fatal("a pass was issued after shutdown")
	}
}

func TestConnectFailureIsReportedAndLogged(t *testing.T) {
	r := newRig(fast())
	r.err = errors.New("olt: cannot reach the OLT: dial tcp: i/o timeout")
	p, done := r.start(t, alice, olt1, nil)
	waitDone(t, done)
	if !strings.Contains(p.endMsg(), "could not connect") || !strings.Contains(p.endMsg(), "cannot reach") {
		t.Fatalf("end message %q", p.endMsg())
	}
	_, ends := r.log.snapshot()
	if len(ends) != 1 || r.m.ActiveCount() != 0 {
		t.Fatalf("ends %v active %d", ends, r.m.ActiveCount())
	}
}

// ---- the session and its transcript ----------------------------------------------------------------------------

func TestBannerStateAndPassThrough(t *testing.T) {
	r := newRig(fast())
	p, done := r.start(t, alice, olt1, nil)
	waitFor(t, "connected", func() bool { return len(p.ctls()) >= 2 })
	for _, want := range []string{"LIVE OLT: Alpha OLT", "recorded in the audit log", "Idle limit 1 h"} {
		if !strings.Contains(p.shown(), want) {
			t.Errorf("banner lacks %q: %q", want, p.shown())
		}
	}
	cs := p.ctls()
	if cs[0].S != "connecting" || cs[1].S != "connected" {
		t.Fatalf("states %+v", cs)
	}
	r.conn.say("gpon-olt# ")
	waitFor(t, "device output", func() bool { return strings.Contains(p.shown(), "gpon-olt# ") })
	p.type_("show version\r")
	waitFor(t, "device input", func() bool { return strings.Contains(r.conn.received(), "show version\r") })
	p.in <- Frame{Text: true, Data: []byte(`{"t":"resize","c":132,"r":43}`)}
	waitFor(t, "resize", func() bool { r.conn.mu.Lock(); defer r.conn.mu.Unlock(); return len(r.conn.resized) == 1 })
	if r.conn.resized[0] != [2]int{132, 43} {
		t.Fatalf("resize %v", r.conn.resized)
	}
	p.in <- Frame{Text: true, Data: []byte(`{"t":"bye"}`)}
	waitDone(t, done)
}

func TestTranscriptRecordsWhoWhatAndWhen(t *testing.T) {
	r := newRig(fast())
	r.m.Redact = func(kind, line string) string { return strings.ReplaceAll(line, "hunter2", "<redacted>") }
	p, done := r.start(t, alice, olt1, nil)
	waitFor(t, "connected", func() bool { return len(p.ctls()) >= 2 })
	r.conn.say("gpon-olt# ")
	p.type_("show vers")
	p.type_("ion\r")
	p.type_("user login-password admin hunter2\r")
	p.type_("\r") // an empty Enter is not a line
	p.type_("typo\x7f\x7fpe\r")
	p.type_("wrong\x03") // abandoned with Ctrl+C
	waitFor(t, "lines", func() bool { l, _ := r.log.snapshot(); return len(l) >= 4 })
	p.in <- Frame{Text: true, Data: []byte(`{"t":"bye"}`)}
	waitDone(t, done)
	lines, ends := r.log.snapshot()
	want := []string{"show version", "user login-password admin <redacted>", "type", "^C"}
	if strings.Join(lines, "|") != strings.Join(want, "|") {
		t.Fatalf("lines %q, want %q", lines, want)
	}
	if len(r.log.begins) != 1 || r.log.begins[0] != "alice@olt:e1" {
		t.Fatalf("begins %v", r.log.begins)
	}
	e := ends[0]
	if e.Lines != 4 || e.Reason != "you closed the session" || e.Ended.Before(e.Started) || e.In == 0 {
		t.Fatalf("end %+v", e)
	}
}

func TestPasswordTypedAtAPromptIsNeverLogged(t *testing.T) {
	r := newRig(fast())
	p, done := r.start(t, alice, rtr1, nil)
	waitFor(t, "connected", func() bool { return len(p.ctls()) >= 2 })
	r.conn.say("login: ")
	p.type_("admin\r")
	r.conn.say("\r\nPassword: ")
	waitFor(t, "prompt shown", func() bool { return strings.Contains(p.shown(), "Password: ") })
	time.Sleep(30 * time.Millisecond)
	p.type_("s3cr3t-Pa55\r")
	waitFor(t, "two lines", func() bool { l, _ := r.log.snapshot(); return len(l) >= 2 })
	p.in <- Frame{Text: true, Data: []byte(`{"t":"bye"}`)}
	waitDone(t, done)
	lines, _ := r.log.snapshot()
	if strings.Contains(strings.Join(lines, "\n"), "s3cr3t") {
		t.Fatalf("the password reached the log: %q", lines)
	}
	if lines[1] != "[hidden: typed at a password prompt]" {
		t.Fatalf("lines %q", lines)
	}
	if !strings.Contains(r.conn.received(), "s3cr3t-Pa55\r") {
		t.Fatal("the password did not reach the device")
	}
}

func TestEditedLinesAreLoggedWithWhatTheDeviceShows(t *testing.T) {
	r := newRig(fast())
	p, done := r.start(t, alice, olt1, nil)
	waitFor(t, "connected", func() bool { return len(p.ctls()) >= 2 })
	r.conn.say("gpon-olt# sh")
	time.Sleep(20 * time.Millisecond)
	p.type_("sh\t")          // Tab: the device completes it
	r.conn.say("ow version") // what the device echoes for the completion
	time.Sleep(20 * time.Millisecond)
	p.type_("\r")
	waitFor(t, "line", func() bool { l, _ := r.log.snapshot(); return len(l) >= 1 })
	p.in <- Frame{Text: true, Data: []byte(`{"t":"bye"}`)}
	waitDone(t, done)
	lines, _ := r.log.snapshot()
	if !strings.Contains(lines[0], "sh<Tab>") || !strings.Contains(lines[0], "on screen: gpon-olt# show version") {
		t.Fatalf("%q", lines)
	}
}

func TestAnUnwritableAuditLogClosesTheSessionAndSendsNothing(t *testing.T) {
	r := newRig(fast())
	p, done := r.start(t, alice, olt1, nil)
	waitFor(t, "connected", func() bool { return len(p.ctls()) >= 2 })
	r.log.mu.Lock()
	r.log.fail = errors.New("disk full")
	r.log.mu.Unlock()
	p.type_("reload\r")
	waitDone(t, done)
	if !strings.Contains(p.endMsg(), "audit log could not be written") || strings.Contains(r.conn.received(), "reload") {
		t.Fatalf("end %q; the device got %q", p.endMsg(), r.conn.received())
	}
}

func TestDeviceClosingEndsTheSession(t *testing.T) {
	r := newRig(fast())
	p, done := r.start(t, alice, olt1, nil)
	waitFor(t, "connected", func() bool { return len(p.ctls()) >= 2 })
	_ = r.conn.wr.Close() // the device hangs up
	waitDone(t, done)
	if !strings.Contains(p.endMsg(), "device closed the session") {
		t.Fatalf("end message %q", p.endMsg())
	}
}

func TestBrowserLeavingEndsTheSessionAndFreesTheDevice(t *testing.T) {
	r := newRig(fast())
	p, done := r.start(t, alice, olt1, nil)
	waitFor(t, "connected", func() bool { return len(p.ctls()) >= 2 })
	p.Close("") // the socket drops
	waitDone(t, done)
	_, ends := r.log.snapshot()
	if ends[0].Reason != "you disconnected" || !r.conn.closed.Load() {
		t.Fatalf("%+v closed=%v", ends, r.conn.closed.Load())
	}
}

func TestParseKey(t *testing.T) {
	for in, ok := range map[string]bool{"router:abc123": true, "olt:e-1_2.x": true, "olt:": false, "ssh:abc": false, "router": false,
		"router:../etc": false, "router:a b": false, "router:" + strings.Repeat("a", 65): false} {
		if _, _, got := ParseKey(in); got != ok {
			t.Errorf("%q: %v", in, got)
		}
	}
}
