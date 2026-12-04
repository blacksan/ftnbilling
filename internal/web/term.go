package web

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/coder/websocket"

	"ispbill/internal/authn"
	"ispbill/internal/olt"
	"ispbill/internal/routeros"
	"ispbill/internal/store"
	"ispbill/internal/term"
)

// The live terminal of the Tools page: a real-time session with a router or an OLT over a WebSocket, in a dialog on
// the Tools page or on a page of its own (/admin/tools/term). Owners only, and only after the password and the
// authenticator code are entered again for each session (a one-time pass, 30 s, single use). Everything typed is
// recorded in the audit log. The rules and the session loop are in internal/term.

func (s *Server) termRoutes(get, post func(string, http.HandlerFunc)) {
	get("/admin/tools/term", s.termPage)
	post("/admin/tools/term/auth", s.termAuth)
	get("/admin/tools/term/ws", s.termWS)
}

// SetTermLimits replaces the terminal limits (tests).
func (s *Server) SetTermLimits(l term.Limits) {
	s.term = term.NewManager(l, s.openTerm, termLog{s})
	s.term.Redact = termRedact
}

// SetTermOpener replaces how a session reaches its device (tests that want no router or OLT at all).
func (s *Server) SetTermOpener(o term.Opener) {
	s.term = term.NewManager(s.term.Limits(), o, termLog{s})
	s.term.Redact = termRedact
}

func (s *Server) initTerm() {
	s.term = term.NewManager(term.DefaultLimits(), s.openTerm, termLog{s})
	s.term.Redact = termRedact
}

// CloseTerminals ends every live terminal session (server shutdown).
func (s *Server) CloseTerminals() { s.term.Shutdown() }

// termRedact hides what looks like a password in a line before it is logged.
func termRedact(kind, line string) string {
	if kind == term.KindOLT {
		return olt.Redact(line)
	}
	return routeros.Classify(line).Redacted
}

// termTarget finds the device a "router:<id>" or "olt:<id>" names, among the ones the signed-in user may reach.
func (s *Server) termTarget(r *http.Request, key string) (term.Target, error) {
	kind, id, ok := term.ParseKey(key)
	if !ok {
		return term.Target{}, errors.New("choose a router or an OLT")
	}
	switch kind {
	case term.KindRouter:
		for _, st := range s.toolSites(r) {
			if st.ID == id {
				if _, isEx := s.mgr.Router(id).(routeros.Executor); !isEx {
					return term.Target{}, errors.New("this router's connection cannot run commands")
				}
				return term.Target{Kind: kind, ID: id, Label: st.Name, SiteID: id}, nil
			}
		}
	case term.KindOLT:
		if s.olt == nil {
			return term.Target{}, errors.New("OLT management is not available in this build")
		}
		for _, o := range s.consoleOLTs(r) {
			if o.ID == id {
				var site string
				s.st.View(func(d *store.Data) { site = d.Equipment[id].SiteID })
				return term.Target{Kind: kind, ID: id, Label: o.Name, SiteID: site, EquipmentID: id}, nil
			}
		}
	}
	return term.Target{}, errors.New("that device is not available to you")
}

// openTerm is the term.Opener: it connects to the device. An OLT gets a real SSH shell; a router gets a persistent
// command session over its REST call (see routerSession).
func (s *Server) openTerm(ctx context.Context, t term.Target, cols, rows int) (term.Conn, error) {
	switch t.Kind {
	case term.KindOLT:
		if s.olt == nil {
			return nil, errors.New("OLT management is not available in this build")
		}
		return s.olt.OpenShell(ctx, t.ID, cols, rows)
	case term.KindRouter:
		ex, ok := s.mgr.Router(t.ID).(routeros.Executor)
		if !ok {
			return nil, errors.New("this router's connection cannot run commands")
		}
		return term.NewLineConn(t.Label+" > ", func(ctx context.Context, line string) (string, error) {
			return ex.Execute(ctx, line)
		}), nil
	}
	return nil, errors.New("unknown device")
}

