package web_test

import (
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"ispbill/internal/store"
)

// What somebody typed is shown as typed: no page rewords it.
func TestUserTextIsNotReworded(t *testing.T) {
	o := newOLTRig(t)
	if err := o.st.Update(func(d *store.Data) error {
		e := d.Equipment[o.id]
		e.Name, e.Notes = "Rack inventory OLT", "spare fans are in the inventory cupboard"
		d.Equipment[o.id] = e
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	cl := &http.Client{CheckRedirect: noRedirect}
	b := signIn(t, o.ts, o.srv, o.st, o.ownerW)
	get := func(path string) string {
		resp := b.Do(cl, o.ts.URL, "GET", path, nil)
		defer resp.Body.Close()
		bs, _ := io.ReadAll(resp.Body)
		if resp.StatusCode != 200 {
			t.Fatalf("%s: %d", path, resp.StatusCode)
		}
		return string(bs)
	}
	q := url.QueryEscape(o.id)
	if !strings.Contains(get("/admin/olts/view?id="+q), "spare fans are in the inventory cupboard") {
		t.Error("the note was changed")
	}
	for _, path := range []string{"/admin/olts/view?id=" + q, "/admin/olts/manage?id=" + q,
		"/admin/tools?m=" + url.QueryEscape("Router inventory-gate saved")} {
		if p := get(path); strings.Contains(p, "Rack register OLT") || strings.Contains(p, "register-gate") || strings.Contains(p, "register cupboard") {
			t.Errorf("%s reworded typed text", path)
		}
	}
	if !strings.Contains(get("/admin/olts/manage?id="+q), "Rack inventory OLT") {
		t.Error("the OLT's name was changed")
	}
}

var blockTag = regexp.MustCompile(`</?(details|summary|section|dialog|div)\b[^>]*>`)

// unbalanced returns the first tag of a page that closes something other than what is open, or a tag left open.
func unbalanced(page string) string {
	var open []string
	for _, m := range blockTag.FindAllStringSubmatch(page, -1) {
		if !strings.HasPrefix(m[0], "</") {
			open = append(open, m[1])
			continue
		}
		if len(open) == 0 || open[len(open)-1] != m[1] {
			return m[0]
		}
		open = open[:len(open)-1]
	}
	if len(open) > 0 {
		return "<" + open[len(open)-1] + "> never closed"
	}
	return ""
}

func TestAdminPagesCloseTheirDetails(t *testing.T) {
	r := newOpsRig(t)
	a := r.joined(t, "Alpha Court", "10.99.0.2", true)
	for _, p := range []string{"/admin", "/admin?view=money", "/admin/routers", "/admin/routers/view?id=" + a.ID,
		"/admin/routers/view?id=" + a.ID + "&tab=onus", "/admin/accounts", "/admin/apartments", "/admin/devices", "/admin/messages",
		"/admin/equipment?tab=onu", "/admin/equipment?tab=tree", "/admin/ident", "/admin/tr069", "/admin/payments", "/admin/payments?tab=orders",
		"/admin/packages", "/admin/settings", "/admin/settings/general", "/admin/settings/alerts", "/admin/settings/whatsapp",
		"/admin/security", "/admin/tools", "/admin/performance?tab=uptime"} {
		if bad := unbalanced(r.adminGet(t, p)); bad != "" {
			t.Errorf("%s: %s", p, bad)
		}
	}
}
