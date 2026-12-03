package web_test

import (
	"context"
	"encoding/json"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"

	"ispbill/internal/alerts"
	"ispbill/internal/billing"
	"ispbill/internal/olt"
	"ispbill/internal/olt/fake"
	"ispbill/internal/secretbox"
	"ispbill/internal/store"
)

// The read-first pages beyond Settings and the subscriber (router, OLT, apartment, equipment, customer, plans,
// vouchers, unmatched payments, alerts, security) show values on load and keep their forms in dialogs. Moving a
// form into a dialog must not change what it sends: these tests read every form of those pages, for an owner, an
// operator and a viewer, and compare them with testdata/readfirst_forms.json, recorded from the pages as they were
// before the change (write it again with FTN_FORMS_GOLDEN=write).

var (
	reFormSeg  = regexp.MustCompile(`(?s)<form\b([^>]*)>(.*?)</form>`)
	reButton   = regexp.MustCompile(`(?s)<button\b([^>]*)>`)
	reAnyCtl   = regexp.MustCompile(`(?s)<(input|select|textarea|button)\b([^>]*)>`)
	reOptVal   = regexp.MustCompile(`(?s)<option\b([^>]*)>([^<]*)`)
	reDynID    = regexp.MustCompile(`(^|[^0-9A-Za-z])([0-9a-f]{16}|[0-9a-f]{12}|[sa][0-9a-f]{6})($|[^0-9A-Za-z])`)
	reSelectIn = regexp.MustCompile(`(?s)<select\b([^>]*)>(.*?)</select>`)
)

func normID(s string) string {
	for i := 0; i < 2; i++ { // twice: two ids one character apart
		s = reDynID.ReplaceAllString(s, "${1}<id>${3}")
	}
	return s
}

// pageForms lists each form of a page as one line: method, action, the form's data-* hooks, and every control it
// sends (name, type, validation attributes; hidden values and select options too), sorted. Controls outside the form
// that name it with form="id" count as its own; controls inside that name another form do not.
func pageForms(page string) []string {
	if i := strings.Index(page, `<main id="main"`); i >= 0 {
		page = page[i:]
	}
	var out []string
	for _, m := range reFormSeg.FindAllStringSubmatch(page, -1) {
		fa := attrs(m[1])
		method := strings.ToUpper(fa["method"])
		if method == "" {
			method = "GET"
		}
		var hooks []string
		for k, v := range fa {
			if strings.HasPrefix(k, "data-") {
				hooks = append(hooks, k+"="+normID(v))
			}
		}
		sort.Strings(hooks)
		var ctl []string
		add := func(kind, a string, inner string) {
			at := attrs(a)
			if fid, ok := at["form"]; ok && fid != fa["id"] {
				return
			}
			name := at["name"]
			if kind == "button" {
				if name == "" && at["formaction"] == "" && at["data-confirm"] == "" {
					return
				}
				ctl = append(ctl, "button:"+name+"="+normID(at["value"])+" formaction="+at["formaction"]+" confirm="+at["data-confirm"])
				return
			}
			if name == "" {
				return
			}
			typ := at["type"]
			if kind != "input" {
				typ = kind
			}
			if typ == "" {
				typ = "text"
			}
			s := normID(name) + ":" + typ
			for _, k := range []string{"required", "pattern", "min", "max", "maxlength", "disabled", "readonly"} {
				if v, ok := at[k]; ok {
					s += " " + k + "=" + v
				}
			}
			if typ == "hidden" && name != "_csrf" {
				s += " value=" + normID(at["value"])
			}
			if typ == "checkbox" || typ == "radio" {
				s += " value=" + normID(at["value"])
			}
			if kind == "select" {
				var opts []string
				for _, o := range reOptVal.FindAllStringSubmatch(inner, -1) {
					v, ok := attrs(o[1])["value"]
					if !ok {
						v = strings.TrimSpace(o[2])
					}
					opts = append(opts, normID(v))
				}
				s += " options=" + strings.Join(opts, "|")
			}
			ctl = append(ctl, s)
		}
		seg := m[2]
		// selects first (their options), then the other controls with the selects cut out
		for _, s := range reSelectIn.FindAllStringSubmatch(seg, -1) {
			add("select", s[1], s[2])
		}
		rest := reSelectIn.ReplaceAllString(seg, "")
		for _, c := range reAnyCtl.FindAllStringSubmatch(rest, -1) {
			if c[1] == "select" {
				continue
			}
			add(c[1], c[2], "")
		}
		if id := fa["id"]; id != "" { // controls elsewhere that name this form
			outside := strings.Replace(page, m[0], "", 1)
			for _, c := range reAnyCtl.FindAllStringSubmatch(outside, -1) {
				if attrs(c[2])["form"] == id {
					add(c[1], c[2], "")
				}
			}
		}
		sort.Strings(ctl)
		out = append(out, method+" "+normID(fa["action"])+" ["+strings.Join(hooks, " ")+"] "+strings.Join(ctl, ", "))
	}
	sort.Strings(out)
	return out
}

