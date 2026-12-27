package web_test

import (
	"html"
	"net/url"
	"regexp"
	"strings"
	"testing"
)

// The read-first settings pages edit one group of settings per dialog. These
// tests send exactly what a group's dialog would send (its form, read from the
// rendered page, with one value changed) and check that the rest of the area
// is left as it was: switches stay on, secrets stay set, other values stay.

var (
	reInput    = regexp.MustCompile(`(?s)<input\b[^>]*>`)
	reSelect   = regexp.MustCompile(`(?s)<select\b([^>]*)>(.*?)</select>`)
	reOption   = regexp.MustCompile(`(?s)<option\b([^>]*)>(.*?)</option>`)
	reTextarea = regexp.MustCompile(`(?s)<textarea\b([^>]*)>(.*?)</textarea>`)
	reAttr     = regexp.MustCompile(`([a-zA-Z_:][-a-zA-Z0-9_:.]*)(?:="([^"]*)")?`)
	reFormTag  = regexp.MustCompile(`(?s)<form\b([^>]*)>`)
	reDialog   = regexp.MustCompile(`(?s)<dialog\b.*?</dialog>`)
)

func attrs(tag string) map[string]string {
	m := map[string]string{}
	for _, a := range reAttr.FindAllStringSubmatch(tag, -1) {
		m[a[1]] = html.UnescapeString(a[2])
	}
	return m
}

// dialogForm returns the action and the values the form inside dialog id would send as it is.
func dialogForm(t *testing.T, page, id string) (string, url.Values) {
	t.Helper()
	j := strings.Index(page, `id="`+id+`"`)
	if j < 0 {
		t.Fatalf("dialog %s not on the page", id)
	}
	i := strings.LastIndex(page[:j], "<dialog")
	if i < 0 {
		t.Fatalf("%s is not a dialog", id)
	}
	seg := page[i : i+strings.Index(page[i:], "</dialog>")]
	ft := reFormTag.FindStringSubmatch(seg)
	if ft == nil {
		t.Fatalf("dialog %s has no form", id)
	}
	action := attrs(ft[1])["action"]
	v := url.Values{}
	for _, in := range reInput.FindAllString(seg, -1) {
		a := attrs(in)
		name := a["name"]
		if name == "" {
			continue
		}
		switch a["type"] {
		case "checkbox", "radio":
			if _, on := a["checked"]; on {
				val := a["value"]
				if val == "" {
					val = "on"
				}
				v.Add(name, val)
			}
		default:
			v.Add(name, a["value"])
		}
	}
	for _, s := range reSelect.FindAllStringSubmatch(seg, -1) {
		name := attrs(s[1])["name"]
		opts := reOption.FindAllStringSubmatch(s[2], -1)
		if name == "" || len(opts) == 0 {
			continue
		}
		pick := opts[0]
		for _, o := range opts {
			if _, sel := attrs(o[1])["selected"]; sel {
				pick = o
			}
		}
		val, ok := attrs(pick[1])["value"]
		if !ok {
			val = strings.TrimSpace(html.UnescapeString(pick[2]))
		}
		v.Add(name, val)
	}
	for _, ta := range reTextarea.FindAllStringSubmatch(seg, -1) {
		if name := attrs(ta[1])["name"]; name != "" {
			v.Add(name, html.UnescapeString(ta[2]))
		}
	}
	return action, v
}

// entryFields counts the fields a person can type into or choose from, outside every dialog.
func entryFields(page string) int {
	body := page
	if i := strings.Index(body, `<main id="main"`); i >= 0 {
		body = body[i:]
	}
	if i := strings.Index(body, `</main>`); i >= 0 {
		body = body[:i]
	}
	body = reDialog.ReplaceAllString(body, "")
	n := len(reSelect.FindAllString(body, -1)) + len(reTextarea.FindAllString(body, -1))
	for _, in := range reInput.FindAllString(body, -1) {
		if t := attrs(in)["type"]; t != "hidden" {
			n++
		}
	}
	return n
}

