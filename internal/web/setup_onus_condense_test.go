package web_test

import (
	"errors"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"ispbill/internal/routeros"
	"ispbill/internal/sites"
	"ispbill/internal/store"
)

// The router's Setup and ONUs tabs show a short card first and keep their forms in dialogs. Every form that was on
// the page still exists, posts the same fields, and sits in the dialog it is opened from.

// dialogOf returns the markup of the <dialog id="id"> of a page ("" if there is none).
func dialogOf(page, id string) string {
	i := strings.Index(page, `<dialog `)
	for i >= 0 {
		j := strings.Index(page[i:], `</dialog>`)
		if j < 0 {
			return ""
		}
		d := page[i : i+j]
		if strings.Contains(d[:strings.Index(d, ">")+1], `id="`+id+`"`) {
			return d
		}
		k := strings.Index(page[i+j:], `<dialog `)
		if k < 0 {
			return ""
		}
		i += j + k
	}
	return ""
}

func TestSetupTabFormsLiveInDialogs(t *testing.T) {
	m, site, _ := uiRig(t)
	h := m.adminGet(t, "/admin/routers/view?id="+site+"&tab=setup")

	join := dialogOf(h, "d-join")
	for _, want := range []string{`action="/admin/routers/join"`, `name="_csrf"`, `name="id" value="` + site + `"`, "Make a new line (rebuilds the router)", "data-ports-notice", "erases and rebuilds"} {
		if !strings.Contains(join, want) {
			t.Errorf("the join dialog lacks %q", want)
		}
	}
	if !strings.Contains(h, `data-open="d-join"`) {
		t.Error("no button opens the join dialog")
	}
	if strings.Contains(h, `data-now`) {
		t.Error("the join dialog is shown by itself before any line is made")
	}

	fix := dialogOf(h, "d-autofix")
	for _, want := range []string{`action="/admin/routers/auto-fixes"`, `name="_csrf"`, `name="id"`, `name="paused" value="1"`, `name="until"`, `type="datetime-local"`, "Pause automatic fixes"} {
		if !strings.Contains(fix, want) {
			t.Errorf("the automatic fixes dialog lacks %q", want)
		}
	}
	if !strings.Contains(h, "data-autofix-state") || !strings.Contains(h, `data-open="d-autofix"`) {
		t.Error("the automatic fixes card lacks its state or its pencil")
	}

	// the checks: the summary, the list for what needs a look, and the one disclosure with all of them
	for _, want := range []string{"data-checks-sum", "data-checks>", "data-checks-all", "data-checks-list", "Show all checks", "data-recheck"} {
		if !strings.Contains(h, want) {
			t.Errorf("the checks card lacks %q", want)
		}
	}
	if strings.Contains(h, "Reset router") && strings.Contains(h, "setup/reset") {
		t.Error("Reset router is still on the Setup tab")
	}
}

func TestSetupTabRoles(t *testing.T) {
	m, site, _ := uiRig(t)
	viewer := signIn(t, m.ts, m.srv, m.st, seedUser(t, m.srv, m.st, "vera", store.RoleViewer, longPW))
	operator := signIn(t, m.ts, m.srv, m.st, seedUser(t, m.srv, m.st, "olga", store.RoleOperator, longPW))
	path := "/admin/routers/view?id=" + site + "&tab=setup"

	_, vh := getAs(t, m.app, viewer, path)
	if strings.Contains(vh, `action="/admin/routers/join"`) || strings.Contains(vh, `id="d-join"`) || strings.Contains(vh, `action="/admin/routers/auto-fixes"`) {
		t.Error("a viewer is offered a form on the Setup tab")
	}
	if !strings.Contains(vh, "data-autofix-state") {
		t.Error("a viewer cannot read whether automatic fixes are on")
	}
	if strings.Contains(vh, "use Reset router on the") {
		t.Error("a viewer is pointed to a Reset router they do not have")
	}
	_, oh := getAs(t, m.app, operator, path)
	if strings.Contains(oh, "use Reset router on the") {
		t.Error("an operator is pointed to a Reset router they do not have")
	}
	if !strings.Contains(m.adminGet(t, path), `use Reset router on the <a href="/admin/routers/view?id=`+site+`&amp;tab=danger">Danger tab</a>`) {
		t.Error("the owner is not pointed to the Danger tab")
	}
	if strings.Contains(oh, `action="/admin/routers/join"`) {
		t.Error("an operator is offered the line, which the server gives to owners only")
	}
	if strings.Contains(oh, `action="/admin/routers/auto-fixes"`) || strings.Contains(oh, `data-open="d-autofix"`) {
		t.Error("automatic fixes can be paused by a non-owner")
	}
}