type rfRig struct {
	a                                   *app
	ids                                 map[string]string // placeholder name -> id
	roles                               map[string]*browser
	pages                               [][2]string // name, path with {placeholders}
	cust, ont, ontIn, sw, olt, apt, acc string
	oltPass                             string
}

// newRFRig builds the fixture: a router with an OLT on PON 1 of its apartment, a house with a tenant and a customer
// record (national ID on file), an ONU in stock, an ONU installed at the house, a switch, an unmatched payment, a
// voucher batch, a muted router, and an operator and a viewer next to the owner.
func newRFRig(t *testing.T) *rfRig {
	t.Helper()
	a := newONUApp(t)
	f, err := fake.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(f.Close)
	box, err := secretbox.New([]byte(oltKey))
	if err != nil {
		t.Fatal(err)
	}
	a.srv.SetOLT(olt.New(olt.Options{Store: a.st, Box: box, Interval: time.Hour,
		Reach: func(d *store.Data, e store.Equipment, s store.OLTSettings) (string, error) { return f.SSHAddr, nil },
		Dial: func(ctx context.Context, n, addr string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, n, addr)
		}, Alert: func(string, string) {}}))
	a.makeOLT(t, url.Values{"mgmt_user": {f.User}, "mgmt_pass": {f.Pass}})
	a.adminPost(t, "/admin/olts/manage/test", url.Values{"id": {a.oltID(t)}})
	r := &rfRig{a: a, roles: map[string]*browser{"owner": a.br}, oltPass: f.Pass}
	a.adminPost(t, "/admin/accounts/create", url.Values{"flat": {"Flat 7A"}, "mac": {mac1}, "tenant": {"Wanjiru Kamau"}, "phone": {"0712345678"}})
	acct := a.account(t, "Flat 7A")
	a.adminPost(t, "/admin/accounts/create", url.Values{"flat": {"Flat 7B"}, "mac": {"AA:BB:CC:DD:EE:02"}})
	loc := a.adminPost(t, "/admin/customers/save", url.Values{"name": {"Wanjiru Kamau"}, "phone": {"0712345678"}, "wa_same": {"1"}})
	_ = loc
	cust := a.customerID(t, "Wanjiru Kamau")
	a.adminPost(t, "/admin/customers/link", url.Values{"id": {cust}, "account": {acct.ID}})
	a.adminPost(t, "/admin/customers/natid", url.Values{"id": {cust}, "national_id": {"12345678"}})
	a.adminPost(t, "/admin/equipment/save", url.Values{"kind": {"ont"}, "serial": {"ZTEGSTOCK001"}, "mac": {"48:8F:5A:00:20:01"}, "model": {"F670L"}, "next": {"/admin/equipment?tab=onu"}})
	a.adminPost(t, "/admin/equipment/save", url.Values{"kind": {"ont"}, "serial": {"ZTEGHOUSE001"}, "mac": {"48:8F:5A:00:20:02"}, "model": {"F670L"}, "next": {"/admin/equipment?tab=onu"}})
	a.adminPost(t, "/admin/equipment/save", url.Values{"kind": {"switch"}, "serial": {"SW-0001"}, "mac": {"48:8F:5A:00:30:01"}, "model": {"CRS326"}, "next": {"/admin/equipment?tab=other"}})
	eq := map[string]string{}
	a.st.View(func(d *store.Data) {
		for _, e := range d.Equipment {
			eq[e.Serial] = e.ID
		}
	})
	a.adminPost(t, "/admin/equipment/assign", url.Values{"id": {eq["ZTEGHOUSE001"]}, "account": {acct.ID}, "old": {"returned"}})
	a.svc.RecordUnmatched(billing.UnmatchedInput{Key: "SHLUNMATCH1", Method: "mpesa-c2b", AmountKES: 500, BillRef: "NOPE", Note: "unknown account"})
	a.adminPost(t, "/admin/vouchers/generate", url.Values{"site": {a.site}, "package": {a.pkgID("1 Day")}, "count": {"3"}})
	r.cust, r.ont, r.ontIn, r.sw, r.olt, r.apt, r.acc = cust, eq["ZTEGSTOCK001"], eq["ZTEGHOUSE001"], eq["SW-0001"], a.oltID(t), a.aptID(t), acct.Code
	r.ids = map[string]string{"{site}": a.site, "{olt}": r.olt, "{apt}": r.apt, "{cust}": cust, "{ont}": r.ont, "{ontin}": r.ontIn, "{sw}": r.sw, "{code}": acct.Code}
	op := seedUser(t, a.srv, a.st, "olga", store.RoleOperator, longPW)
	vw := seedUser(t, a.srv, a.st, "vic", store.RoleViewer, longPW)
	r.roles["operator"] = signIn(t, a.ts, a.srv, a.st, op)
	r.roles["viewer"] = signIn(t, a.ts, a.srv, a.st, vw)
	r.pages = [][2]string{
		{"router overview", "/admin/routers/view?id={site}"},
		{"router setup", "/admin/routers/view?id={site}&tab=setup"},
		{"router plans", "/admin/routers/view?id={site}&tab=plans"},
		{"router profile", "/admin/routers/view?id={site}&tab=profile"},
		{"router danger", "/admin/routers/view?id={site}&tab=danger"},
		{"olt details", "/admin/olts/view?id={olt}"},
		{"olt new", "/admin/olts/new?site={site}"},
		{"olt management", "/admin/olts/manage?id={olt}"},
		{"apartment view", "/admin/apartments/view?id={apt}"},
		{"apartment edit", "/admin/apartments/edit?id={apt}"},
		{"apartment new", "/admin/apartments/new"},
		{"equipment onu tab", "/admin/equipment?tab=onu"},
		{"equipment other tab", "/admin/equipment?tab=other"},
		{"equipment olt tab", "/admin/equipment?tab=olt"},
		{"equipment onu in stock", "/admin/equipment/view?id={ont}"},
		{"equipment onu at a house", "/admin/equipment/view?id={ontin}"},
		{"equipment switch", "/admin/equipment/view?id={sw}"},
		{"customer", "/admin/customers/view?id={cust}"},
		{"plans", "/admin/packages"},
		{"vouchers", "/admin/payments?tab=vouchers"},
		{"record payment", "/admin/payments/record"},
		{"unmatched", "/admin/payments?tab=unmatched"},
		{"security", "/admin/security"},
		{"security users", "/admin/security?tab=users"},
		{"subscriber", "/admin/accounts/view?code={code}"},
	}
	return r
}