func TestReadFirstKCBGroupSaveKeepsTheRest(t *testing.T) {
	r := newSetRig(t)
	if _, msg, _ := r.post("/admin/settings/kcbbuni", url.Values{
		"kcb.enabled": {"1"}, "kcb.consumer_key": {"ckey12345"}, "kcb.consumer_secret": {"csecret12345"},
		"kcb.shortcode": {"522533"}, "kcb.shared_shortcode": {"1"}, "kcb.base_url": {"https://uat.buni.kcbgroup.com"}, "current_password": {pw},
	}); !strings.HasPrefix(msg, "Saved") {
		t.Fatalf("first save: %q", msg)
	}
	page := r.get(t, "/admin/settings/kcbbuni")
	if strings.Contains(page, `class="f card setf firstrun"`) {
		t.Fatal("a configured area still shows the first-time form")
	}
	// The API addresses group: only the two addresses, marked as a part of the section, and no switch.
	action, v := dialogForm(t, page, "g-kcbbuni-api")
	if action != "/admin/settings/kcbbuni" || v.Has("kcb.consumer_key") || v.Has("kcb.shortcode") || v.Get("_partial") != "1" {
		t.Fatalf("api group form: %s %v", action, v)
	}
	if v.Has("kcb.enabled") || v.Has("kcb.shared_shortcode") || v.Has("_bool") {
		t.Fatalf("the api group must not send switches: %v", v)
	}
	// Someone turns the shared short code off elsewhere after this dialog was rendered: the dialog's save must
	// leave it off, and leave collection on.
	if _, msg, _ := r.post("/admin/settings/kcbbuni", url.Values{"_partial": {"1"}, "_bool": {"kcb.shared_shortcode"}}); !strings.Contains(msg, "kcb.shared_shortcode") {
		t.Fatalf("turning the shared short code off: %q", msg)
	}
	v.Set("kcb.base_url", "https://api.buni.kcbgroup.com")
	if _, msg, _ := r.post(action, v); !strings.HasPrefix(msg, "Saved: kcb.base_url.") {
		t.Fatalf("group save changed more than the address: %q", msg)
	}
	c := r.m.Effective()
	if !c.KCBBuniEnabled || c.KCBBuniSharedShortcode || c.KCBBuniConsumerKey != "ckey12345" || c.KCBBuniConsumerSecret != "csecret12345" ||
		c.KCBBuniShortcode != "522533" || c.KCBBuniBaseURL != "https://api.buni.kcbgroup.com" {
		t.Fatalf("a group save changed other settings: %+v", c)
	}
	// The same the other way round: a switch turned on after the render stays on.
	r.post("/admin/settings/kcbbuni", url.Values{"_partial": {"1"}, "_bool": {"kcb.shared_shortcode"}, "kcb.shared_shortcode": {"1"}})
	v.Set("kcb.base_url", "https://uat.buni.kcbgroup.com")
	r.post(action, v)
	if c := r.m.Effective(); !c.KCBBuniSharedShortcode || !c.KCBBuniEnabled {
		t.Fatalf("a switch turned on elsewhere was turned off by a group save: %+v", c)
	}
	// The keys group sent as it is (secrets empty) changes nothing and needs no password.
	_, v = dialogForm(t, r.get(t, "/admin/settings/kcbbuni"), "g-kcbbuni-keys")
	if v.Get("kcb.consumer_key") != "" || v.Get("kcb.consumer_secret") != "" {
		t.Fatal("a secret is in the dialog")
	}
	if _, msg, _ := r.post("/admin/settings/kcbbuni", v); msg != "Nothing changed" {
		t.Fatalf("keys group as is: %q", msg)
	}
	if c := r.m.Effective(); c.KCBBuniConsumerKey != "ckey12345" || !c.KCBBuniEnabled {
		t.Fatalf("keys group wiped a key or a switch: %+v", c)
	}
	// Turning collection off in its own group is still possible: the dialog lists the switches it shows.
	_, v = dialogForm(t, r.get(t, "/admin/settings/kcbbuni"), "g-kcbbuni-collect")
	if got := strings.Join(v["_bool"], ","); got != "kcb.enabled,kcb.shared_shortcode" || v.Get("kcb.enabled") != "1" {
		t.Fatalf("collect group form: %v", v)
	}
	v.Del("kcb.enabled")
	if _, msg, _ := r.post("/admin/settings/kcbbuni", v); !strings.Contains(msg, "kcb.enabled") {
		t.Fatalf("switch off: %q", msg)
	}
	if c := r.m.Effective(); c.KCBBuniEnabled || !c.KCBBuniSharedShortcode {
		t.Fatalf("switching collection off: %+v", c)
	}
	// A post without _partial (the API, an old form) is the whole section, as before: a switch it leaves out is off.
	r.post("/admin/settings/kcbbuni", url.Values{"_partial": {"1"}, "_bool": {"kcb.enabled"}, "kcb.enabled": {"1"}})
	if _, msg, _ := r.post("/admin/settings/kcbbuni", url.Values{"kcb.shortcode": {"522534"}}); !strings.Contains(msg, "kcb.enabled") || !strings.Contains(msg, "kcb.shared_shortcode") {
		t.Fatalf("a whole-section post must save the missing switches as off: %q", msg)
	}
	if c := r.m.Effective(); c.KCBBuniEnabled || c.KCBBuniSharedShortcode || c.KCBBuniShortcode != "522534" {
		t.Fatalf("whole-section post: %+v", c)
	}
}

