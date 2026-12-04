// Package term runs live terminal sessions for the admin Tools page: a person at a browser terminal talks to a
// router or an OLT through a WebSocket. This package knows nothing about HTTP or about the devices. It owns the
// rules every session lives under:
//
//   - a one-time pass (ticket) that the re-authentication step hands out, short-lived and single use;
//   - limits: sessions per user and in total, idle time, total length, output bytes and logged lines;
//   - the transcript: who, which target, when, every line sent, and how the session ended;
//   - the banner that tells the person this is a live device and that the session is recorded.
//
// The far end is a Conn (an SSH shell for an OLT, a line editor over the RouterOS REST call for a router) opened by
// the Opener the web layer supplies, and the browser side is a Peer. Tests supply a fake of each.
package term

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Target kinds.
const (
	KindRouter = "router"
	KindOLT    = "olt"
)

// Target is the device a session talks to.
type Target struct {
	Kind, ID string
	// Label is the name shown and logged ("Block A", "Alpha OLT").
	Label string
	// SiteID and EquipmentID tie the log lines to the router or OLT page.
	SiteID, EquipmentID string
	// By is the signed-in user opening the session (filled in for the Opener: an OLT names who holds it).
	By string
}

// Key is "router:<id>" or "olt:<id>", the form the page and the socket take.
func (t Target) Key() string { return t.Kind + ":" + t.ID }

// ParseKey splits "router:<id>" or "olt:<id>".
func ParseKey(s string) (kind, id string, ok bool) {
	kind, id, ok = strings.Cut(s, ":")
	if !ok || id == "" || len(id) > 64 || (kind != KindRouter && kind != KindOLT) {
		return "", "", false
	}
	for _, r := range id {
		if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r == '-' || r == '_' || r == '.') {
			return "", "", false
		}
	}
	return kind, id, true
}

// Who is the signed-in user a ticket and a session belong to.
type Who struct {
	UserID, User, IP string
	// SessionID is the admin session the ticket was minted in: another browser cannot use it.
	SessionID string
}

// Conn is the far end of a session.
type Conn interface {
	io.ReadWriteCloser
	// Resize tells the far end the terminal's size (a line-mode conn ignores it).
	Resize(cols, rows int)
}

// Opener connects to a target. cols and rows are the terminal's size.
type Opener func(ctx context.Context, t Target, cols, rows int) (Conn, error)

// Frame is one WebSocket message: text carries a JSON control message, binary carries terminal bytes.
type Frame struct {
	Text bool
	Data []byte
}

// Peer is the browser side of a session.
type Peer interface {
	Read(ctx context.Context) (Frame, error)
	Write(ctx context.Context, f Frame) error
	// Ping keeps proxies from closing a quiet socket.
	Ping(ctx context.Context) error
	Close(reason string)
}

// Summary is what the end of a session logs.
type Summary struct {
	Started, Ended time.Time
	Reason         string // why it ended, in words
	In, Out        int64  // bytes typed, bytes shown
	Lines          int    // lines logged
}

// Log is the transcript sink. Begin comes before the device is dialled, Line for every line sent before it is sent
// to the device, End when the session is over. A line that cannot be recorded is not sent: when Line fails the
// session ends, so nothing reaches the device unrecorded.
type Log interface {
	Begin(w Who, t Target, id string)
	Line(w Who, t Target, id, line string) error
	// Event records something done to a session (an extension, a close by another owner).
	Event(w Who, t Target, id, msg string)
	End(w Who, t Target, id string, s Summary)
}

// Limits are the rules every session lives under.
type Limits struct {
	Idle    time.Duration // no byte in either direction
	MaxLife time.Duration // total length of a session
	// An OLT terminal holds the OLT's one session slot, which stops its polls and the automatic ONU add, so it is
	// shorter: OLTLife, which the person can extend by ExtendBy once the last Warn is running (and again after).
	OLTLife  time.Duration
	ExtendBy time.Duration
	Warn     time.Duration
	// OLTShells is how many OLT terminals can be open at once over the whole server (0: no limit).
	OLTShells int
	PerUser   int           // sessions at once for one user
	Total     int           // sessions at once over all users
	MaxOutput int64         // bytes shown to the browser in one session
	MaxLines  int           // lines logged in one session; the session ends there
	TicketTTL time.Duration // how long a one-time pass can be used
	Connect   time.Duration // how long to wait for the device to log in
	KeepAlive time.Duration // WebSocket ping interval
	Recheck   time.Duration // how often the sign-in is checked again
}