// After the line is made the dialog holds it, opens by itself (also without script), and keeps the cancel form.
func TestJoinLineShownInTheDialog(t *testing.T) {
	m, site, _ := uiRig(t)
	page := body(t, m.admin("POST", "/admin/routers/join", url.Values{"id": {site}}))
	d := dialogOf(page, "d-join")
	if !strings.Contains(d, `id="joincmd"`) || !strings.Contains(d, `data-copy-from="#joincmd"`) || !strings.Contains(d, `id="joincmd2"`) {
		t.Fatalf("the line, its copy buttons or the no-check variant are not in the dialog:\n%s", d)
	}
	if !regexp.MustCompile(`/j/[A-Za-z0-9_-]{43}`).MatchString(d) {
		t.Error("no line in the dialog")
	}
	for _, want := range []string{`action="/admin/routers/join/revoke"`, `name="id"`, `name="_csrf"`, "data-ports-notice"} {
		if !strings.Contains(d, want) {
			t.Errorf("the dialog lacks %q", want)
		}
	}
	for _, tag := range []string{"div", "form", "details", "dialog", "section", "header", "p", "pre", "textarea"} {
		if o, c := strings.Count(page, "<"+tag+" ")+strings.Count(page, "<"+tag+">"), strings.Count(page, "</"+tag+">"); o != c {
			t.Errorf("<%s> opened %d times and closed %d times on the page with the line", tag, o, c)
		}
	}
	if !strings.Contains(page[:strings.Index(page, "<dialog")], `data-autoopen="d-join"`) || !strings.Contains(page, `id="d-join" aria-labelledby="d-join-t" data-now`) {
		t.Error("the dialog is not set to open by itself")
	}
	if strings.Contains(page[:strings.Index(page, `id="d-join"`)], "joincmd") {
		t.Error("the line is on the page outside the dialog")
	}
	// the join form is not offered a second time next to the line
	if strings.Contains(d, `action="/admin/routers/join"`) {
		t.Error("the make-a-line form is still offered with the line")
	}
}

func TestResetRouterIsOnTheDangerTab(t *testing.T) {
	m, site, _ := uiRig(t)
	d := m.adminGet(t, "/admin/routers/view?id="+site+"&tab=danger")
	dlg := dialogOf(d, "d-rt-reset")
	for _, want := range []string{`action="/admin/routers/setup/reset"`, "data-reset-router", `name="confirm_name"`, "required", `name="id"`, `name="_csrf"`} {
		if !strings.Contains(dlg, want) {
			t.Errorf("the Danger tab's reset dialog lacks %q", want)
		}
	}
	// a wrong name is refused, as before
	if code, _ := m.postJSON(t, "/admin/routers/setup/reset", url.Values{"id": {site}, "confirm_name": {"nope"}}); code != 422 {
		t.Errorf("a wrong name was accepted: %d", code)
	}
}

func TestONUsTabCardsAndDialogs(t *testing.T) {
	a := newONUApp(t)
	a.seedONU(t, "onu2", "SN2", "", "AA:BB:CC:DD:EE:02")
	tab := a.adminGet(t, "/admin/routers/view?id="+a.site+"&tab=onus")

	vlan := dialogOf(tab, "d-onu-vlan")
	for _, want := range []string{`action="/admin/routers/onu/enable"`, `name="_csrf"`, `name="id" value="` + a.site + `"`, `name="vlan"`, `inputmode="numeric"`, "Change VLAN"} {
		if !strings.Contains(vlan, want) {
			t.Errorf("the VLAN dialog lacks %q", want)
		}
	}
	for _, want := range []string{"10.6.5.0/24", "10.6.5.1", `data-open="d-onu-vlan"`, "Subnet", "Router address"} {
		if !strings.Contains(tab, want) {
			t.Errorf("the management card lacks %q", want)
		}
	}
	script := dialogOf(tab, "d-onu-script")
	if !strings.Contains(script, `id="onu-snippet"`) || !strings.Contains(script, `data-copy-from="#onu-snippet"`) || !strings.Contains(script, "odin: onu") {
		t.Error("the script dialog lacks the script or its Copy button")
	}
	if i := strings.Index(tab, `id="d-onu-script"`); strings.Contains(tab[:i], `id="onu-snippet"`) {
		t.Error("the script is printed on the page outside its dialog")
	}
	if !strings.Contains(tab, "SN2") {
		t.Error("the ONU list changed")
	}
}