func TestReadFirstEmailGroupSaveKeepsTheRest(t *testing.T) {
	r := newSetRig(t)
	if _, msg, _ := r.post("/admin/settings/email", url.Values{
		"smtp.host": {"smtp.example.com"}, "smtp.port": {"465"}, "smtp.implicit": {"1"}, "smtp.user": {"me"}, "smtp.pass": {"mail-pass-1"},
		"smtp.from": {"alerts@example.com"}, "alert.email_to": {"a@example.com"}, "current_password": {pw},
	}); !strings.HasPrefix(msg, "Saved") {
		t.Fatalf("first save: %q", msg)
	}
	action, v := dialogForm(t, r.get(t, "/admin/settings/email"), "g-email-sending")
	if v.Has("smtp.implicit") || v.Get("_partial") != "1" || v.Has("smtp.host") || v.Has("smtp.pass") {
		t.Fatalf("sending group form: %v", v)
	}
	v.Set("smtp.from", "billing@example.com")
	if _, msg, _ := r.post(action, v); !strings.HasPrefix(msg, "Saved: smtp.from.") {
		t.Fatalf("sending group: %q", msg)
	}
	c := r.m.Effective()
	if !c.SMTPImplicit || c.SMTPPass != "mail-pass-1" || c.SMTPHost != "smtp.example.com" || c.SMTPPort != 465 || c.SMTPFrom != "billing@example.com" {
		t.Fatalf("a group save wiped other settings: %+v", c.SMTPHost)
	}
	// The server group still asks for the password before the mail login goes to another host.
	_, v = dialogForm(t, r.get(t, "/admin/settings/email"), "g-email-server")
	if !v.Has("current_password") {
		t.Fatal("the server group has no admin password field")
	}
	v.Set("smtp.host", "smtp.evil.example")
	if _, msg, _ := r.post("/admin/settings/email", v); !strings.HasPrefix(msg, "Error") {
		t.Fatalf("host change without the password: %q", msg)
	}
	if r.m.Effective().SMTPHost != "smtp.example.com" {
		t.Fatal("host changed without the password")
	}
}