// DefaultLimits are the values the server runs with.
func DefaultLimits() Limits {
	return Limits{Idle: 10 * time.Minute, MaxLife: time.Hour, OLTLife: 15 * time.Minute, ExtendBy: 15 * time.Minute, Warn: 2 * time.Minute, OLTShells: 1, PerUser: 2, Total: 4, MaxOutput: 8 << 20, MaxLines: 2000,
		TicketTTL: 30 * time.Second, Connect: 40 * time.Second, KeepAlive: 25 * time.Second, Recheck: 5 * time.Second}
}

// life is how long a session on that kind of device may last before it is extended.
func (l Limits) life(kind string) time.Duration {
	if kind == KindOLT && l.OLTLife > 0 {
		return l.OLTLife
	}
	return l.MaxLife
}

// Errors the page shows as they are.
var (
	ErrTicket    = errors.New("the confirmation has expired or was already used: confirm your password and code again")
	ErrUserLimit = errors.New("you already have the most terminal sessions allowed at once: close one first")
	ErrTotal     = errors.New("the server's terminal sessions are all in use: try again when one has ended")
)

// OLTShellError says the one OLT terminal the server allows is open already, and whose it is.
type OLTShellError struct {
	User, Label string
	Since       time.Time
}

func (e *OLTShellError) Error() string {
	return fmt.Sprintf("the OLT terminal is in use by %s on %s since %s. Only one OLT terminal can be open at a time, so that new ONUs can still be authorised: ask them to close it, or close it from the live sessions list",
		e.User, e.Label, e.Since.In(time.FixedZone("EAT", 3*3600)).Format("2 Jan 2006, 15:04"))
}

type ticket struct {
	who     Who
	target  string
	expires time.Time
}

// Manager issues tickets and runs sessions.
type Manager struct {
	lim  Limits
	open Opener
	log  Log
	// Now is the clock of tickets (tests move it); sessions use real timers.
	Now func() time.Time
	// Redact hides what looks like a secret in a line before it is logged (kind is the target kind).
	Redact func(kind, line string) string

	mu      sync.Mutex
	tickets map[[32]byte]ticket
	active  map[string]*session // id -> session
	closed  bool
}

// NewManager makes a manager.
func NewManager(l Limits, open Opener, lg Log) *Manager {
	return &Manager{lim: l, open: open, log: lg, Now: time.Now, tickets: map[[32]byte]ticket{}, active: map[string]*session{}}
}

// Limits returns the limits in force.
func (m *Manager) Limits() Limits { return m.lim }

func (m *Manager) countLocked(user string) (mine, all int) {
	for _, s := range m.active {
		all++
		if s.who.UserID == user {
			mine++
		}
	}
	return
}

func (m *Manager) admitLocked(user string, t Target) error {
	if m.closed {
		return errors.New("the server is shutting down")
	}
	if t.Kind == KindOLT && m.lim.OLTShells > 0 {
		n := 0
		var first *session
		for _, s := range m.active {
			if s.target.Kind == KindOLT {
				n++
				if first == nil || s.started.Before(first.started) {
					first = s
				}
			}
		}
		if n >= m.lim.OLTShells {
			return &OLTShellError{User: first.who.User, Label: first.target.Label, Since: first.started}
		}
	}
	mine, all := m.countLocked(user)
	switch {
	case mine >= m.lim.PerUser:
		return ErrUserLimit
	case all >= m.lim.Total:
		return ErrTotal
	}
	return nil
}

