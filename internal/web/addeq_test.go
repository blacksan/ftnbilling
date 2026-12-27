package web_test

import (
	"net/url"
	"regexp"
	"sort"
	"strings"
	"testing"

	"ispbill/internal/store"
)

var (
	reAddBtn  = regexp.MustCompile(`<a class="btn" href="#([a-z-]+)">(?s:.{0,300}?)Add equipment</a>`)
	reChoice  = regexp.MustCompile(`<li><a href="#([a-z-]+)" data-open="`)
	reCtlName = regexp.MustCompile(`<(?:input|select|textarea)\b[^>]*\bname="([^"]+)"`)
)

// addDlg is the markup of one dialog of a page ("" when it has none).
func addDlg(h, id string) string {
	i := strings.Index(h, `id="`+id+`"`)
	for i >= 0 && !strings.HasPrefix(h[strings.LastIndex(h[:i], "<"):], "<dialog") {
		j := strings.Index(h[i+1:], `id="`+id+`"`)
		if j < 0 {
			return ""
		}
		i += 1 + j
	}
	if i < 0 {
		return ""
	}
	return h[strings.LastIndex(h[:i], "<") : i+strings.Index(h[i:], "</dialog>")]
}

func choicesOf(h string) string {
	var out []string
	for _, m := range reChoice.FindAllStringSubmatch(addDlg(h, "addeq"), -1) {
		out = append(out, m[1])
	}
	return strings.Join(out, " ")
}

func ctlNames(h string) string {
	var out []string
	for _, m := range reCtlName.FindAllStringSubmatch(h, -1) {
		out = append(out, m[1])
	}
	sort.Strings(out)
	return strings.Join(out, " ")
}

func TestAddEquipmentOnEveryTab(t *testing.T) {
	a := eqRig(t)
	for tab, want := range map[string]string{
		"routers": "addrouter add-olt add add-other",
		"olt":     "add-olt addrouter add add-other",
		"onu":     "add addrouter add-olt add-other",
		"other":   "add addrouter add-olt add-onu", // "#add" is the tab's own form
		"tree":    "addrouter add-olt add add-other",
	} {
		h := a.adminGet(t, "/admin/equipment?tab="+tab)
		m := reAddBtn.FindAllStringSubmatch(h, -1)
		if len(m) != 1 || m[0][1] != "addeq" {
			t.Errorf("%s: want one Add equipment button, got %v", tab, m)
		}
		if got := choicesOf(h); got != want {
			t.Errorf("%s: choices %q, want %q", tab, got, want)
		}
		for _, id := range strings.Fields(want) {
			d := addDlg(h, id)
			if d == "" || !strings.Contains(d, `data-open="addeq">Back</a>`) || !strings.Contains(d, `aria-label="Close"`) {
				t.Errorf("%s: dialog %s is missing, or has no Back or close cross", tab, id)
			}
		}
		for _, gone := range []string{">Add router</button></div></div>", ">Add ONU</a>", ">Add item</a>", ">Add OLT</a></div></div>"} {
			if strings.Contains(h, gone) {
				t.Errorf("%s: lead row still has %q", tab, gone)
			}
		}
	}
	for tab, want := range map[string]string{"onu": `href="#import"`, "other": `href="/admin/equipment?tab=onu#import"`} {
		if !strings.Contains(a.adminGet(t, "/admin/equipment?tab="+tab), want) {
			t.Errorf("%s: no Import a list button", tab)
		}
	}
}

func TestAddEquipmentByRole(t *testing.T) {
	a := eqRig(t)
	op := signIn(t, a.ts, a.srv, a.st, seedUser(t, a.srv, a.st, "olga", store.RoleOperator, longPW))
	vic := signIn(t, a.ts, a.srv, a.st, seedUser(t, a.srv, a.st, "vic", store.RoleViewer, longPW))
	for _, tab := range []string{"routers", "olt", "onu", "other", "tree"} {
		_, h := getAs(t, a, op, "/admin/equipment?tab="+tab)
		if c := choicesOf(h); strings.Contains(c, "addrouter") || len(strings.Fields(c)) != 3 {
			t.Errorf("%s: operator choices %q", tab, c)
		}
		_, h = getAs(t, a, vic, "/admin/equipment?tab="+tab)
		if strings.Contains(h, "Add equipment") || addDlg(h, "add-olt") != "" || addDlg(h, "add") != "" {
			t.Errorf("%s: a viewer is offered to add equipment", tab)
		}
	}
}