func TestReadFirstMpesaGroupsAndSidePanel(t *testing.T) {
	r := newSetRig(t)
	if _, msg, _ := r.post("/admin/settings/mpesa", url.Values{
		"mpesa.key": {"consumerkey1"}, "mpesa.secret": {"consumersecret1"}, "mpesa.shortcode": {"174379"}, "current_password": {pw},
	}); !strings.HasPrefix(msg, "Saved") {
		t.Fatalf("first save: %q", msg)
	}
	page := r.get(t, "/admin/settings/mpesa")
	if !strings.Contains(page, `class="todo"`) || !strings.Contains(page, "set the passkey") {
		t.Fatal("the to-do strip does not name the missing passkey")
	}
	if strings.Contains(page, "consumerkey1") || strings.Contains(page, "consumersecret1") {
		t.Fatal("a secret is on the page")
	}
	// Payment rules: radio cards posting the old select's names and values.
	action, v := dialogForm(t, page, "g-mpesa-rules")
	if !strings.Contains(page, `<dialog class="sheet dlg" id="g-mpesa-rules"`) || v.Get("mpesa.unknown_ref") != "reject" {
		t.Fatalf("rules side panel: %v", v)
	}
	v.Set("mpesa.unknown_ref", "accept")
	// (the rig's config leaves confirm_receipts empty, which reads as off; the panel sends "off" with it)
	if _, msg, _ := r.post(action, v); !strings.Contains(msg, "mpesa.unknown_ref") || strings.Contains(msg, "mpesa.key") || strings.Contains(msg, "mpesa.shortcode") {
		t.Fatalf("rules: %q", msg)
	}
	c := r.m.Effective()
	if c.MpesaUnknownRef != "accept" || c.MpesaKey != "consumerkey1" || c.MpesaSecret != "consumersecret1" || c.MpesaShortcode != "174379" || c.MpesaCallbackToken == "" {
		t.Fatalf("rules save touched other settings: %q %q", c.MpesaUnknownRef, c.MpesaShortcode)
	}
	// Account group: changing the Paybill leaves the keys alone.
	_, v = dialogForm(t, r.get(t, "/admin/settings/mpesa"), "g-mpesa-account")
	v.Set("mpesa.shortcode", "600000")
	if _, msg, _ := r.post("/admin/settings/mpesa", v); !strings.HasPrefix(msg, "Saved: mpesa.shortcode.") {
		t.Fatalf("account: %q", msg)
	}
	if c := r.m.Effective(); c.MpesaKey != "consumerkey1" || c.MpesaShortcode != "600000" || c.MpesaUnknownRef != "accept" {
		t.Fatalf("account save: %+v", c.MpesaShortcode)
	}
}

func TestReadFirstSetupFormUntilConfigured(t *testing.T) {
	r := newSetRig(t)
	page := r.get(t, "/admin/settings/kcbbuni")
	if !strings.Contains(page, `class="f card setf firstrun"`) || !strings.Contains(page, `name="kcb.consumer_key"`) || !strings.Contains(page, `name="kcb.token_url"`) {
		t.Fatal("an area with no credentials does not open as the first-time form")
	}
	if strings.Contains(page, `id="g-kcbbuni-keys"`) {
		t.Fatal("the first-time page carries group dialogs nothing opens")
	}
}