// ---- the standalone page -------------------------------------------------------------------------------------

type termView struct {
	Key, Label, Kind string
	Standalone       bool
}

func (s *Server) termPage(w http.ResponseWriter, r *http.Request) {
	t, err := s.termTarget(r, r.URL.Query().Get("target"))
	if err != nil {
		s.notice(w, r, http.StatusNotFound, "Live terminal", "Error: "+err.Error()+".", "/admin/tools", "Back to Tools")
		return
	}
	p := s.page(r, "set-tools")
	p.Data = map[string]any{"Term": termView{Key: t.Key(), Label: t.Label, Kind: t.Kind, Standalone: true}}
	w.Header().Set("Cache-Control", "no-store")
	s.render(w, "admin_term", p)
}

// ---- re-authentication -----------------------------------------------------------------------------------------

type termAuthOut struct {
	Ticket  string `json:"ticket,omitempty"`
	Expires int    `json:"expires_in,omitempty"`
	Error   string `json:"error,omitempty"`
}

func termJSON(w http.ResponseWriter, status int, v termAuthOut, retry int) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if retry > 0 {
		w.Header().Set("Retry-After", strconv.Itoa(retry))
	}
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// termAuth is the step before a session: the password and the authenticator code are checked again, and a one-time
// pass for that one target comes back. The pass opens the socket within 30 s, once.
func (s *Server) termAuth(w http.ResponseWriter, r *http.Request) {
	u, _ := userOf(r)
	sess, _ := sessOf(r)
	if u.Role != store.RoleOwner {
		termJSON(w, http.StatusForbidden, termAuthOut{Error: "Only an owner can open a live terminal."}, 0)
		return
	}
	ip := realIP(r)
	t, err := s.termTarget(r, r.PostFormValue("target"))
	if err != nil {
		termJSON(w, http.StatusNotFound, termAuthOut{Error: capital(err.Error()) + "."}, 0)
		return
	}
	// A clear message first, so a refused session does not use up a code.
	if err := s.term.Admit(u.ID); err != nil {
		termJSON(w, http.StatusTooManyRequests, termAuthOut{Error: capital(err.Error()) + "."}, 0)
		return
	}
	res := s.passCodeCheck(r, u, ip, r.PostFormValue("password"), authn.NormalizeCode(r.PostFormValue("code")))
	if res.status != 0 {
		if res.status == http.StatusUnauthorized {
			s.authn.AuditNow(u.Username, ip, "terminal: re-authentication failed for "+t.Kind+" "+t.Label)
		}
		termJSON(w, res.status, termAuthOut{Error: res.msg}, res.retry)
		return
	}
	tok, _, err := s.term.Issue(term.Who{UserID: u.ID, User: u.Username, IP: ip, SessionID: sess.ID}, t)
	if err != nil {
		termJSON(w, http.StatusTooManyRequests, termAuthOut{Error: capital(err.Error()) + "."}, 0)
		return
	}
	s.authn.AuditNow(u.Username, ip, "terminal: re-authentication passed for "+t.Kind+" "+t.Label)
	termJSON(w, http.StatusOK, termAuthOut{Ticket: tok, Expires: int(s.term.Limits().TicketTTL / time.Second)}, 0)
}