func (r *rfRig) path(p string) string {
	for k, v := range r.ids {
		p = strings.ReplaceAll(p, k, v)
	}
	return p
}

// getAs fetches path as role; it returns the status and the body.
func (r *rfRig) getAs(t *testing.T, role, path string) (int, string) {
	t.Helper()
	code, page := getAs(t, r.a, r.roles[role], r.path(path))
	return code, strings.ReplaceAll(page, "code="+r.acc, "code={code}")
}

func getAs(t *testing.T, a *app, br *browser, path string) (int, string) {
	t.Helper()
	keep := a.br
	a.br = br
	defer func() { a.br = keep }()
	resp := a.admin("GET", path, nil)
	return resp.StatusCode, body(t, resp)
}

// alertsRig is the alerts page with the fleet monitor running: a router, muted for planned work.
func alertsRig(t *testing.T) (*app, map[string]*browser, func() alerts.Settings) {
	t.Helper()
	o := newOpsRig(t)
	s := o.addSite(t, "Block A")
	o.adminPost(t, "/admin/alerts/mute", url.Values{"site": {s.ID}, "hours": {"4"}})
	roles := map[string]*browser{"owner": o.br}
	roles["operator"] = signIn(t, o.ts, o.srv, o.st, seedUser(t, o.srv, o.st, "olga", store.RoleOperator, longPW))
	roles["viewer"] = signIn(t, o.ts, o.srv, o.st, seedUser(t, o.srv, o.st, "vic", store.RoleViewer, longPW))
	return o.app, roles, o.ops.Alerts.Settings
}