// Admit says whether a new session would be allowed now (the re-authentication step asks before it checks a
// password, so the answer is a clear message and not a refused socket). Redeem makes the real decision.
func (m *Manager) Admit(userID string, t Target) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.admitLocked(userID, t)
}

// Issue mints the one-time pass for opening a session on t, after the re-authentication step passed.
func (m *Manager) Issue(w Who, t Target) (string, time.Time, error) {
	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", time.Time{}, err
	}
	tok := base64.RawURLEncoding.EncodeToString(raw[:])
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.admitLocked(w.UserID, t); err != nil {
		return "", time.Time{}, err
	}
	now := m.Now()
	for k, tk := range m.tickets {
		if !now.Before(tk.expires) {
			delete(m.tickets, k)
		}
	}
	if len(m.tickets) >= 256 {
		return "", time.Time{}, errors.New("too many confirmations waiting: try again in a moment")
	}
	exp := now.Add(m.lim.TicketTTL)
	m.tickets[sha256.Sum256([]byte(tok))] = ticket{who: w, target: t.Key(), expires: exp}
	return tok, exp, nil
}

// Admission is the right to run one session: the pass was good and a slot is reserved. Run uses it up; Release
// gives the slot back when Run is never called.
type Admission struct {
	m    *Manager
	s    *session
	once sync.Once
}

// Release gives the slot back. It is safe to call after Run.
func (a *Admission) Release() { a.once.Do(func() { a.m.drop(a.s) }) }

func (m *Manager) drop(s *session) {
	m.mu.Lock()
	delete(m.active, s.id)
	m.mu.Unlock()
}

// Redeem uses the pass up (it works once) and reserves a slot. The pass must have been minted for this user, this
// admin session and this target, and be younger than the TTL.
func (m *Manager) Redeem(token string, w Who, t Target) (*Admission, error) {
	key := sha256.Sum256([]byte(token))
	m.mu.Lock()
	defer m.mu.Unlock()
	tk, ok := m.tickets[key]
	delete(m.tickets, key) // single use: even a failed attempt burns the pass
	if token == "" || !ok || !m.Now().Before(tk.expires) || tk.who.UserID != w.UserID || tk.who.SessionID != w.SessionID || tk.target != t.Key() {
		return nil, ErrTicket
	}
	if err := m.admitLocked(w.UserID, t); err != nil {
		return nil, err
	}
	var raw [9]byte
	_, _ = rand.Read(raw[:])
	s := &session{id: base64.RawURLEncoding.EncodeToString(raw[:]), who: w, target: t, started: time.Now()}
	s.act.Store(time.Now().UnixNano())
	m.active[s.id] = s
	return &Admission{m: m, s: s}, nil
}

// ActiveCount is how many sessions are open.
func (m *Manager) ActiveCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.active)
}

// Shutdown ends every session and refuses new ones.
func (m *Manager) Shutdown() {
	m.mu.Lock()
	m.closed = true
	var cancels []func(string)
	for _, s := range m.active {
		if s.end != nil {
			cancels = append(cancels, s.end)
		}
	}
	m.mu.Unlock()
	for _, c := range cancels {
		c("the server is shutting down")
	}
}

type session struct {
	id      string
	who     Who
	target  Target
	started time.Time
	act     atomic.Int64        // the last byte in either direction (unix nanoseconds)
	end     func(reason string) // set by Run
	pending string              // a close asked for before Run began
}

// SessionInfo describes one live session for the list the owner can close from.
type SessionInfo struct {
	ID, Key, Kind, Label, User, IP string
	Started                        time.Time
	Idle                           time.Duration
}

// Sessions lists the live sessions, oldest first.
func (m *Manager) Sessions() []SessionInfo {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]SessionInfo, 0, len(m.active))
	for _, s := range m.active {
		out = append(out, SessionInfo{ID: s.id, Key: s.target.Key(), Kind: s.target.Kind, Label: s.target.Label, User: s.who.User, IP: s.who.IP,
			Started: s.started, Idle: time.Since(time.Unix(0, s.act.Load()))})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Started.Before(out[j].Started) })
	return out
}