func capital(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// ---- the socket ------------------------------------------------------------------------------------------------

// wsPeer is the browser side of a session.
type wsPeer struct{ c *websocket.Conn }

func (p wsPeer) Read(ctx context.Context) (term.Frame, error) {
	typ, b, err := p.c.Read(ctx)
	return term.Frame{Text: typ == websocket.MessageText, Data: b}, err
}

func (p wsPeer) Write(ctx context.Context, f term.Frame) error {
	typ := websocket.MessageBinary
	if f.Text {
		typ = websocket.MessageText
	}
	return p.c.Write(ctx, typ, f.Data)
}

func (p wsPeer) Ping(ctx context.Context) error { return p.c.Ping(ctx) }

func (p wsPeer) Close(reason string) {
	if len(reason) > 100 {
		reason = reason[:100]
	}
	reason = strings.ToValidUTF8(reason, "?")
	_ = p.c.Close(websocket.StatusNormalClosure, reason)
}

// termWS upgrades to a WebSocket and runs the session. The guard has already checked the sign-in and the owner role
// (minRole); the socket then needs the one-time pass from termAuth, minted in this same admin session for this same
// target. Without it nothing is upgraded and no device is contacted.
func (s *Server) termWS(w http.ResponseWriter, r *http.Request) {
	u, _ := userOf(r)
	sess, _ := sessOf(r)
	if u.Role != store.RoleOwner {
		http.Error(w, "owners only", http.StatusForbidden)
		return
	}
	if !s.sameOrigin(r) {
		http.Error(w, "cross-site request refused", http.StatusForbidden)
		return
	}
	t, err := s.termTarget(r, r.URL.Query().Get("target"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	who := term.Who{UserID: u.ID, User: u.Username, IP: realIP(r), SessionID: sess.ID}
	adm, err := s.term.Redeem(r.URL.Query().Get("ticket"), who, t)
	if err != nil {
		code := http.StatusForbidden
		if errors.Is(err, term.ErrUserLimit) || errors.Is(err, term.ErrTotal) {
			code = http.StatusTooManyRequests
		}
		http.Error(w, err.Error(), code)
		return
	}
	var patterns []string
	if pu, perr := url.Parse(s.cfg.PublicBaseURL); perr == nil && pu.Host != "" {
		patterns = append(patterns, pu.Host)
	}
	c, err := websocket.Accept(w, r, &websocket.AcceptOptions{OriginPatterns: patterns, CompressionMode: websocket.CompressionDisabled})
	if err != nil {
		adm.Release()
		return
	}
	c.SetReadLimit(64 << 10)
	cookie := ""
	if ck, cerr := r.Cookie(s.sessionCookieName()); cerr == nil {
		cookie = ck.Value
	}
	valid := func() bool {
		ss, uu, ok := s.authn.Session(cookie)
		return ok && ss.ID == sess.ID && ss.MFA && uu.ID == u.ID && uu.Role == store.RoleOwner
	}
	cols, _ := strconv.Atoi(r.URL.Query().Get("cols"))
	rows, _ := strconv.Atoi(r.URL.Query().Get("rows"))
	s.term.Run(context.Background(), adm, wsPeer{c}, cols, rows, valid)
}

// ---- the transcript --------------------------------------------------------------------------------------------

// termLog writes a session's transcript into the audit log (the events the Audit tab shows): who, which device, when,
// every line sent, and how the session ended.
type termLog struct{ s *Server }

func (l termLog) add(w term.Who, t term.Target, msg string) error {
	msg = strings.ToValidUTF8(msg, "?")
	if r := []rune(msg); len(r) > 3800 {
		msg = string(r[:3800])
	}
	return l.s.st.Update(func(d *store.Data) error {
		d.AddEvent(store.Event{Time: l.s.svc.Now(), Kind: "audit", SiteID: t.SiteID, EquipmentID: t.EquipmentID, Actor: w.User, IP: w.IP, Msg: msg})
		return nil
	})
}

func what(t term.Target) string { return t.Kind + ` "` + t.Label + `"` }

func (l termLog) Begin(w term.Who, t term.Target, id string) {
	_ = l.add(w, t, fmt.Sprintf("terminal session %s opened on %s", id, what(t)))
}

func (l termLog) Line(w term.Who, t term.Target, id, line string) error {
	return l.add(w, t, fmt.Sprintf("terminal session %s on %s sent: %s", id, what(t), line))
}

func (l termLog) End(w term.Who, t term.Target, id string, s term.Summary) {
	_ = l.add(w, t, fmt.Sprintf("terminal session %s on %s ended: %s. %d lines sent, %d bytes typed, %d bytes shown, lasted %s",
		id, what(t), s.Reason, s.Lines, s.In, s.Out, s.Ended.Sub(s.Started).Round(time.Second)))
}