type formsGolden map[string]map[string][]string // role -> page -> forms (the first line is the status)

func TestReadFirstRestFormsUnchanged(t *testing.T) {
	r := newRFRig(t)
	got := formsGolden{}
	for _, role := range []string{"owner", "operator", "viewer"} {
		got[role] = map[string][]string{}
		for _, pg := range r.pages {
			code, page := r.getAs(t, role, pg[1])
			lines := []string{"status " + itoa(code)}
			if code == 200 {
				lines = append(lines, pageForms(page)...)
			}
			got[role][pg[0]] = lines
		}
	}
	oa, oroles, _ := alertsRig(t)
	for role, br := range oroles {
		code, page := getAs(t, oa, br, "/admin/settings/alerts")
		lines := []string{"status " + itoa(code)}
		if code == 200 {
			lines = append(lines, pageForms(page)...)
		}
		got[role]["alerts"] = lines
	}
	file := filepath.Join("testdata", "readfirst_forms.json")
	if os.Getenv("FTN_FORMS_GOLDEN") == "write" {
		b, _ := json.MarshalIndent(got, "", " ")
		if err := os.MkdirAll("testdata", 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, append(b, '\n'), 0o644); err != nil {
			t.Fatal(err)
		}
		t.Logf("wrote %s", file)
		return
	}
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var want formsGolden
	if err := json.Unmarshal(b, &want); err != nil {
		t.Fatal(err)
	}
	// The apartment page gained the edit page's form, in its side panel: the same form, line for line, and only
	// for the roles the edit button was shown to before.
	moved := map[string]struct{ from, prefix string }{"apartment view": {"apartment edit", "POST /admin/apartments/save "}}
	for role, pages := range want {
		for name, lines := range pages {
			g := got[role][name]
			if strings.Join(g, "\n") == strings.Join(lines, "\n") {
				continue
			}
			missing, extra := diffLines(lines, g)
			if mv, ok := moved[name]; ok && len(missing) == 0 && role != "viewer" {
				var keep []string
				for _, l := range extra {
					if !strings.HasPrefix(l, mv.prefix) || !contains(pages[mv.from], l) {
						keep = append(keep, l)
					}
				}
				if extra = keep; len(extra) == 0 {
					continue
				}
			}
			t.Errorf("%s, %s: forms changed\n  missing: %s\n  new: %s", role, name, strings.Join(missing, "\n           "), strings.Join(extra, "\n           "))
		}
	}
}

func diffLines(want, got []string) (missing, extra []string) {
	n := map[string]int{}
	for _, l := range got {
		n[l]++
	}
	for _, l := range want {
		if n[l] > 0 {
			n[l]--
		} else {
			missing = append(missing, l)
		}
	}
	m := map[string]int{}
	for _, l := range want {
		m[l]++
	}
	for _, l := range got {
		if m[l] > 0 {
			m[l]--
		} else {
			extra = append(extra, l)
		}
	}
	return
}

func contains(l []string, x string) bool {
	for _, y := range l {
		if y == x {
			return true
		}
	}
	return false
}

func itoa(n int) string {
	b, _ := json.Marshal(n)
	return string(b)
}