// ErrNoSession is returned by Close for a session that is not (or no longer) live.
var ErrNoSession = errors.New("that terminal session is not open any more")

// Close ends a live session on behalf of by (an owner's break-glass). The person at the terminal is told who closed it,
// and the audit log records the close.
func (m *Manager) Close(id string, by Who) error {
	m.mu.Lock()
	s := m.active[id]
	if s == nil {
		m.mu.Unlock()
		return ErrNoSession
	}
	reason := "closed by " + by.User + " from the live sessions list"
	end := s.end
	if end == nil {
		s.pending = reason
	}
	m.mu.Unlock()
	m.log.Event(by, s.target, s.id, fmt.Sprintf("terminal session %s on %s \"%s\" (opened by %s) closed by %s from the live sessions list", s.id, s.target.Kind, s.target.Label, s.who.User, by.User))
	if end != nil {
		end(reason)
	}
	return nil
}

// control messages, server to browser (text frames).
type ctl struct {
	T   string `json:"t"`
	S   string `json:"s,omitempty"`   // state: connecting, connected
	Msg string `json:"msg,omitempty"` // end, warn, extended: in words
	// Until is when an OLT session ends (unix milliseconds); with Extend set the page offers "Extend".
	Until  int64 `json:"until,omitempty"`
	Extend bool  `json:"extend,omitempty"`
}

// Banner is the first thing a session prints.
func Banner(t Target, l Limits) string {
	what := "router"
	if t.Kind == KindOLT {
		what = "OLT"
	}
	extra := ""
	if t.Kind == KindOLT && l.ExtendBy > 0 {
		extra = fmt.Sprintf(" (you can extend it by %s when asked). While it is open the OLT's status does not update and new ONUs are not authorised, so close it when you are done", dur(l.ExtendBy))
	}
	return fmt.Sprintf("\x1b[1;33m*** LIVE %s: %s ***\x1b[0m\r\n"+
		"\x1b[33mThis is the real device. Everything you type is recorded in the audit log with your name.\r\n"+
		"Idle limit %s, session limit %s%s. Ctrl+C goes to the device.\x1b[0m\r\n\r\n",
		strings.ToUpper(what), t.Label, dur(l.Idle), dur(l.life(t.Kind)), extra)
}

// DurText renders a limit the way the banner and the page say it ("15 min", "1 h").
func DurText(d time.Duration) string { return dur(d) }

func dur(d time.Duration) string {
	if d%time.Hour == 0 && d >= time.Hour {
		return fmt.Sprintf("%d h", d/time.Hour)
	}
	if d >= time.Minute {
		return fmt.Sprintf("%d min", int(d.Round(time.Minute)/time.Minute))
	}
	return d.Round(time.Millisecond).String()
}

