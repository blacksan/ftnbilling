package web_test

import (
	"encoding/json"
	"net/url"
	"strings"
	"testing"

	"ispbill/internal/billing"
	"ispbill/internal/store"
)

// The register rule on the web and the API: a house's device is an ONU chosen from the register; nobody types a MAC.

const ruleMsg = "Choose the ONU from the register. If it is not there yet, add it to the register first."

func (a *app) ontID(t *testing.T, serial string) string {
	t.Helper()
	var id string
	a.st.View(func(d *store.Data) { e, _ := d.ONTBySerial(serial); id = e.ID })
	if id == "" {
		t.Fatalf("no ONU %s", serial)
	}
	return id
}

func TestWebAddCustomerNeedsTheONUFromTheRegister(t *testing.T) {
	a := newApp(t, false)
	// the dialog has no MAC field: a required, searchable ONU chooser of in-stock ONUs with a MAC
	a.adminPost(t, "/admin/equipment/save", url.Values{"kind": {"ont"}, "serial": {"V26051300488"}, "mac": {"68:22:9F:12:7C:87"}, "model": {"V2804N"}})
	a.adminPost(t, "/admin/equipment/save", url.Values{"kind": {"ont"}, "serial": {"NOMAC1"}})
	page := a.adminGet(t, "/admin/accounts")
	dlg := page[strings.Index(page, `id="addcustomer"`):]
	dlg = dlg[:strings.Index(dlg, "</dialog>")]
	for _, want := range []string{`name="equipment_id" required data-onu-select`, `data-serial="V26051300488"`, `data-mac="68:22:9F:12:7C:87"`, `data-model="V2804N"`, "V26051300488 &middot; 68:22:9F:12:7C:87 &middot; V2804N"} {
		if !strings.Contains(dlg, want) {
			t.Errorf("dialog lacks %q", want)
		}
	}
	if strings.Contains(dlg, `name="mac"`) || strings.Contains(dlg, "NOMAC1") || strings.Contains(dlg, "type the MAC") {
		t.Errorf("the dialog still takes a typed MAC, or offers an ONU without a MAC:\n%s", dlg)
	}
	// refused without an ONU, and with a typed MAC alone (JSON and without JS)
	apt := aptOf(t, a.st, a.site)
	for _, f := range []url.Values{{"flat": {"Flat 1"}, "apartment_id": {apt}, "raw": {"1"}}, {"flat": {"Flat 1"}, "apartment_id": {apt}, "mac": {"68:22:9F:12:7C:87"}, "raw": {"1"}}} {
		r := a.adminJSON(t, "POST", "/admin/accounts/create", f)
		var j map[string]any
		if err := json.Unmarshal([]byte(body(t, r)), &j); err != nil || j["ok"] != false || j["error"] != ruleMsg {
			t.Fatalf("%v: %v %v", f, j, err)
		}
		if loc := a.adminPost(t, "/admin/accounts/create", f); !strings.Contains(loc, "Error: "+ruleMsg) {
			t.Fatalf("no-JS: %s", loc)
		}
	}
	// with the ONU: the house gets its MAC and the ONU is installed there
	eq := a.ontID(t, "V26051300488")
	a.adminPost(t, "/admin/accounts/create", url.Values{"flat": {"Flat 1"}, "equipment_id": {eq}})
	h := a.account(t, "Flat 1")
	if h.MAC != "68:22:9F:12:7C:87" {
		t.Fatalf("MAC %s", h.MAC)
	}
	a.st.View(func(d *store.Data) {
		if e := d.Equipment[eq]; e.Status != store.EqInstalled || e.AccountID != h.ID {
			t.Fatalf("ONU %+v", e)
		}
	})
}