// A router that already has the network (its own check says so) is not offered the script.
func TestONUsTabHidesTheScriptWhenInPlace(t *testing.T) {
	a := newONUApp(t)
	a.seedONU(t, "onu2", "SN2", "", "AA:BB:CC:DD:EE:02")
	a.rt.SeedOne("/system/resource", routeros.Row{"version": "7.25.1 (stable)", "board-name": "RB5009"}) // a router that answers
	if tab := a.adminGet(t, "/admin/routers/view?id="+a.site+"&tab=onus"); !strings.Contains(tab, `id="d-onu-script"`) {
		t.Fatal("a router without the network is not offered the script")
	}
	var st store.Site
	a.st.View(func(d *store.Data) { st = d.Sites[a.site] })
	p, err := a.mgr.ONUPlan(st)
	if err != nil {
		t.Fatal(err)
	}
	rt := a.rt
	rt.SeedRow("/interface/vlan", routeros.Row{"name": p.Iface, "vlan-id": strconv.Itoa(p.VLAN), "interface": sites.ONUMgmtParent(a.mgr.Effective(st)), "arp": "reply-only"})
	rt.SeedRow("/ip/address", routeros.Row{"address": p.GatewayCIDR, "interface": p.Iface})
	rt.SeedRow("/ip/dhcp-server", routeros.Row{"name": sites.ONUMgmtDHCPServer, "interface": p.Iface, "add-arp": "yes"})
	fwd, in := p.Rules()
	for _, r := range append(fwd, in...) {
		rt.SeedRow("/ip/firewall/filter", routeros.Row(r.Body("")))
	}
	if _, err := a.mgr.Checks(t.Context(), a.site, true); err != nil {
		t.Fatal(err)
	}
	tab := a.adminGet(t, "/admin/routers/view?id="+a.site+"&tab=onus")
	if strings.Contains(tab, `id="d-onu-script"`) || strings.Contains(tab, `id="onu-snippet"`) || strings.Contains(tab, "Routers built before this feature") {
		t.Error("the script is offered to a router that has the network")
	}
	if !strings.Contains(tab, `id="d-onu-vlan"`) {
		t.Error("the VLAN form went with it")
	}
}

// Only the router's own "ok" hides the script. A router that cannot be read, or says anything else, keeps it, and the
// tab still renders (and does not wait on the router again at once).
func TestONUsTabKeepsTheScriptWhenTheRouterCannotBeRead(t *testing.T) {
	a := newONUApp(t)
	a.seedONU(t, "onu2", "SN2", "", "AA:BB:CC:DD:EE:02")
	a.rt.SetFail(errors.New("dial tcp 10.99.0.2:443: connect: connection refused"))
	for i := 0; i < 2; i++ {
		tab := a.adminGet(t, "/admin/routers/view?id="+a.site+"&tab=onus")
		if !strings.Contains(tab, `id="d-onu-script"`) || !strings.Contains(tab, `id="d-onu-vlan"`) || !strings.Contains(tab, "SN2") {
			t.Fatalf("view %d: the tab lost the script, the VLAN form or the ONU list when the router failed", i)
		}
	}
}

// The last join report is one row (when, RouterOS version, verdict) and its lines are still on the page, behind
// "Show the report".
func TestSetupTabLastJoinReportKeepsItsLines(t *testing.T) {
	m, site, _ := uiRig(t)
	if err := m.st.Update(func(d *store.Data) error {
		d.Settings[sites.JoinReportKey(site)] = store.Setting{Key: sites.JoinReportKey(site),
			Value: "at=2026-11-18T09:00:00Z ok=false ros=7.25.1\n5 DHCP: failure: already have such name\n6 NTP: failure: no server", UpdatedAt: time.Now()}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	h := m.adminGet(t, "/admin/routers/view?id="+site+"&tab=setup")
	i := strings.Index(h, "Last join report")
	if i < 0 {
		t.Fatal("no last join report")
	}
	sec := h[i:]
	for _, want := range []string{"RouterOS 7.25.1", "Needs a look", "Show the report", "5 DHCP: failure: already have such name", "6 NTP: failure: no server"} {
		if !strings.Contains(sec, want) {
			t.Errorf("the join report lacks %q", want)
		}
	}
}
