package web_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"

	"ispbill/internal/store"
	"ispbill/internal/term"
)

// The live terminal. Nothing here reaches a device: the router is the in-memory mock, the OLT is the fake SSH OLT
// listening on 127.0.0.1, and tests that need no device at all swap the opener for a counter.

type termRig struct {
	*rfRig
	site string
}

func newTermRig(t *testing.T) *termRig {
	t.Helper()
	r := newRFRig(t)
	tr := &termRig{rfRig: r, site: r.a.site}
	// A session logs its end after the test body returns: let every one finish before the data directory is removed.
	t.Cleanup(func() {
		for i := 0; i < 500; i++ {
			begun, ended := 0, 0
			for _, e := range tr.termEvents() {
				if strings.Contains(e, " opened on ") {
					begun++
				}
				if strings.Contains(e, " ended: ") {
					ended++
				}
			}
			if begun == ended {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
	})
	return tr
}

func (r *termRig) key(kind string) string {
	if kind == "olt" {
		return "olt:" + r.olt
	}
	return "router:" + r.site
}

// auth runs the re-authentication step as browser b and returns the status, the ticket and the error text.
func (r *termRig) auth(t *testing.T, b *browser, w *who, key, password string) (int, string, string) {
	t.Helper()
	form := url.Values{"target": {key}, "password": {password}, "code": {w.Code(t, r.a.st)}}
	resp := b.Do(r.a.cl, r.a.ts.URL, "POST", "/admin/tools/term/auth", form)
	var out struct{ Ticket, Error string }
	b2, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	_ = json.Unmarshal(b2, &out)
	return resp.StatusCode, out.Ticket, out.Error
}

func (r *termRig) dial(b *browser, key, ticket string, hdr map[string]string) (*websocket.Conn, *http.Response, error) {
	return r.dialWith(b, key, "", []string{"ftn.term.1", "ticket." + ticket}, hdr)
}

// dialWith opens the socket with an exact query and subprotocol list.
func (r *termRig) dialWith(b *browser, key, extraQuery string, protos []string, hdr map[string]string) (*websocket.Conn, *http.Response, error) {
	h := http.Header{}
	h.Set("Cookie", b.Cookie.String())
	h.Set("Origin", r.a.ts.URL)
	for k, v := range hdr {
		h.Set(k, v)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	u := "ws" + strings.TrimPrefix(r.a.ts.URL, "http") + "/admin/tools/term/ws?cols=100&rows=30&target=" + url.QueryEscape(key) + extraQuery
	return websocket.Dial(ctx, u, &websocket.DialOptions{HTTPHeader: h, Subprotocols: protos})
}

// until reads frames until the terminal text holds want (or an end message arrives) and returns what was shown.
func until(t *testing.T, c *websocket.Conn, want string) (shown, end string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	var sb strings.Builder
	for !strings.Contains(sb.String(), want) {
		typ, b, err := c.Read(ctx)
		if err != nil {
			t.Fatalf("waiting for %q: %v (have %q)", want, err, sb.String())
		}
		if typ == websocket.MessageText {
			var m struct{ T, Msg string }
			_ = json.Unmarshal(b, &m)
			if m.T == "end" {
				return sb.String(), m.Msg
			}
			continue
		}
		sb.Write(b)
	}
	return sb.String(), ""
}

func (r *termRig) termEvents() []string {
	var out []string
	r.a.st.View(func(d *store.Data) {
		for _, e := range d.Events {
			if strings.Contains(e.Msg, "terminal") && e.Kind == "audit" {
				out = append(out, e.Actor+" | "+e.IP+" | "+e.Msg)
			}
		}
	})
	return out
}

func (r *termRig) get(t *testing.T, b *browser, path string, hdr map[string]string) (int, string) {
	t.Helper()
	req, _ := http.NewRequest("GET", r.a.ts.URL+path, nil)
	req.AddCookie(b.Cookie)
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	resp, err := r.a.cl.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, body(t, resp)
}

// ---- roles ------------------------------------------------------------------------------------------------------

func TestTermOwnersOnlyOnThePageTheReauthAndTheSocket(t *testing.T) {
	r := newTermRig(t)
	var opened atomic.Int32
	r.a.srv.SetTermOpener(func(ctx context.Context, tg term.Target, cols, rows int) (term.Conn, error) {
		opened.Add(1)
		return nil, io.EOF
	})
	for _, role := range []string{"operator", "viewer"} {
		b := r.roles[role]
		if code, _ := r.get(t, b, "/admin/tools/term?target="+url.QueryEscape(r.key("router")), nil); code != 403 {
			t.Errorf("%s: page %d", role, code)
		}
		if code, _ := r.get(t, b, "/admin/tools/term/ws?target="+url.QueryEscape(r.key("olt")), nil); code != 403 {
			t.Errorf("%s: socket (plain GET) %d", role, code)
		}
		if _, resp, err := r.dial(b, r.key("router"), "anything", nil); err == nil || resp == nil || resp.StatusCode != 403 {
			t.Errorf("%s: socket upgrade: %v %v", role, resp, err)
		}
		resp := b.Do(r.a.cl, r.a.ts.URL, "POST", "/admin/tools/term/auth", url.Values{"target": {r.key("router")}, "password": {longPW}, "code": {"123456"}})
		if resp.StatusCode != 403 {
			t.Errorf("%s: auth %d", role, resp.StatusCode)
		}
		resp.Body.Close()
	}
	// signed out
	resp, err := r.a.cl.Get(r.a.ts.URL + "/admin/tools/term?target=" + url.QueryEscape(r.key("router")))
	if err != nil || resp.StatusCode != 303 || !strings.HasPrefix(resp.Header.Get("Location"), "/admin/login") {
		t.Errorf("signed out: %v %v", resp, err)
	}
	if opened.Load() != 0 {
		t.Fatal("a device was contacted for a refused request")
	}
	// the owner gets the page, for a router and for an OLT
	for _, kind := range []string{"router", "olt"} {
		code, page := r.get(t, r.a.br, "/admin/tools/term?target="+url.QueryEscape(r.key(kind)), nil)
		if code != 200 || !strings.Contains(page, `data-target="`+r.key(kind)+`"`) || !strings.Contains(page, `name="password"`) || !strings.Contains(page, `/static/term.js?v=`) {
			t.Errorf("owner %s page: %d", kind, code)
		}
	}
	if code, _ := r.get(t, r.a.br, "/admin/tools/term?target=router:nope", nil); code != 404 {
		t.Errorf("unknown device: %d", code)
	}
	if code, _ := r.get(t, r.a.br, "/admin/tools/term", nil); code != 404 {
		t.Errorf("no target: %d", code)
	}
}

// ---- no session without the re-authentication ---------------------------------------------------------------------

func TestTermCannotBeOpenedWithoutTheReauthToken(t *testing.T) {
	r := newTermRig(t)
	var opened atomic.Int32
	r.a.srv.SetTermOpener(func(ctx context.Context, tg term.Target, cols, rows int) (term.Conn, error) {
		opened.Add(1)
		return nil, io.EOF
	})
	for name, tok := range map[string]string{"none": "", "made up": "abcdefghijklmnopqrstuvwxyz0123456789ABCDEFG", "a CSRF token": r.a.br.CSRF} {
		c, resp, err := r.dial(r.a.br, r.key("olt"), tok, nil)
		if err == nil {
			c.CloseNow()
			t.Errorf("%s: the socket opened", name)
			continue
		}
		if resp == nil || resp.StatusCode != 403 {
			t.Errorf("%s: %v %v", name, resp, err)
		}
	}
	if opened.Load() != 0 || len(r.termEvents()) != 0 {
		t.Fatalf("a device was contacted (%d) or a session logged (%v) without a pass", opened.Load(), r.termEvents())
	}
}

func TestTermReauthNeedsThePasswordAndAFreshCode(t *testing.T) {
	r := newTermRig(t)
	owner := r.a.owner
	if st, tok, msg := r.auth(t, r.a.br, owner, r.key("router"), "wrong password"); st != 401 || tok != "" || !strings.Contains(msg, "Wrong password or code") {
		t.Fatalf("wrong password: %d %q %q", st, tok, msg)
	}
	resp := r.a.br.Do(r.a.cl, r.a.ts.URL, "POST", "/admin/tools/term/auth", url.Values{"target": {r.key("router")}, "password": {pw}, "code": {"000000"}})
	var out struct{ Ticket, Error string }
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	_ = json.Unmarshal(b, &out)
	if resp.StatusCode != 401 || out.Ticket != "" {
		t.Fatalf("wrong code: %d %s", resp.StatusCode, b)
	}
	if st, tok, _ := r.auth(t, r.a.br, owner, "router:nope", pw); st != 404 || tok != "" {
		t.Fatalf("unknown device: %d", st)
	}
	st, tok, _ := r.auth(t, r.a.br, owner, r.key("router"), pw)
	if st != 200 || len(tok) < 32 {
		t.Fatalf("right password and code: %d %q", st, tok)
	}
	ev := strings.Join(r.termEvents(), "\n")
	if !strings.Contains(ev, "re-authentication failed") || !strings.Contains(ev, "re-authentication passed") {
		t.Fatalf("audit lacks the step-up trail:\n%s", ev)
	}
	// the CSRF check applies to the step like any POST
	req, _ := http.NewRequest("POST", r.a.ts.URL+"/admin/tools/term/auth", strings.NewReader(url.Values{"target": {r.key("router")}, "password": {pw}}.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.AddCookie(r.a.br.Cookie)
	if resp, err := r.a.cl.Do(req); err != nil || resp.StatusCode != 403 {
		t.Fatalf("without a CSRF token: %v %v", resp, err)
	}
}

func TestTermTicketIsSingleUseAndBoundToDeviceAndSession(t *testing.T) {
	r := newTermRig(t)
	owner := r.a.owner
	_, tok, _ := r.auth(t, r.a.br, owner, r.key("router"), pw)

	// another device
	if c, resp, err := r.dial(r.a.br, r.key("olt"), tok, nil); err == nil || resp.StatusCode != 403 {
		if c != nil {
			c.CloseNow()
		}
		t.Fatalf("a router pass opened an OLT: %v %v", resp, err)
	}
	// a wrong attempt burned it
	if c, _, err := r.dial(r.a.br, r.key("router"), tok, nil); err == nil {
		c.CloseNow()
		t.Fatal("the pass survived a wrong attempt")
	}

	// another browser session of the same owner
	_, tok, _ = r.auth(t, r.a.br, owner, r.key("router"), pw)
	other := signIn(t, r.a.ts, r.a.srv, r.a.st, owner)
	if c, _, err := r.dial(other, r.key("router"), tok, nil); err == nil {
		c.CloseNow()
		t.Fatal("a pass minted in one browser opened a session in another")
	}

	// the right use works once
	_, tok, _ = r.auth(t, r.a.br, owner, r.key("router"), pw)
	c, _, err := r.dial(r.a.br, r.key("router"), tok, nil)
	if err != nil {
		t.Fatal(err)
	}
	until(t, c, "LIVE ROUTER")
	c.CloseNow()
	if c2, _, err := r.dial(r.a.br, r.key("router"), tok, nil); err == nil {
		c2.CloseNow()
		t.Fatal("a pass opened two sessions")
	}
}

func TestTermSocketRefusesOtherSites(t *testing.T) {
	r := newTermRig(t)
	_, tok, _ := r.auth(t, r.a.br, r.a.owner, r.key("router"), pw)
	if c, resp, err := r.dial(r.a.br, r.key("router"), tok, map[string]string{"Origin": "https://evil.example"}); err == nil || resp == nil || resp.StatusCode != 403 {
		if c != nil {
			c.CloseNow()
		}
		t.Fatalf("a cross-site socket opened: %v %v", resp, err)
	}
}

// ---- a session, end to end -----------------------------------------------------------------------------------------

func TestTermRouterSessionRunsLinesAndRecordsThem(t *testing.T) {
	r := newTermRig(t)
	_, tok, _ := r.auth(t, r.a.br, r.a.owner, r.key("router"), pw)
	c, _, err := r.dial(r.a.br, r.key("router"), tok, map[string]string{"X-Forwarded-For": "203.0.113.9"})
	if err != nil {
		t.Fatal(err)
	}
	defer c.CloseNow()
	shown, _ := until(t, c, "Block A > ")
	for _, w := range []string{"LIVE ROUTER: Block A", "recorded in the audit log"} {
		if !strings.Contains(shown, w) {
			t.Errorf("banner lacks %q: %q", w, shown)
		}
	}
	ctx := context.Background()
	if err := c.Write(ctx, websocket.MessageBinary, []byte("/system identity print\r")); err != nil {
		t.Fatal(err)
	}
	out, _ := until(t, c, "name: mock-router")
	if !strings.Contains(out, "/system identity print") {
		t.Fatalf("no echo: %q", out)
	}
	_ = c.Write(ctx, websocket.MessageText, []byte(`{"t":"bye"}`))
	_, end := until(t, c, "\x00never")
	if end != "you closed the session" {
		t.Fatalf("end %q", end)
	}
	waitFor(t, func() bool {
		return strings.Contains(strings.Join(r.termEvents(), "\n"), "ended: you closed the session")
	})
	if ran := r.a.rt.Executed; len(ran) != 1 || ran[len(ran)-1] != "/system identity print" {
		t.Errorf("the router mock was sent %q", ran)
	}
	ev := strings.Join(r.termEvents(), "\n")
	for _, w := range []string{"admin | ", `opened on router "Block A"`, "sent: /system identity print", "1 lines sent"} {
		if !strings.Contains(ev, w) {
			t.Errorf("audit lacks %q:\n%s", w, ev)
		}
	}
}

func TestTermOLTSessionIsARealSSHShell(t *testing.T) {
	r := newTermRig(t)
	_, tok, _ := r.auth(t, r.a.br, r.a.owner, r.key("olt"), pw)
	c, _, err := r.dial(r.a.br, r.key("olt"), tok, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer c.CloseNow()
	until(t, c, "LIVE OLT")
	until(t, c, "#") // the privileged prompt, reached with the stored login and enable passwords
	ctx := context.Background()
	for _, line := range []string{"configure terminal\r", "show version\r"} {
		if err := c.Write(ctx, websocket.MessageBinary, []byte(line)); err != nil {
			t.Fatal(err)
		}
	}
	out, _ := until(t, c, "V1600GS-R")
	if strings.Contains(out, r.oltPass) {
		t.Fatal("the OLT's password reached the browser")
	}
	_ = c.Write(ctx, websocket.MessageText, []byte(`{"t":"resize","c":120,"r":40}`))
	_ = c.Write(ctx, websocket.MessageText, []byte(`{"t":"bye"}`))
	waitFor(t, func() bool {
		return strings.Contains(strings.Join(r.termEvents(), "\n"), "ended: you closed the session")
	})
	ev := strings.Join(r.termEvents(), "\n")
	for _, w := range []string{`opened on olt "`, "sent: configure terminal", "sent: show version", "2 lines sent"} {
		if !strings.Contains(ev, w) {
			t.Errorf("audit lacks %q:\n%s", w, ev)
		}
	}
	// the events are tied to the OLT's own record
	r.a.st.View(func(d *store.Data) {
		n := 0
		for _, e := range d.Events {
			if strings.Contains(e.Msg, "terminal session") && e.EquipmentID == r.olt {
				n++
			}
		}
		if n != 4 {
			t.Errorf("%d terminal events carry the OLT's id, want 4", n)
		}
	})
}

func TestTermSessionLimitsReachTheReauthStep(t *testing.T) {
	r := newTermRig(t)
	l := term.DefaultLimits()
	l.PerUser = 1
	r.a.srv.SetTermLimits(l)
	_, tok, _ := r.auth(t, r.a.br, r.a.owner, r.key("router"), pw)
	c, _, err := r.dial(r.a.br, r.key("router"), tok, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer c.CloseNow()
	until(t, c, "Block A > ")
	st, tok2, msg := r.auth(t, r.a.br, r.a.owner, r.key("router"), pw)
	if st != 429 || tok2 != "" || !strings.Contains(msg, "most terminal sessions") {
		t.Fatalf("second session: %d %q %q", st, tok2, msg)
	}
}

func TestTermIdleTimeoutAndSignOut(t *testing.T) {
	r := newTermRig(t)
	l := term.DefaultLimits()
	l.Idle, l.Recheck = 400*time.Millisecond, 50*time.Millisecond
	r.a.srv.SetTermLimits(l)
	_, tok, _ := r.auth(t, r.a.br, r.a.owner, r.key("router"), pw)
	c, _, err := r.dial(r.a.br, r.key("router"), tok, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer c.CloseNow()
	_, end := until(t, c, "\x00never")
	if !strings.Contains(end, "without activity") {
		t.Fatalf("idle: %q", end)
	}

	// signing out ends a live session
	l.Idle = time.Hour
	r.a.srv.SetTermLimits(l)
	b2 := signIn(t, r.a.ts, r.a.srv, r.a.st, r.a.owner)
	_, tok, _ = r.auth(t, b2, r.a.owner, r.key("router"), pw)
	c2, _, err := r.dial(b2, r.key("router"), tok, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer c2.CloseNow()
	until(t, c2, "Block A > ")
	resp := b2.Do(r.a.cl, r.a.ts.URL, "POST", "/admin/logout", nil)
	resp.Body.Close()
	_, end = until(t, c2, "\x00never")
	if !strings.Contains(end, "sign-in ended") {
		t.Fatalf("sign-out: %q", end)
	}
}

// ---- the page and the policy ----------------------------------------------------------------------------------------

func TestTermToolsPageHasTheButtonsAndNoInlineScriptOrStyle(t *testing.T) {
	r := newTermRig(t)
	page := r.a.adminGet(t, "/admin/tools")
	for _, w := range []string{`data-term-open="router"`, `data-term-open="olt"`, `id="d-term"`, `data-term-dialog`, `data-term-newtab`, `data-term-close`,
		`/static/term.js?v=`, `/static/vendor/xterm/xterm.css?v=`, `data-xterm="/static/vendor/xterm/xterm.mjs?v=`, `data-fit="/static/vendor/xterm/addon-fit.mjs?v=`,
		`id="console"`, `id="olt-console"`, `action="/admin/tools/console"`, `action="/admin/tools/olt-console"`} {
		if !strings.Contains(page, w) {
			t.Errorf("Tools page lacks %q", w)
		}
	}
	if inlineScript(page) {
		t.Error("inline script on the Tools page")
	}
	i := strings.Index(page, `id="d-term"`)
	dlg := page[i : i+strings.Index(page[i:], "</dialog>")]
	if strings.Contains(dlg, "style=") {
		t.Error("inline style in the terminal dialog")
	}
	_, sp := r.get(t, r.a.br, "/admin/tools/term?target="+url.QueryEscape(r.key("router")), nil)
	if strings.Contains(sp, "style=") || inlineScript(sp) {
		t.Error("inline script or style on the standalone page")
	}
	// the single-command consoles keep their form fields
	for _, w := range []string{`name="confirm_site"`, `name="current_password"`, `name="cmd"`, `name="olt"`, `name="site"`} {
		if !strings.Contains(page, w) {
			t.Errorf("console form lost %q", w)
		}
	}
}

func TestTermCSPAllowsOnlyThisSitesSocketOnToolsPages(t *testing.T) {
	r := newTermRig(t)
	csp := func(path string) string {
		req, _ := http.NewRequest("GET", r.a.ts.URL+path, nil)
		req.AddCookie(r.a.br.Cookie)
		resp, err := r.a.cl.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.Header.Get("Content-Security-Policy")
	}
	host := strings.TrimPrefix(r.a.ts.URL, "http://")
	for _, p := range []string{"/admin/tools", "/admin/tools/term?target=" + url.QueryEscape(r.key("router"))} {
		c := csp(p)
		if !strings.Contains(c, "connect-src 'self' ws://"+host+";") {
			t.Errorf("%s: %s", p, c)
		}
		for _, bad := range []string{"unsafe-inline' 'unsafe-eval", "ws:;", " ws: ", " wss: ", "script-src 'self' 'unsafe", "*"} {
			if strings.Contains(c, bad) {
				t.Errorf("%s: policy loosened (%s): %s", p, bad, c)
			}
		}
		if !strings.Contains(c, "script-src 'self';") || !strings.Contains(c, "default-src 'self'") {
			t.Errorf("%s: %s", p, c)
		}
	}
	// every other admin page keeps exactly the old connect-src
	if c := csp("/admin/settings"); strings.Contains(c, "ws:") || !strings.Contains(c, "connect-src 'self';") {
		t.Errorf("settings: %s", c)
	}
	// a forged Host header cannot add anything to the policy
	req, _ := http.NewRequest("GET", r.a.ts.URL+"/admin/tools", nil)
	req.Host = "evil.example; script-src *"
	req.AddCookie(r.a.br.Cookie)
	if resp, err := r.a.cl.Do(req); err == nil {
		resp.Body.Close()
		if c := resp.Header.Get("Content-Security-Policy"); strings.Contains(c, "evil") || !strings.Contains(c, "connect-src 'self';") {
			t.Errorf("forged host: %s", c)
		}
	}
}

func TestTermVendoredXtermIsTheOneTheReadmeRecords(t *testing.T) {
	readme, err := os.ReadFile("static/vendor/xterm/README.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"xterm.mjs", "xterm.css", "addon-fit.mjs", "LICENSE", "LICENSE.addon-fit"} {
		b, err := os.ReadFile("static/vendor/xterm/" + f)
		if err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(b)
		if !strings.Contains(string(readme), hex.EncodeToString(sum[:])) {
			t.Errorf("%s: sha256 %x is not in the README", f, sum)
		}
	}
	// no hex colour was added to app.css by the terminal block
	css, _ := os.ReadFile("static/app.css")
	blk := string(css)[strings.Index(string(css), "live terminal (term.js"):]
	if regexp.MustCompile(`#[0-9a-fA-F]{3,8}\b`).MatchString(blk) {
		t.Error("a hex colour in the terminal CSS")
	}
}

// inlineScript reports a <script> without a src, an on... handler attribute or a javascript: URL.
func inlineScript(page string) bool {
	for _, m := range regexp.MustCompile(`(?i)<script[^>]*>`).FindAllString(page, -1) {
		if !strings.Contains(m, " src=") {
			return true
		}
	}
	return regexp.MustCompile(`(?i)\son[a-z]+=`).MatchString(page) || strings.Contains(strings.ToLower(page), "javascript:")
}

// ---- the hardenings, the OLT rules and the live sessions list ---------------------------------------------------

func TestTermSocketNeedsAnOriginAndAMatchingOne(t *testing.T) {
	r := newTermRig(t)
	var opened atomic.Int32
	r.a.srv.SetTermOpener(func(ctx context.Context, tg term.Target, cols, rows int) (term.Conn, error) {
		opened.Add(1)
		return nil, io.EOF
	})
	for name, origin := range map[string]string{"empty": "", "other site": "https://evil.example", "other port": "http://127.0.0.1:1", "not a URL": "null"} {
		_, tok, _ := r.auth(t, r.a.br, r.a.owner, r.key("router"), pw)
		c, resp, err := r.dial(r.a.br, r.key("router"), tok, map[string]string{"Origin": origin})
		if err == nil {
			c.CloseNow()
			t.Errorf("%s: the socket opened", name)
			continue
		}
		if resp == nil || resp.StatusCode != 403 {
			t.Errorf("%s: %v %v", name, resp, err)
		}
	}
	if opened.Load() != 0 {
		t.Fatal("a device was contacted for a socket without a matching Origin")
	}
	// the same pass with this site's Origin works
	_, tok, _ := r.auth(t, r.a.br, r.a.owner, r.key("router"), pw)
	c, _, err := r.dial(r.a.br, r.key("router"), tok, nil)
	if err != nil {
		t.Fatal(err)
	}
	c.CloseNow()
}

func TestTermTicketTravelsInTheSubprotocolHeaderNotTheURL(t *testing.T) {
	r := newTermRig(t)
	_, tok, _ := r.auth(t, r.a.br, r.a.owner, r.key("router"), pw)
	c, resp, err := r.dial(r.a.br, r.key("router"), tok, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer c.CloseNow()
	if strings.Contains(resp.Request.URL.String(), tok) || strings.Contains(resp.Request.URL.RawQuery, "ticket") {
		t.Fatalf("the pass is in the URL: %s", resp.Request.URL)
	}
	if got := resp.Request.Header.Get("Sec-WebSocket-Protocol"); !strings.Contains(got, "ticket."+tok) {
		t.Fatalf("the pass is not in the subprotocol header: %q", got)
	}
	if got := resp.Header.Get("Sec-WebSocket-Protocol"); got != "ftn.term.1" || strings.Contains(got, tok) {
		t.Fatalf("the server echoed %q: it must pick the plain protocol and never repeat the pass", got)
	}
	until(t, c, "LIVE ROUTER")

	// the old way, a pass in the query string, no longer opens anything
	_, tok2, _ := r.auth(t, r.a.br, r.a.owner, r.key("router"), pw)
	if c2, resp, err := r.dialWith(r.a.br, r.key("router"), "&ticket="+url.QueryEscape(tok2), []string{"ftn.term.1"}, nil); err == nil || resp == nil || resp.StatusCode != 403 {
		if c2 != nil {
			c2.CloseNow()
		}
		t.Fatalf("a pass in the URL opened a session: %v %v", resp, err)
	}
	// a socket that does not offer the terminal protocol is refused, even with a good pass: the server never agrees
	// to one whose protocol it did not pick
	_, tok3, _ := r.auth(t, r.a.br, r.a.owner, r.key("router"), pw)
	if c3, resp, err := r.dialWith(r.a.br, r.key("router"), "", []string{"ticket." + tok3}, nil); err == nil || resp == nil || resp.StatusCode != 403 {
		if c3 != nil {
			c3.CloseNow()
		}
		t.Fatalf("a socket without %q opened: %v %v", "ftn.term.1", resp, err)
	}
	// and the page's script puts it in the header
	js, _ := os.ReadFile("static/term.js")
	if strings.Contains(string(js), "&ticket=") || !strings.Contains(string(js), `"ticket." + ticket`) {
		t.Fatal("term.js still sends the pass in the URL")
	}
}

func TestTermOnlyOneOLTShellServerWideAndRoutersAreUnaffected(t *testing.T) {
	r := newTermRig(t)
	_, tok, _ := r.auth(t, r.a.br, r.a.owner, r.key("olt"), pw)
	c, _, err := r.dial(r.a.br, r.key("olt"), tok, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer c.CloseNow()
	until(t, c, "#")
	st, tok2, msg := r.auth(t, r.a.br, r.a.owner, r.key("olt"), pw)
	if st != 429 || tok2 != "" {
		t.Fatalf("second OLT terminal: %d %q", st, tok2)
	}
	for _, want := range []string{"in use by " + r.a.owner.Name, "since", "Only one OLT terminal", "new ONUs can still be authorised"} {
		if !strings.Contains(msg, want) {
			t.Errorf("message %q lacks %q", msg, want)
		}
	}
	// another owner, same refusal, the same holder named
	if st, _, msg2 := r.auth(t, r.a.br, r.a.owner, r.key("olt"), pw); st != 429 || msg2 != msg {
		t.Fatalf("%d %q", st, msg2)
	}
	// a router terminal opens beside it
	st, rtok, _ := r.auth(t, r.a.br, r.a.owner, r.key("router"), pw)
	if st != 200 || rtok == "" {
		t.Fatalf("router refused while an OLT terminal is open: %d", st)
	}
}

func TestTermOLTPagesShowWhoHoldsTheOLTAndClearWhenItEnds(t *testing.T) {
	r := newTermRig(t)
	pages := []string{"/admin/olts/view?id=" + r.olt, "/admin/olts/manage?id=" + r.olt}
	for _, p := range pages {
		if code, page := r.get(t, r.a.br, p, nil); code != 200 || strings.Contains(page, "data-term-held") {
			t.Fatalf("%s before any terminal: %d", p, code)
		}
	}
	_, tok, _ := r.auth(t, r.a.br, r.a.owner, r.key("olt"), pw)
	c, _, err := r.dial(r.a.br, r.key("olt"), tok, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer c.CloseNow()
	until(t, c, "#")
	for _, p := range pages {
		code, page := r.get(t, r.a.br, p, nil)
		want := "A live terminal is holding this OLT (" + r.a.owner.Name + ", since "
		if code != 200 || !strings.Contains(page, "data-term-held") || !strings.Contains(page, want) || !strings.Contains(page, "its status is not updating and new ONUs are not being authorised.") {
			t.Errorf("%s while held: %d, notice missing", p, code)
		}
	}
	_ = c.Write(context.Background(), websocket.MessageText, []byte(`{"t":"bye"}`))
	waitFor(t, func() bool {
		return strings.Contains(strings.Join(r.termEvents(), "\n"), "ended: you closed the session")
	})
	for _, p := range pages {
		if _, page := r.get(t, r.a.br, p, nil); strings.Contains(page, "data-term-held") {
			t.Errorf("%s: the notice stayed after the session ended", p)
		}
	}
}

func TestTermLiveSessionsListAndBreakGlassClose(t *testing.T) {
	r := newTermRig(t)
	if _, page := r.get(t, r.a.br, "/admin/tools", nil); !strings.Contains(page, `id="term-sessions"`) || !strings.Contains(page, "No terminal is open.") {
		t.Fatal("the sessions card is missing or not empty")
	}
	_, tok, _ := r.auth(t, r.a.br, r.a.owner, r.key("olt"), pw)
	c, _, err := r.dial(r.a.br, r.key("olt"), tok, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer c.CloseNow()
	until(t, c, "#")
	_, page := r.get(t, r.a.br, "/admin/tools", nil)
	m := regexp.MustCompile(`name="id" value="([^"]+)"><button class="ghost danger sm">Close`).FindStringSubmatch(page)
	if m == nil || !strings.Contains(page, r.a.owner.Name) || !strings.Contains(page, "OLT</span>") {
		t.Fatalf("the live session is not listed with a Close button")
	}
	// operators and viewers cannot close it (the whole Tools area is owners only)
	for _, role := range []string{"operator", "viewer"} {
		resp := r.roles[role].Do(r.a.cl, r.a.ts.URL, "POST", "/admin/tools/term/close", url.Values{"id": {m[1]}})
		resp.Body.Close()
		if resp.StatusCode != 403 {
			t.Errorf("%s: close %d", role, resp.StatusCode)
		}
	}
	if code, _ := r.get(t, r.a.br, "/admin/tools", nil); code != 200 {
		t.Fatal(code)
	}
	// an unknown id says so and ends nothing
	resp := r.a.br.Do(r.a.cl, r.a.ts.URL, "POST", "/admin/tools/term/close", url.Values{"id": {"nope"}})
	resp.Body.Close()
	if resp.StatusCode != 303 || !strings.Contains(resp.Header.Get("Location"), "not+open+any+more") || !strings.HasSuffix(resp.Header.Get("Location"), "#term-sessions") {
		t.Fatalf("unknown id: %d %s", resp.StatusCode, resp.Header.Get("Location"))
	}
	// the owner closes it
	resp = r.a.br.Do(r.a.cl, r.a.ts.URL, "POST", "/admin/tools/term/close", url.Values{"id": {m[1]}})
	resp.Body.Close()
	if resp.StatusCode != 303 {
		t.Fatalf("close: %d", resp.StatusCode)
	}
	_, end := until(t, c, "\x00never")
	if !strings.Contains(end, "closed by "+r.a.owner.Name) {
		t.Fatalf("the session was not told: %q", end)
	}
	waitFor(t, func() bool { return strings.Contains(strings.Join(r.termEvents(), "\n"), "ended: closed by") })
	ev := strings.Join(r.termEvents(), "\n")
	if !strings.Contains(ev, "closed by "+r.a.owner.Name+" from the live sessions list") {
		t.Fatalf("no audit event for the close:\n%s", ev)
	}
	go func() { // a browser answers the close handshake by reading on
		for {
			if _, _, err := c.Read(context.Background()); err != nil {
				return
			}
		}
	}()
	waitFor(t, func() bool {
		_, page := r.get(t, r.a.br, "/admin/tools", nil)
		return strings.Contains(page, "No terminal is open.")
	})
}

// The Extend control's label comes from the limit, so it cannot promise a different time from the one granted.
func TestTermExtendLabelIsRenderedFromTheLimit(t *testing.T) {
	r := newTermRig(t)
	for _, p := range []string{"/admin/tools", "/admin/tools/term?target=" + r.key("olt")} {
		if _, page := r.get(t, r.a.br, p, nil); !strings.Contains(page, ">Extend 15 min</button>") {
			t.Errorf("%s: the default label is not rendered from ExtendBy", p)
		}
	}
	l := term.DefaultLimits()
	l.ExtendBy = 7 * time.Minute
	r.a.srv.SetTermLimits(l)
	_, page := r.get(t, r.a.br, "/admin/tools", nil)
	if !strings.Contains(page, ">Extend 7 min</button>") || strings.Contains(page, "Extend 15 min") {
		t.Error("the label did not follow ExtendBy")
	}
	l.ExtendBy = 0
	r.a.srv.SetTermLimits(l)
	if _, page := r.get(t, r.a.br, "/admin/tools", nil); strings.Contains(page, "data-term-extend") {
		t.Error("an Extend control is offered although extending is off")
	}
}

func TestTermOLTLifetimeWarningExtendOverTheSocket(t *testing.T) {
	r := newTermRig(t)
	l := term.DefaultLimits()
	l.OLTLife, l.ExtendBy, l.Warn = 1500*time.Millisecond, 1500*time.Millisecond, 1200*time.Millisecond
	r.a.srv.SetTermLimits(l)
	_, tok, _ := r.auth(t, r.a.br, r.a.owner, r.key("olt"), pw)
	c, _, err := r.dial(r.a.br, r.key("olt"), tok, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer c.CloseNow()
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	extended, warned := 0, 0
	var end string
	for end == "" {
		typ, b, err := c.Read(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if typ != websocket.MessageText {
			continue
		}
		var m struct {
			T, Msg string
			Extend bool
		}
		_ = json.Unmarshal(b, &m)
		switch m.T {
		case "warn":
			warned++
			if warned == 1 {
				_ = c.Write(ctx, websocket.MessageText, []byte(`{"t":"extend"}`))
			}
		case "extended":
			extended++
		case "end":
			end = m.Msg
		}
	}
	if warned < 2 || extended != 1 || !strings.Contains(end, "session length limit reached") {
		t.Fatalf("warned %d, extended %d, end %q", warned, extended, end)
	}
	waitFor(t, func() bool { return strings.Contains(strings.Join(r.termEvents(), "\n"), "extended by") })
}