// The dialog and the no-script page post the fields the page posted before the dialog existed.
func TestAddOLTFieldsUnchanged(t *testing.T) {
	a := eqRig(t)
	const before = "_csrf firmware id mac mgmt_ip mgmt_pass mgmt_user model name notes pon_apt_1 pon_apt_2 pon_apt_3 pon_apt_4 pon_form pon_ports router_port serial site status"
	page := noDialogs(mainOf(a.adminGet(t, "/admin/olts/new?site="+a.site)))
	dlg := addDlg(a.adminGet(t, "/admin/equipment?tab=olt"), "add-olt")
	for name, h := range map[string]string{"page": page, "dialog": dlg} {
		if got := ctlNames(h); got != before {
			t.Errorf("%s posts %q", name, got)
		}
		more := h[strings.Index(h, `<details class="more">`):]
		top := h[:strings.Index(h, `<details class="more">`)]
		if got := ctlNames(top); got != "_csrf id mac mgmt_pass mgmt_user name router_port site" {
			t.Errorf("%s: visible fields %q", name, got)
		}
		if !strings.Contains(more, `name="pon_ports" type="number" min="0" max="64" value="4"`) || !strings.Contains(more, `value="installed" selected`) {
			t.Errorf("%s: defaults changed", name)
		}
	}
}

func TestAddOLTRefusedReopensDialog(t *testing.T) {
	a := eqRig(t)
	f := url.Values{"name": {"Block B OLT"}, "mac": {"48:21:B8:00:00:09"}, "site": {a.site}, "model": {"V1600D"}, "status": {"installed"},
		"mgmt_user": {"adm"}, "mgmt_pass": {"Sekret-Pass-77"}, "mgmt_ip": {"nonsense"}, "pon_ports": {"4"}}
	r := a.admin("POST", "/admin/olts/save", f)
	h := body(t, r)
	d := addDlg(h, "add-olt")
	if r.StatusCode != 422 || !strings.Contains(d, "data-now") || !strings.Contains(d, "management address") {
		t.Fatalf("refused save: %d, dialog %q", r.StatusCode, d)
	}
	if n := strings.Count(h, "management address must"); n != 1 {
		t.Errorf("the error is said %d times", n)
	}
	for _, want := range []string{`value="Block B OLT"`, `value="48:21:B8:00:00:09"`, `value="V1600D"`, `value="adm"`, `value="nonsense"`, `<details class="more" open>`} {
		if !strings.Contains(d, want) {
			t.Errorf("reopened dialog lacks %q", want)
		}
	}
	if strings.Contains(h, "Sekret-Pass-77") {
		t.Error("the password is echoed")
	}
	// an error about a field in sight leaves More details closed
	f.Set("mgmt_ip", "")
	f.Set("mac", "zz")
	d = addDlg(body(t, a.admin("POST", "/admin/olts/save", f)), "add-olt")
	if !strings.Contains(d, `<details class="more">`) {
		t.Error("More details is open for a MAC error")
	}
}

func TestAddEquipmentDeepLinks(t *testing.T) {
	a := eqRig(t)
	h := a.adminGet(t, "/admin/equipment?tab=onu&add_mac=68:22:9F:00:00:44&add_serial=DEEP1&add_model=F660")
	d := addDlg(h, "add")
	for _, want := range []string{`value="68:22:9F:00:00:44"`, `value="DEEP1"`, `value="F660"`, ">MAC<input", "V-SOL: the MAC on the label. Other makes: the MAC the router sees."} {
		if !strings.Contains(d, want) {
			t.Errorf("prefilled ONU form lacks %q", want)
		}
	}
	if !strings.Contains(h, `data-autoopen="add"`) || strings.Contains(h, "WAN MAC the router sees") {
		t.Error("deep link does not open the form, or the old MAC advice is still there")
	}
	if h := a.adminGet(t, "/admin/routers?add=1"); !strings.Contains(h, `data-autoopen="addrouter"`) || addDlg(h, "addrouter") == "" {
		t.Error("?add=1 no longer opens Add router")
	}
	if h := a.adminGet(t, "/admin/olts/new"); !strings.Contains(h, `action="/admin/olts/save"`) {
		t.Error("/admin/olts/new has no form")
	}
}

// An ONU just given to a house is not offered again on the next load.
func TestUsedONULeavesTheChooser(t *testing.T) {
	a := eqRig(t)
	a.adminPost(t, "/admin/equipment/save", url.Values{"kind": {"ont"}, "serial": {"ZTEGFREE9"}, "mac": {"68:22:9F:00:00:99"}})
	var id, apt string
	a.st.View(func(d *store.Data) {
		for _, e := range d.Equipment {
			if e.Serial == "ZTEGFREE9" {
				id = e.ID
			}
		}
		apt = d.SiteApartmentIDs(a.site)[0]
	})
	chooser := func() string { return addDlg(a.adminGet(t, "/admin/accounts"), "addcustomer") }
	if !strings.Contains(chooser(), id) {
		t.Fatal("the new ONU is not offered")
	}
	a.adminPost(t, "/admin/accounts/create", url.Values{"equipment_id": {id}, "apartment_id": {apt}, "unit": {"Z9"}, "site": {a.site}})
	if strings.Contains(chooser(), id) {
		t.Error("the used ONU is still offered")
	}
}