func TestWebReplaceTheONUAndNoTypedMAC(t *testing.T) {
	a := newApp(t, false)
	a.adminPost(t, "/admin/accounts/create", url.Values{"flat": {"Flat 1"}, "mac": {"68:22:9F:00:10:01"}})
	h := a.account(t, "Flat 1")
	a.adminPost(t, "/admin/equipment/save", url.Values{"kind": {"ont"}, "serial": {"SPARE1"}, "mac": {"68:22:9F:00:10:02"}, "model": {"V2804N"}})
	page := a.adminGet(t, "/admin/accounts/view?code="+h.Code)
	i := strings.Index(page, `id="replace-ont"`)
	dlg := page[i : i+strings.Index(page[i:], "</dialog>")]
	if !strings.Contains(dlg, `action="/admin/accounts/swaponu"`) || !strings.Contains(dlg, `name="equipment" required data-onu-select`) || !strings.Contains(dlg, `data-serial="SPARE1"`) ||
		strings.Contains(dlg, "by hand") || strings.Contains(dlg, `action="/admin/accounts/mac"`) || strings.Contains(dlg, `name="mac"`) {
		t.Fatalf("Replace the ONU:\n%s", dlg)
	}
	// an old form posting a typed MAC is refused in words
	if loc := a.adminPost(t, "/admin/accounts/mac", url.Values{"id": {h.ID}, "mac": {"68:22:9F:00:10:09"}}); !strings.Contains(loc, ruleMsg) {
		t.Fatalf("typed change: %s", loc)
	}
	if got := a.account(t, "Flat 1"); got.MAC != "68:22:9F:00:10:01" {
		t.Fatalf("MAC changed: %s", got.MAC)
	}
	if loc := a.adminPost(t, "/admin/accounts/swaponu", url.Values{"id": {h.ID}, "equipment": {a.ontID(t, "SPARE1")}, "old": {"faulty"}}); !strings.Contains(loc, "swapped") {
		t.Fatal(loc)
	}
	if got := a.account(t, "Flat 1"); got.MAC != "68:22:9F:00:10:02" {
		t.Fatalf("swap: %s", got.MAC)
	}
}

// Item 8 and item 10: the house's ONU shows once on the subscriber page, and the ONU list (one router in view, ONU
// not placed on an OLT) shows the same house for it.
func TestSubscriberPageAndONUListAgreeOnTheHouse(t *testing.T) {
	a := newApp(t, false)
	a.adminPost(t, "/admin/equipment/save", url.Values{"kind": {"ont"}, "serial": {"V26051300488"}, "mac": {"68:22:9F:12:7C:87"}, "model": {"V2804N"}})
	a.adminPost(t, "/admin/accounts/create", url.Values{"flat": {"Flat 7"}, "tenant": {"Wanjiru"}, "equipment_id": {a.ontID(t, "V26051300488")}})
	h := a.account(t, "Flat 7")
	page := a.adminGet(t, "/admin/accounts/view?code="+h.Code)
	card := page[strings.Index(page, `id="c-eq-h"`):]
	card = card[:strings.Index(card, "</section>")]
	if !strings.Contains(card, "<dt>ONU</dt>") || !strings.Contains(card, "V26051300488") || strings.Count(card, "68:22:9F:12:7C:87") != 1 || strings.Contains(card, "House MAC") {
		t.Fatalf("equipment card:\n%s", card)
	}
	list := a.adminGet(t, "/admin/equipment?tab=onu")
	i := strings.Index(list, "<b>V26051300488</b>")
	if i < 0 {
		t.Fatal("ONU not listed")
	}
	row := list[i : i+strings.Index(list[i:], "</tr>")]
	if !strings.Contains(row, "code="+h.Code) || !strings.Contains(row, "Wanjiru") || strings.Contains(row, "no house") || !strings.Contains(row, "PON not known yet") || strings.Contains(row, "not placed") {
		t.Fatalf("ONU row:\n%s", row)
	}
}