// Run runs the session until it ends, then closes the peer. valid is asked now and then whether the user's sign-in
// still stands (nil: always). It always logs Begin and End.
func (m *Manager) Run(ctx context.Context, adm *Admission, p Peer, cols, rows int, valid func() bool) {
	s := adm.s
	defer adm.Release()
	start := time.Now()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	var (
		reasonMu sync.Mutex
		reason   string
	)
	finish := func(r string) {
		reasonMu.Lock()
		if reason == "" {
			reason = r
		}
		reasonMu.Unlock()
		cancel()
	}
	m.mu.Lock()
	s.end = finish
	pend := s.pending
	m.mu.Unlock()
	m.log.Begin(s.who, s.target, s.id)
	if pend != "" {
		finish(pend)
	}

	var wmu sync.Mutex
	send := func(f Frame) error {
		wmu.Lock()
		defer wmu.Unlock()
		wctx, c := context.WithTimeout(context.Background(), 15*time.Second) // not ctx: cancelling a write closes the socket
		defer c()
		return p.Write(wctx, f)
	}
	sendCtl := func(c ctl) {
		b, _ := json.Marshal(c)
		_ = send(Frame{Text: true, Data: b})
	}

	var in, out, lines atomic.Int64
	conclude := func() {
		reasonMu.Lock()
		r := reason
		reasonMu.Unlock()
		if r == "" {
			r = "ended"
		}
		// the end message needs a live context of its own: ctx is already cancelled here
		ectx, c := context.WithTimeout(context.Background(), 3*time.Second)
		b, _ := json.Marshal(ctl{T: "end", Msg: r})
		wmu.Lock()
		_ = p.Write(ectx, Frame{Text: true, Data: b})
		wmu.Unlock()
		c()
		// the record comes first: closing waits for the browser to answer the close, which it may never do
		m.log.End(s.who, s.target, s.id, Summary{Started: start, Ended: time.Now(), Reason: r, In: in.Load(), Out: out.Load(), Lines: int(lines.Load())})
		p.Close(r)
	}

	_ = send(Frame{Data: []byte(Banner(s.target, m.lim))})
	sendCtl(ctl{T: "state", S: "connecting"})
	octx, ocancel := context.WithTimeout(ctx, m.lim.Connect)
	ot := s.target
	ot.By = s.who.User
	conn, err := m.open(octx, ot, clamp(cols, 20, 500, 80), clamp(rows, 5, 200, 24))
	ocancel()
	if err != nil {
		if ctx.Err() != nil {
			finish("cancelled while connecting")
		} else {
			finish("could not connect: " + oneLine(err.Error()))
		}
		conclude()
		return
	}
	defer conn.Close()
	sendCtl(ctl{T: "state", S: "connected"})

	touch := func() { s.act.Store(time.Now().UnixNano()) }
	idleFor := func() time.Duration { return time.Since(time.Unix(0, s.act.Load())) }
	touch()
	// the end of the session: fixed for a router, extendable for an OLT
	var dlMu sync.Mutex
	deadline := time.Now().Add(m.lim.life(s.target.Kind))
	canExtend := s.target.Kind == KindOLT && m.lim.ExtendBy > 0

	tr := newTracker(m.lim.MaxLines, func(l string) string {
		if m.Redact != nil {
			return m.Redact(s.target.Kind, l)
		}
		return l
	})
	var trMu sync.Mutex

	var wg sync.WaitGroup
	// device -> browser
	wg.Add(1)
	go func() {
		defer wg.Done()
		buf := make([]byte, 8192)
		for {
			n, err := conn.Read(buf)
			if n > 0 {
				touch()
				chunk := buf[:n]
				over := false
				if room := m.lim.MaxOutput - out.Load(); int64(n) > room {
					chunk = chunk[:max(room, 0)]
					over = true
				}
				trMu.Lock()
				tr.feedOutput(chunk)
				trMu.Unlock()
				out.Add(int64(len(chunk)))
				if len(chunk) > 0 {
					if werr := send(Frame{Data: append([]byte(nil), chunk...)}); werr != nil {
						finish("the browser went away")
						return
					}
				}
				if over {
					finish(fmt.Sprintf("output limit reached (%d MiB): the session was closed", m.lim.MaxOutput>>20))
					return
				}
			}
			if err != nil {
				if err == io.EOF {
					finish("the device closed the session")
				} else {
					finish("the device connection ended: " + oneLine(err.Error()))
				}
				return
			}
		}
	}()
	// browser -> device
	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			f, err := p.Read(context.Background()) // Close (in conclude) unblocks it
			if err != nil {
				finish("you disconnected")
				return
			}
			if f.Text {
				var c struct {
					T    string `json:"t"`
					C, R int
				}
				if json.Unmarshal(f.Data, &c) != nil {
					continue
				}
				switch c.T {
				case "resize":
					conn.Resize(clamp(c.C, 20, 500, 80), clamp(c.R, 5, 200, 24))
				case "bye":
					finish("you closed the session")
					return
				case "extend":
					dlMu.Lock()
					ok := canExtend && time.Until(deadline) <= m.lim.Warn
					if ok {
						deadline = deadline.Add(m.lim.ExtendBy)
					}
					until := deadline
					dlMu.Unlock()
					if ok {
						m.log.Event(s.who, s.target, s.id, fmt.Sprintf("terminal session %s on %s extended by %s: it now ends at %s",
							s.id, s.target.Kind+` "`+s.target.Label+`"`, dur(m.lim.ExtendBy), until.In(time.FixedZone("EAT", 3*3600)).Format("2 Jan 2006, 15:04:05")))
						sendCtl(ctl{T: "extended", Until: until.UnixMilli(), Msg: "Extended by " + dur(m.lim.ExtendBy)})
						_ = send(Frame{Data: []byte("\r\n\x1b[33m[session extended by " + dur(m.lim.ExtendBy) + "]\x1b[0m\r\n")})
					}
				}
				continue
			}
			if len(f.Data) == 0 {
				continue
			}
			touch()
			trMu.Lock()
			committed, over := tr.feedInput(f.Data)
			trMu.Unlock()
			// every line is logged before the device sees it
			for _, l := range committed {
				if err := m.log.Line(s.who, s.target, s.id, l); err != nil {
					finish("the audit log could not be written, so the session was closed: " + oneLine(err.Error()))
					return
				}
				lines.Add(1)
			}
			if over {
				finish(fmt.Sprintf("transcript limit reached (%d lines): the session was closed so that nothing goes unrecorded", m.lim.MaxLines))
				return
			}
			in.Add(int64(len(f.Data)))
			if _, err := conn.Write(f.Data); err != nil {
				finish("the device connection ended: " + oneLine(err.Error()))
				return
			}
		}
	}()
	// limits and housekeeping
	wg.Add(1)
	go func() {
		defer wg.Done()
		var warnedFor time.Time
		tick := time.NewTicker(tickEvery(m.lim))
		defer tick.Stop()
		lastPing, lastCheck := time.Now(), time.Now()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
				dlMu.Lock()
				dl := deadline
				dlMu.Unlock()
				if !time.Now().Before(dl) {
					finish(fmt.Sprintf("session length limit reached (%s)", dur(m.lim.life(s.target.Kind))))
					return
				}
				if canExtend && m.lim.Warn > 0 && time.Until(dl) <= m.lim.Warn && !warnedFor.Equal(dl) {
					warnedFor = dl
					left := time.Until(dl).Round(time.Second)
					msg := fmt.Sprintf("This OLT session ends in %s. While it is open the OLT's status does not update and new ONUs are not authorised. Extend it only if you are still working.", dur(left))
					sendCtl(ctl{T: "warn", Until: dl.UnixMilli(), Extend: true, Msg: msg})
					_ = send(Frame{Data: []byte("\r\n\x1b[1;33m[" + msg + "]\x1b[0m\r\n")})
				}
				if idleFor() >= m.lim.Idle {
					finish(fmt.Sprintf("closed after %s without activity", dur(m.lim.Idle)))
					return
				}
				if valid != nil && time.Since(lastCheck) >= m.lim.Recheck {
					lastCheck = time.Now()
					if !valid() {
						finish("your sign-in ended")
						return
					}
				}
				if time.Since(lastPing) >= m.lim.KeepAlive {
					lastPing = time.Now()
					pctx, c := context.WithTimeout(context.Background(), 10*time.Second)
					err := p.Ping(pctx)
					c()
					if err != nil && ctx.Err() == nil {
						finish("the browser went away")
						return
					}
				}
			}
		}
	}()
	<-ctx.Done()
	_ = conn.Close() // unblocks the device reader
	conclude()       // sends the reason, then closes the peer, which unblocks the browser reader
	wg.Wait()
}

func tickEvery(l Limits) time.Duration {
	d := time.Second
	for _, x := range []time.Duration{l.Idle / 4, l.Recheck, l.KeepAlive, l.MaxLife / 10, l.OLTLife / 10, l.Warn / 4} {
		if x > 0 && x < d {
			d = x
		}
	}
	if d < 2*time.Millisecond {
		d = 2 * time.Millisecond
	}
	return d
}

func clamp(v, lo, hi, def int) int {
	if v == 0 {
		return def
	}
	return min(max(v, lo), hi)
}

func oneLine(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > 200 {
		s = s[:200] + "..."
	}
	return s
}