func TestReadFirstNoEntryFieldsOnLoad(t *testing.T) {
	r := newSetRig(t)
	r.post("/admin/settings/kcbbuni", url.Values{"kcb.consumer_key": {"ckey12345"}, "current_password": {pw}})
	r.post("/admin/settings/whatsapp", url.Values{"wa.token": {"EAAGsecrettoken1234567890WXYZ"}, "wa.phone_number_id": {"1234567890"}, "current_password": {pw}})
	r.post("/admin/settings/email", url.Values{"smtp.host": {"smtp.example.com"}, "smtp.from": {"a@example.com"}})
	r.post("/admin/settings/mpesa", url.Values{"mpesa.key": {"consumerkey1"}, "current_password": {pw}})
	for _, p := range []string{"/admin/settings", "/admin/settings/general", "/admin/settings/mpesa", "/admin/settings/kcbbuni", "/admin/settings/whatsapp",
		"/admin/settings/email", "/admin/settings/support", "/admin/settings/equipment"} {
		if n := entryFields(r.get(t, p)); n != 0 {
			t.Errorf("%s: %d entry fields on load, want none", p, n)
		}
	}
	idx := r.get(t, "/admin/settings")
	for _, want := range []string{`href="/admin/settings/mpesa"`, `href="/admin/settings/kcbbuni"`, `href="/admin/settings/onu"`, `href="/admin/tools#ping"`, "no status file yet"} {
		if !strings.Contains(idx, want) {
			t.Errorf("index: %s missing", want)
		}
	}
	if strings.Contains(idx, `aria-label="Settings">`) && strings.Contains(idx, `class="tabs" aria-label="Settings"`) {
		t.Error("the row of tabs is still on the index")
	}
}

// The subscriber page shows values on load; its only entry field is the one-line note. Every form it had is still
// there, in a dialog, posting to the same address.
func TestReadFirstSubscriberPage(t *testing.T) {
	a := newApp(t, false)
	a.adminPost(t, "/admin/accounts/create", url.Values{"flat": {"Flat 7A"}, "mac": {mac1}, "tenant": {"Wanjiru"}, "notes": {"legacy note"}})
	acct := a.account(t, "Flat 7A")
	p := a.adminGet(t, "/admin/accounts/view?code="+acct.Code)
	if n := entryFields(p); n != 1 {
		t.Fatalf("%d entry fields on load, want 1 (the note)", n)
	}
	if !strings.Contains(p, `<input id="note-text" name="text"`) {
		t.Fatal("the note line is missing")
	}
	for id, action := range map[string]string{
		"d-plan": "/admin/accounts/package", "d-time": "/admin/accounts/extend", "d-details": "/admin/accounts/update",
		"d-location": "/admin/accounts/location", "replace-ont": "/admin/accounts/swaponu", "d-link": "/admin/accounts/customer",
		"d-endplan": "/admin/accounts/endplan", "d-delete": "/admin/accounts/delete",
	} {
		i := strings.Index(p, `<dialog class="modal dlg" id="`+id+`"`)
		if i < 0 {
			t.Errorf("dialog %s missing", id)
			continue
		}
		seg := p[i : i+strings.Index(p[i:], "</dialog>")]
		if !strings.Contains(seg, `action="`+action+`"`) || !strings.Contains(seg, `name="_csrf"`) || !strings.Contains(seg, `name="id" value="`+acct.ID+`"`) {
			t.Errorf("dialog %s does not hold the %s form", id, action)
		}
	}
	for _, want := range []string{`action="/admin/accounts/suspend"`, `data-confirm="End the current plan now? The house goes offline."`,
		`name="confirm" placeholder="type code" required`, `<textarea name="notes"`, "legacy note", `popovertarget="m-acct"`} {
		if !strings.Contains(p, want) {
			t.Errorf("subscriber page: %s missing", want)
		}
	}
}

// Settings General shows the support phone as saved on the Support page, not the one the server started with.
func TestGeneralShowsSavedSupportPhone(t *testing.T) {
	r := newSetRig(t)
	code, msg, _ := r.post("/admin/settings/support", url.Values{"_partial": {"1"}, "support.phone": {"0100155155"}})
	if code != 303 || strings.HasPrefix(msg, "Error") {
		t.Fatalf("save: %d %q", code, msg)
	}
	page := r.get(t, "/admin/settings/general")
	if !strings.Contains(page, "0100 155 155") || strings.Contains(page, "0700 111 222") {
		t.Error("General does not show the saved support phone")
	}
}