func TestRepairToDoOnTheSubscriberPage(t *testing.T) {
	a := newApp(t, false)
	a.adminPost(t, "/admin/accounts/create", url.Values{"flat": {"Flat 3"}, "mac": {"68:22:9F:00:20:01"}})
	h := a.account(t, "Flat 3")
	if err := a.st.Update(func(d *store.Data) error { // a house made before the register rule
		for k, e := range d.Equipment {
			if e.AccountID == h.ID {
				delete(d.Equipment, k)
				for id, ev := range d.EquipmentEvents { // its history goes with it (Postgres keeps them tied)
					if ev.EquipmentID == k {
						delete(d.EquipmentEvents, id)
					}
				}
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	page := a.adminGet(t, "/admin/accounts/view?code="+h.Code)
	for _, want := range []string{`data-house-onu="missing"`, "<b>This house's ONU is not in the register.</b>", `data-open="d-addonu"`, "Add it to the register", `id="d-addonu"`, `name="mac" value="68:22:9F:00:20:01" readonly`} {
		if !strings.Contains(page, want) {
			t.Errorf("page lacks %q", want)
		}
	}
	if l := a.adminGet(t, "/admin/equipment?tab=onu"); !strings.Contains(l, `data-house-issues="1"`) || !strings.Contains(l, "code="+h.Code) {
		t.Error("the ONU tab does not count the house")
	}
	next := "/admin/accounts/view?code=" + h.Code
	loc := a.adminPost(t, "/admin/equipment/save", url.Values{"kind": {"ont"}, "serial": {"LEG3"}, "mac": {"68:22:9F:00:20:01"}, "site": {h.SiteID}, "next": {next}, "done": {next}})
	if !strings.HasPrefix(loc, next) || !strings.Contains(loc, "installed at house") {
		t.Fatalf("save: %s", loc)
	}
	a.st.View(func(d *store.Data) {
		if e, _ := d.ONTBySerial("LEG3"); e.Status != store.EqInstalled || e.AccountID != h.ID {
			t.Fatalf("not linked: %+v", e)
		}
	})
	if p := a.adminGet(t, next); strings.Contains(p, "data-house-onu") {
		t.Fatal("the to-do stays after the ONU was added")
	}
}

func TestDeepLinksMapToTheRegister(t *testing.T) {
	a := newApp(t, false)
	// an unknown MAC opens Add ONU prefilled
	r := a.admin("GET", "/admin/accounts?mac=68-22-9f-00-30-01", nil)
	r.Body.Close()
	if loc := r.Header.Get("Location"); r.StatusCode != 303 || loc != "/admin/equipment?tab=onu&add_mac=68%3A22%3A9F%3A00%3A30%3A01#add" {
		t.Fatalf("unknown MAC: %d %s", r.StatusCode, loc)
	}
	if p := a.adminGet(t, "/admin/equipment?tab=onu&add_mac=68:22:9F:00:30:01&add_vendor=V-SOL"); !strings.Contains(p, `name="mac" value="68:22:9F:00:30:01"`) || !strings.Contains(p, "vendor guess V-SOL") {
		t.Fatal("Add ONU not prefilled")
	}
	// a MAC of an in-stock ONU opens Add customer with it chosen
	a.adminPost(t, "/admin/equipment/save", url.Values{"kind": {"ont"}, "serial": {"DL1"}, "mac": {"68:22:9F:00:30:01"}})
	id := a.ontID(t, "DL1")
	if p := a.adminGet(t, "/admin/accounts?mac=68:22:9F:00:30:01"); !strings.Contains(p, `data-autoopen="addcustomer" data-equipment="`+id+`"`) {
		t.Fatal("?mac= of an in-stock ONU does not choose it")
	}
}

func TestAPIAccountsNeedTheONUFromTheRegister(t *testing.T) {
	r := newAPIRig(t)
	raw := map[string]string{"X-Test-Raw": "1"}
	apt := aptOf(t, r.st, r.A.ID)
	for _, body := range []map[string]any{{"apartment_id": apt, "unit": "N1"}, {"apartment_id": apt, "unit": "N1", "mac": "68:22:9F:00:40:01"}} {
		x := r.call(r.oper.Access, "POST", "/accounts", body, raw)
		var e struct {
			Error struct {
				Code, Message string
				Details       struct{ Fields map[string]string }
			}
		}
		_ = json.Unmarshal(x.Raw, &e)
		if x.Status != 400 || e.Error.Code != "validation_failed" || e.Error.Message != ruleMsg || e.Error.Details.Fields["mac"] != ruleMsg || e.Error.Details.Fields["equipment_id"] != ruleMsg {
			t.Fatalf("%v: %d %s", body, x.Status, x.Raw)
		}
	}
	// the chooser's list: in-stock ONUs with a MAC, by part of the serial or the MAC
	o1, _ := r.svc.SaveEquipment(billing.EquipmentInput{Kind: store.KindONT, Serial: "V26051300488", MAC: "68:22:9F:12:7C:87", Model: "V2804N"})
	r.svc.SaveEquipment(billing.EquipmentInput{Kind: store.KindONT, Serial: "ZTEG2", MAC: "34:E7:0B:00:00:02"})
	r.svc.SaveEquipment(billing.EquipmentInput{Kind: store.KindONT, Serial: "NOMAC"})
	for q, want := range map[string]int{"": 2, "7c87": 1, "7C:87": 1, "v2605": 1, "zteg": 1, "nomac": 0} {
		x := r.call(r.view.Access, "GET", "/equipment?assignable=1&q="+url.QueryEscape(q), nil, nil)
		if n := len(x.JSON(t)["items"].([]any)); x.Status != 200 || n != want {
			t.Errorf("q=%q: %d items, want %d", q, n, want)
		}
	}
	// the ONU (and its own MAC with it, as older apps send) is accepted
	x := r.call(r.oper.Access, "POST", "/accounts", map[string]any{"apartment_id": apt, "unit": "N1", "equipment_id": o1.ID, "mac": "68:22:9f:12:7c:87"}, raw)
	if x.Status != 201 || x.JSON(t)["mac"] != "68:22:9F:12:7C:87" {
		t.Fatalf("with the ONU: %d %s", x.Status, x.Raw)
	}
	id := x.JSON(t)["id"].(string)
	// PUT /accounts/{id}/mac: a typed MAC is refused; another register ONU replaces the old one
	if y := r.call(r.oper.Access, "PUT", "/accounts/"+id+"/mac", map[string]any{"mac": "68:22:9F:00:40:09"}, raw); y.Status != 400 || !strings.Contains(string(y.Raw), ruleMsg) {
		t.Fatalf("typed change: %d %s", y.Status, y.Raw)
	}
	o2, _ := r.svc.SaveEquipment(billing.EquipmentInput{Kind: store.KindONT, Serial: "SPARE", MAC: "68:22:9F:00:40:02"})
	if y := r.call(r.oper.Access, "PUT", "/accounts/"+id+"/mac", map[string]any{"equipment_id": o2.ID}, raw); y.Status != 200 || y.JSON(t)["mac"] != "68:22:9F:00:40:02" {
		t.Fatalf("change by ONU: %d %s", y.Status, y.Raw)
	}
	r.st.View(func(d *store.Data) {
		if e := d.Equipment[o1.ID]; e.Status != store.EqReturned || e.AccountID != "" {
			t.Fatalf("the old ONU: %+v", e)
		}
	})
	// attach from New devices: a device the register does not know is refused
	if y := r.call(r.oper.Access, "POST", "/unregistered/attach", map[string]any{"site_id": r.A.ID, "mac": "68:22:9F:00:40:07", "account_id": id}, raw); y.Status != 400 || !strings.Contains(string(y.Raw), billing.ErrONUNotInRegister.Error()) {
		t.Fatalf("attach unknown: %d %s", y.Status, y.Raw)
	}
}