func TestUnusedONUIsNotAnAlarm(t *testing.T) {
	a := eqRig(t)
	a.adminPost(t, "/admin/equipment/save", url.Values{"kind": {"ont"}, "serial": {"ZTEGIDLE1"}, "mac": {"68:22:9F:00:00:55"}})
	list := noDialogs(mainOf(a.adminGet(t, "/admin/equipment?tab=onu&q=ZTEGIDLE1")))
	if !strings.Contains(list, ">Not used yet</span>") || strings.Contains(list, "Authorised, not contacted") {
		t.Error("an unused ONU in stock should read Not used yet")
	}
}

const macHint = "V-SOL: the MAC on the label. Other makes: the MAC the router sees."

func TestMACWordingNamesVSOL(t *testing.T) {
	a := eqRig(t)
	h := a.adminGet(t, "/admin/equipment?tab=onu")
	for name, d := range map[string]string{"add ONU": addDlg(h, "add"), "add customer": addDlg(h, "addcustomer")} {
		if !strings.Contains(d, macHint) || strings.Contains(d, "MAC (on the label)") {
			t.Errorf("%s: wrong MAC wording", name)
		}
	}
}

func TestOtherKindDefaultsToSwitch(t *testing.T) {
	a := eqRig(t)
	d := addDlg(a.adminGet(t, "/admin/equipment?tab=other"), "add")
	if !strings.Contains(d, "<select name=\"kind\"><option>switch</option><option>splitter</option><option>other</option><option>router</option></select>") {
		t.Errorf("kind order: %s", d)
	}
}

func TestAddOLTStatusFollowsRouter(t *testing.T) {
	a := eqRig(t)
	one := addDlg(a.adminGet(t, "/admin/equipment?tab=olt"), "add-olt")
	if !strings.Contains(one, `value="`+a.site+`" selected`) || !strings.Contains(one, `value="installed" selected`) {
		t.Error("the only router should be chosen, and the OLT installed")
	}
	a.adminPost(t, "/admin/routers/create", url.Values{"name": {"Second Court"}})
	two := addDlg(a.adminGet(t, "/admin/equipment?tab=olt"), "add-olt")
	if !strings.Contains(two, `value="in_stock" selected`) || !strings.Contains(two, "<noscript>") {
		t.Error("with no router chosen the OLT should default to in stock, with the no-script line")
	}
}

func TestOperatorHasNoAddRouter(t *testing.T) {
	a := eqRig(t)
	op := signIn(t, a.ts, a.srv, a.st, seedUser(t, a.srv, a.st, "olga", store.RoleOperator, longPW))
	for _, p := range []string{"/admin", "/admin/routers", "/admin/equipment?tab=routers", "/admin/equipment?tab=routers&state=offline", "/admin/fleet", "/admin/map", "/admin/routers?add=1"} {
		_, h := getAs(t, a, op, p)
		if strings.Contains(h, `id="addrouter"`) || strings.Contains(h, `data-open="addrouter"`) || strings.Contains(h, `data-autoopen="addrouter"`) {
			t.Errorf("%s: an operator is offered Add router", p)
		}
	}
	// making a paste line is the owner's too
	var site string
	a.st.View(func(d *store.Data) {
		for id := range d.Sites {
			site = id
		}
	})
	if c, h := getAs(t, a, op, "/admin/routers/view?id="+site+"&tab=setup"); c != 200 || strings.Contains(h, `id="d-join"`) || strings.Contains(h, `data-open="d-join"`) {
		t.Errorf("setup tab %q (%d): an operator is offered the paste line", site, c)
	}
}

func TestPasteLineDialog(t *testing.T) {
	m, joined, _ := uiRig(t)
	join := func(site string) string {
		return addDlg(body(t, m.admin("POST", "/admin/routers/join", url.Values{"id": {site}})), "d-join")
	}
	body(t, m.admin("POST", "/admin/routers/create", url.Values{"name": {"Fresh Court"}}))
	var fresh string
	m.st.View(func(d *store.Data) {
		for id, s := range d.Sites {
			if s.Name == "Fresh Court" {
				fresh = id
			}
		}
	})
	d := join(fresh)
	if !strings.Contains(d, "data-steps-only") || !strings.Contains(d, "<noscript><p class=\"muted\">Reloading this page makes a new line and cancels this one.") {
		t.Errorf("never-joined router: %s", d)
	}
	if strings.Contains(join(joined), "data-steps-only") {
		t.Error("a joined router shows the first set-up steps")
	}
}