// Converted pages show values on load: the entry fields left outside dialogs are the one-line notes and the compact
// filter rows of the lists.
func TestReadFirstRestEntryFieldsOnLoad(t *testing.T) {
	r := newRFRig(t)
	for name, want := range map[string]int{
		"router profile": 0, "router danger": 0, "router plans": 0, "olt details": 0, "olt management": 0, "apartment view": 0,
		"equipment onu tab": 4, "equipment other tab": 3, // the filter row
		"equipment onu in stock": 1, "equipment onu at a house": 1, "equipment switch": 1, "customer": 1, // the note line
		"plans": 0, "vouchers": 0, "unmatched": 0, "security": 0,
	} {
		path := ""
		for _, pg := range r.pages {
			if pg[0] == name {
				path = pg[1]
			}
		}
		for _, role := range []string{"owner", "operator", "viewer"} {
			code, page := r.getAs(t, role, path)
			if code != 200 {
				continue
			}
			if n := entryFields(page); n > want {
				t.Errorf("%s as %s: %d entry fields on load, want at most %d", name, role, n, want)
			}
		}
	}
	oa, roles, _ := alertsRig(t)
	if _, page := getAs(t, oa, roles["owner"], "/admin/settings/alerts"); entryFields(page) != 0 {
		t.Errorf("alerts: %d entry fields on load", entryFields(page))
	}
}

// Each whole-form dialog sent as it opens changes nothing: no field it carries is cleared, no switch flipped, no
// secret dropped. (These handlers save a whole object, so each form stays whole in one dialog; none is split.)
func TestReadFirstRestDialogsSaveAsTheyOpen(t *testing.T) {
	r := newRFRig(t)
	a := r.a
	snap := func() string {
		var b []byte
		a.st.View(func(d *store.Data) {
			b, _ = json.Marshal(map[string]any{"site": d.Sites[a.site], "olt": d.Equipment[r.olt], "ont": d.Equipment[r.ontIn], "sw": d.Equipment[r.sw],
				"cust": d.Customers[r.cust], "apt": d.Apartments[r.apt], "aptsites": d.SiteApartmentIDs(a.site), "pkgs": d.PackageList()})
		})
		// times move on every save; what matters is the values
		return regexp.MustCompile(`"(updated_at|saved_at)":"[^"]*"`).ReplaceAllString(string(b), "")
	}
	// values a whole-form save must carry back as they are: capacities with a fraction (the form once wrote them
	// rounded) and a PPPoE password that the form never shows
	a.st.Update(func(d *store.Data) error {
		s := d.Sites[a.site]
		s.WANCapMbps, s.OLTCapMbps, s.FUPTB = 100.5, 10000, 2.5
		s.WANMode, s.PPPoEUser, s.PPPoEPassEnc = "pppoe", "isp-user", "sealed-pppoe-password"
		d.Sites[a.site] = s
		return nil
	})
	for _, c := range []struct{ page, dlg string }{
		{"router profile", "d-rt-edit"}, {"router plans", "d-rt-plans"}, {"olt details", "d-olt-edit"},
		{"equipment onu at a house", "d-eq-edit"}, {"equipment switch", "d-eq-edit"}, {"customer", "d-cu-details"},
		{"apartment view", "d-apt-edit"},
	} {
		path := ""
		for _, pg := range r.pages {
			if pg[0] == c.page {
				path = pg[1]
			}
		}
		_, page := r.getAs(t, "owner", path)
		action, v := dialogForm(t, page, c.dlg)
		if c.dlg == "d-rt-edit" {
			// the router form shows the effective layout (defaults filled in), and its first save stores those
			// defaults, as it always did; from then on a save as it opens must change nothing
			a.adminPost(t, action, v)
			_, page = r.getAs(t, "owner", path)
			action, v = dialogForm(t, page, c.dlg)
		}
		before := snap()
		if l := a.adminPost(t, action, v); strings.Contains(l, "Error") {
			t.Fatalf("%s %s as it opens: %s", c.page, c.dlg, l)
		}
		if after := snap(); after != before {
			t.Errorf("%s: saving %s as it opens changed the data\n before %s\n after  %s", c.page, c.dlg, before, after)
		}
	}
	var site store.Site
	a.st.View(func(d *store.Data) { site = d.Sites[a.site] })
	if site.WANCapMbps != 100.5 || site.OLTCapMbps != 10000 || site.FUPTB != 2.5 || site.PPPoEPassEnc != "sealed-pppoe-password" {
		t.Errorf("router saves as it opens: WAN %v Mbps, OLT %v Mbps, fair use %v TB, PPPoE password %q", site.WANCapMbps, site.OLTCapMbps, site.FUPTB, site.PPPoEPassEnc)
	}
	// a plan's dialog, as it opens
	_, page := r.getAs(t, "owner", "/admin/packages")
	id := a.pkgID("1 Day")
	before := snap()
	action, v := dialogForm(t, page, "d-pkg-"+id)
	if v.Get("id") != id || v.Get("name") != "1 Day" {
		t.Fatalf("plan dialog: %v", v)
	}
	a.adminPost(t, action, v)
	if snap() != before {
		t.Error("saving a plan's dialog as it opens changed the plans")
	}
	// the apartment's side panel sends what the edit page sends
	_, edit := r.getAs(t, "owner", "/admin/apartments/edit?id={apt}")
	_, view := r.getAs(t, "owner", "/admin/apartments/view?id={apt}")
	_, v1 := dialogForm(t, view, "d-apt-edit")
	i := strings.Index(edit, `<form method="post" action="/admin/apartments/save"`)
	edit = edit[:i] + `<dialog id="x">` + edit[i:i+strings.Index(edit[i:], "</form>")] + "</form></dialog>"
	_, v2 := dialogForm(t, edit, "x")
	if v1.Encode() != v2.Encode() {
		t.Errorf("apartment panel and edit page differ:\n %s\n %s", v1.Encode(), v2.Encode())
	}
	// alert settings, as they open, change nothing
	oa, roles, settings := alertsRig(t)
	_, ap := getAs(t, oa, roles["owner"], "/admin/settings/alerts")
	act, av := dialogForm(t, ap, "d-al-settings")
	sb, _ := json.Marshal(settings())
	oa.adminPost(t, act, av)
	if sa, _ := json.Marshal(settings()); string(sa) != string(sb) {
		t.Errorf("alert settings as they open changed:\n %s\n %s", sb, sa)
	}
}

// No secret is written into a page, hidden fields included: the OLT login, the PPPoE password.
func TestReadFirstRestNoSecretsInPages(t *testing.T) {
	r := newRFRig(t)
	var pass string
	r.a.st.View(func(d *store.Data) { pass = d.Equipment[r.olt].MgmtPass })
	for _, pg := range r.pages {
		_, page := r.getAs(t, "owner", pg[1])
		for _, sec := range []string{r.oltPass, pass} {
			if sec != "" && strings.Contains(page, sec) {
				t.Errorf("%s: a secret is in the page", pg[0])
			}
		}
	}
}

// A refused OLT save is shown again at /admin/olts/save with the error: the page still carries the side panel with
// what was typed (app.js opens it again over the error) and never the password.
func TestReadFirstRestOLTRefusedSaveKeepsThePanel(t *testing.T) {
	r := newRFRig(t)
	_, page := r.getAs(t, "owner", "/admin/olts/view?id={olt}")
	action, v := dialogForm(t, page, "d-olt-edit")
	v.Set("mac", "not-a-mac")
	v.Set("name", "Typed name")
	v.Set("mgmt_pass", "typed-secret-1")
	v.Set("_csrf", r.a.br.CSRF)
	resp := r.a.admin("POST", action, v)
	out := body(t, resp)
	if resp.StatusCode != 422 || !strings.Contains(out, `id="d-olt-edit"`) || !strings.Contains(out, `value="Typed name"`) || !strings.Contains(out, `class="flash bad"`) {
		t.Fatalf("refused save: %d", resp.StatusCode)
	}
	if strings.Contains(out, "typed-secret-1") || strings.Contains(out, r.oltPass) {
		t.Fatal("a password is in the page")
	}
}
