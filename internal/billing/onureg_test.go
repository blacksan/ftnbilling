package billing

import (
	"context"
	"errors"
	"strings"
	"testing"

	"ispbill/internal/store"
)

// The register rule: a house's MAC is always the WAN MAC of a register ONU installed at that house.

func (e *env) ont(t *testing.T, serial, mac, model string) store.Equipment {
	t.Helper()
	o, err := e.svc.SaveEquipment(EquipmentInput{Kind: store.KindONT, Serial: serial, MAC: mac, Model: model})
	if err != nil {
		t.Fatal(err)
	}
	return o
}

func (e *env) eq(id string) (out store.Equipment) {
	e.st.View(func(d *store.Data) { out = d.Equipment[id] })
	return out
}

func TestCreateAccountNeedsTheONUFromTheRegister(t *testing.T) {
	e := newEnv(t)
	apt := e.apt(t, "MG One", e.site)
	in := AccountInput{ApartmentID: apt.ID, SiteID: e.site, Unit: "A1"}
	if _, err := e.svc.CreateAccount(in); !errors.Is(err, ErrChooseONU) || err.Error() != "Choose the ONU from the register. If it is not there yet, add it to the register first." {
		t.Fatalf("no ONU: %v", err)
	}
	in.MAC = "68:22:9F:12:7C:87"
	if _, err := e.svc.CreateAccount(in); !errors.Is(err, ErrChooseONU) {
		t.Fatalf("a typed MAC alone: %v", err)
	}
	// a typed MAC that is in the register is still a typed MAC: refused
	o := e.ont(t, "V26051300488", "68:22:9F:12:7C:87", "V2804N")
	if _, err := e.svc.CreateAccount(in); !errors.Is(err, ErrChooseONU) {
		t.Fatalf("a typed MAC of a register ONU, without the ONU: %v", err)
	}
	e.st.View(func(d *store.Data) {
		if len(d.Accounts) != 0 {
			t.Fatal("an account was made")
		}
	})
	// the ONU with another MAC sent with it is refused; with its own MAC (older apps send both) it is accepted
	in.EquipmentID, in.MAC = o.ID, "68:22:9F:12:7C:88"
	if _, err := e.svc.CreateAccount(in); err == nil || !strings.Contains(err.Error(), "not the WAN MAC of the chosen ONU") {
		t.Fatalf("mismatch: %v", err)
	}
	in.MAC = "68-22-9f-12-7c-87"
	a, err := e.svc.CreateAccount(in)
	if err != nil {
		t.Fatal(err)
	}
	if a.MAC != "68:22:9F:12:7C:87" {
		t.Fatalf("house MAC %s", a.MAC)
	}
	got := e.eq(o.ID)
	if got.Status != store.EqInstalled || got.AccountID != a.ID || got.SiteID != a.SiteID {
		t.Fatalf("ONU not installed at the house: %+v", got)
	}
	// the same ONU cannot go to a second house
	if _, err := e.svc.CreateAccount(AccountInput{ApartmentID: apt.ID, SiteID: e.site, Unit: "A2", EquipmentID: o.ID}); err == nil {
		t.Fatal("one ONU, two houses")
	}
	// an ONU with no WAN MAC cannot be chosen
	nomac, _ := e.svc.SaveEquipment(EquipmentInput{Kind: store.KindONT, Serial: "NOMAC1"})
	if _, err := e.svc.CreateAccount(AccountInput{ApartmentID: apt.ID, SiteID: e.site, Unit: "A3", EquipmentID: nomac.ID}); err == nil || !strings.Contains(err.Error(), "no WAN MAC") {
		t.Fatalf("ONU without MAC: %v", err)
	}
	// the device flows map a device seen on a router to its register ONU, and refuse one the register does not know
	if _, err := e.svc.CreateFromDevice(context.Background(), DeviceAccountInput{ApartmentID: apt.ID, SiteID: e.site, Unit: "A4", MAC: "68:22:9F:00:00:99"}); !errors.Is(err, ErrONUNotInRegister) {
		t.Fatalf("unknown device: %v", err)
	}
}

func TestONUStockChooser(t *testing.T) {
	e := newEnv(t)
	a := e.ont(t, "V26051300488", "68:22:9F:12:7C:87", "V2804N")
	b := e.ont(t, "ZTEGC8A1B2C3", "34:E7:0B:11:22:33", "F670L")
	e.svc.SaveEquipment(EquipmentInput{Kind: store.KindONT, Serial: "NOMAC"})                            // no WAN MAC: not offered
	e.svc.SaveEquipment(EquipmentInput{Kind: store.KindSwitch, Serial: "SW1", MAC: "AA:00:00:00:00:01"}) // not an ONU
	f := e.ont(t, "FAULTY1", "AA:00:00:00:00:02", "")
	if err := e.svc.ReturnEquipment(f.ID, store.EqFaulty, "dead"); err != nil {
		t.Fatal(err)
	}
	h := e.flat(t, "Flat 1", "AA:00:00:00:00:03") // its ONU is installed: not offered
	_ = h
	ids := func(q string) (out []string) {
		for _, c := range e.svc.ONUStock(q) {
			out = append(out, c.Serial)
		}
		return
	}
	if got := strings.Join(ids(""), ","); got != a.Serial+","+b.Serial {
		t.Fatalf("stock: %s", got)
	}
	for q, want := range map[string]string{
		"v2605":     a.Serial, // partial serial, any case
		"7C:87":     a.Serial, // partial MAC with colons
		"7c87":      a.Serial, // without colons
		"12-7c-87":  a.Serial, // other separators
		"e70b":      b.Serial, // MAC hex
		"f670":      b.Serial, // model
		"68229f127": a.Serial, // the MAC's start, bare
		"zzz":       "",       // nothing
		"00:00:02":  "",       // the faulty one is not in stock
		"aa0000":    "",       // the switch and the installed ONU are not offered
	} {
		if got := strings.Join(ids(q), ","); got != want {
			t.Errorf("q=%q: %q, want %q", q, got, want)
		}
	}
}

func TestReplaceTheONUIsTheOnlyWayToChangeAHouseDevice(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	h := e.flat(t, "Flat 1", "68:22:9F:00:01:01")
	old, _ := e.svc.ONTByMAC("68:22:9F:00:01:01")
	// a device the register does not know cannot be attached
	if _, err := e.svc.AttachDevice(ctx, e.site, "68:22:9F:00:01:02", h.ID); !errors.Is(err, ErrONUNotInRegister) {
		t.Fatalf("attach unknown: %v", err)
	}
	if got := e.get(h); got.MAC != "68:22:9F:00:01:01" {
		t.Fatalf("MAC changed: %s", got.MAC)
	}
	n := e.ont(t, "NEW1", "68:22:9F:00:01:02", "V2804N")
	if err := e.svc.SwapONU(ctx, h.ID, n.ID, store.EqFaulty, "swap"); err != nil {
		t.Fatal(err)
	}
	if got := e.get(h); got.MAC != "68:22:9F:00:01:02" {
		t.Fatalf("MAC after swap: %s", got.MAC)
	}
	if o := e.eq(old.ID); o.Status != store.EqFaulty || o.AccountID != "" {
		t.Fatalf("old ONU still at the house: %+v", o)
	}
	if o := e.eq(n.ID); o.Status != store.EqInstalled || o.AccountID != h.ID {
		t.Fatalf("new ONU not installed: %+v", o)
	}
	// Install from the register's ONU page is the same swap; an ONU is never installed at a router alone
	n2 := e.ont(t, "NEW2", "68:22:9F:00:01:03", "")
	if err := e.svc.AssignEquipment(ctx, n2.ID, "", e.site, false); err == nil {
		t.Fatal("an ONU installed at a router without a house")
	}
	if err := e.svc.AssignEquipment(ctx, n2.ID, h.ID, "", false); !errors.Is(err, ErrHouseHasONU) {
		t.Fatalf("the house's ONU is never returned without being asked: %v", err)
	}
	if o := e.eq(n.ID); o.Status != store.EqInstalled || o.AccountID != h.ID {
		t.Fatalf("a refused install changed the house's ONU: %+v", o)
	}
	if err := e.svc.AssignONU(ctx, n2.ID, h.ID, store.EqReturned); err != nil {
		t.Fatal(err)
	}
	if got := e.get(h); got.MAC != "68:22:9F:00:01:03" {
		t.Fatalf("install did not make it the house's ONU: %s", got.MAC)
	}
	if o := e.eq(n.ID); o.Status != store.EqReturned || o.AccountID != "" {
		t.Fatalf("the replaced ONU: %+v", o)
	}
	// deleting the house leaves its ONU returned, unlinked
	if err := e.svc.DeleteAccount(ctx, h.ID, h.Code); err != nil {
		t.Fatal(err)
	}
	if o := e.eq(n2.ID); o.Status != store.EqReturned || o.AccountID != "" {
		t.Fatalf("after delete: %+v", o)
	}
}

func TestCorrectingTheRegisterMACCarriesTheHouse(t *testing.T) {
	e := newEnv(t)
	h := e.flat(t, "Flat 1", "68:22:9F:00:02:01")
	o, _ := e.svc.ONTByMAC("68:22:9F:00:02:01")
	if _, err := e.svc.SaveEquipment(EquipmentInput{ID: o.ID, Kind: store.KindONT, Serial: o.Serial, MAC: "68:22:9F:00:02:02", Model: o.Model}); err != nil {
		t.Fatal(err)
	}
	if got := e.get(h); got.MAC != "68:22:9F:00:02:02" {
		t.Fatalf("the house did not follow its ONU: %s", got.MAC)
	}
	var said bool
	e.st.View(func(d *store.Data) {
		for _, ev := range d.Events {
			if ev.AccountID == h.ID && strings.Contains(ev.Msg, "ONT MAC changed") {
				said = true
			}
		}
	})
	if !said {
		t.Fatal("no event for the router change")
	}
	found := false
	for _, r := range e.rt.Table("/ip/dhcp-server/lease") {
		if r["mac-address"] == "68:22:9F:00:02:02" && r["dynamic"] != "true" {
			found = true
		}
	}
	if !found && len(e.svc.PendingTasks()) == 0 {
		t.Fatal("the router was neither updated nor given a task")
	}
	// an installed ONU keeps a MAC, and cannot change kind
	if _, err := e.svc.SaveEquipment(EquipmentInput{ID: o.ID, Kind: store.KindONT, Serial: o.Serial}); err == nil {
		t.Fatal("cleared the MAC of an ONU at a house")
	}
	if _, err := e.svc.SaveEquipment(EquipmentInput{ID: o.ID, Kind: store.KindSwitch, Serial: o.Serial, MAC: "68:22:9F:00:02:02"}); err == nil {
		t.Fatal("an installed ONU became a switch")
	}
	// a MAC another house has is refused, and the house keeps its own
	other := e.flat(t, "Flat 2", "68:22:9F:00:02:09")
	_ = other
	if _, err := e.svc.SaveEquipment(EquipmentInput{ID: o.ID, Kind: store.KindONT, Serial: o.Serial, MAC: "68:22:9F:00:02:09"}); err == nil {
		t.Fatal("took another house's MAC")
	}
	if got := e.get(h); got.MAC != "68:22:9F:00:02:02" {
		t.Fatalf("MAC changed on refusal: %s", got.MAC)
	}
}

func TestRegisterMACIsUnique(t *testing.T) {
	e := newEnv(t)
	e.ont(t, "V26051300488", "68:22:9F:12:7C:87", "V2804N")
	_, err := e.svc.SaveEquipment(EquipmentInput{Kind: store.KindONT, Serial: "OTHER1", MAC: "68-22-9f-12-7c-87"})
	if !errors.Is(err, ErrDuplicateEquipmentMAC) || !strings.Contains(err.Error(), "ONU V26051300488") {
		t.Fatalf("duplicate: %v", err)
	}
	res, err := e.svc.ImportEquipment("serial,mac,model\nIMP1,68:22:9F:12:7C:87,V2804N\nIMP2,68:22:9F:12:7C:90,V2804N\nIMP3,68:22:9F:12:7C:90,V2804N")
	if err != nil {
		t.Fatal(err)
	}
	if res.Added != 1 || len(res.Skipped) != 2 || !strings.Contains(res.Skipped[0], "V26051300488") || !strings.Contains(res.Skipped[1], "IMP2") {
		t.Fatalf("import: %+v", res)
	}
	// not a router's, an OLT's MAC
	e.ownIface("ether5", macRouterPort)
	e.reconcile(t)
	if _, err := e.svc.SaveEquipment(EquipmentInput{Kind: store.KindONT, Serial: "R1", MAC: macRouterPort}); !errors.Is(err, ErrRouterOwnMAC) {
		t.Fatalf("router MAC: %v", err)
	}
	e.olt(t, OLTInput{Name: "Block A OLT", MAC: macOLT, RouterPort: "ether3"})
	if _, err := e.svc.SaveEquipment(EquipmentInput{Kind: store.KindONT, Serial: "O1", MAC: macOLT}); !errors.Is(err, ErrOLTMAC) {
		t.Fatalf("OLT MAC: %v", err)
	}
}

func TestUseReportedMACUpdatesTheRegisterAndTheHouseTogether(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	h := e.flat(t, "Flat 1", "68:22:9F:00:03:01")
	o, _ := e.svc.ONTByMAC("68:22:9F:00:03:01")
	if err := e.svc.UseReportedMAC(ctx, h.ID, "68:22:9F:00:03:02"); err != nil {
		t.Fatal(err)
	}
	if got, eq := e.get(h), e.eq(o.ID); got.MAC != "68:22:9F:00:03:02" || eq.MAC != "68:22:9F:00:03:02" {
		t.Fatalf("house %s, register %s", got.MAC, eq.MAC)
	}
	// a house whose ONU is not in the register: refused, the house alone never changes
	legacy := e.legacyHouse(t, "Flat 9", "68:22:9F:00:03:09")
	if err := e.svc.UseReportedMAC(ctx, legacy.ID, "68:22:9F:00:03:0A"); !errors.Is(err, ErrHouseONUNotInRegister) {
		t.Fatalf("legacy: %v", err)
	}
	if got := e.get(legacy); got.MAC != "68:22:9F:00:03:09" {
		t.Fatalf("legacy house changed alone: %s", got.MAC)
	}
	// another item's MAC is refused
	e.ont(t, "SPARE", "68:22:9F:00:03:03", "")
	if err := e.svc.UseReportedMAC(ctx, h.ID, "68:22:9F:00:03:03"); !errors.Is(err, ErrDuplicateEquipmentMAC) {
		t.Fatalf("taken: %v", err)
	}
}

// legacyHouse is a house made before the register rule: written straight to the store, no ONU in the register.
func (e *env) legacyHouse(t *testing.T, unit, mac string) store.Account {
	t.Helper()
	a := e.flat(t, unit, mac)
	if err := e.st.Update(func(d *store.Data) error {
		for k, x := range d.Equipment {
			if x.AccountID == a.ID {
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
	return a
}

func TestRepairBringsExistingDataUnderTheRegisterRule(t *testing.T) {
	e := newEnv(t)
	// (a) a house whose ONU is in stock in the register
	ha := e.legacyHouse(t, "Flat A", "68:22:9F:00:04:01")
	oa := e.ont(t, "ONU-A", "68:22:9F:00:04:01", "") // SaveEquipment would link it at once: put it back in stock by hand
	e.st.Update(func(d *store.Data) error {
		x := d.Equipment[oa.ID]
		x.AccountID, x.Status, x.SiteID = "", store.EqInStock, ""
		d.Equipment[oa.ID] = x
		return nil
	})
	// (b) a house whose MAC is the ONU installed at another house (written straight to the store)
	hb := e.legacyHouse(t, "Flat B", "68:22:9F:00:04:02")
	hb2 := e.flat(t, "Flat B2", "68:22:9F:00:04:22")
	ob, _ := e.svc.ONTByMAC("68:22:9F:00:04:22")
	e.st.Update(func(d *store.Data) error {
		x := d.Equipment[ob.ID]
		x.MAC = "68:22:9F:00:04:02" // the register says this box (at Flat B2) has Flat B's MAC
		d.Equipment[ob.ID] = x
		a := d.Accounts[hb2.ID]
		a.MAC = "68:22:9F:00:04:02"
		a.MACConflict = true // the migration's flag: two houses on one MAC
		d.Accounts[hb2.ID] = a
		return nil
	})
	// (c) a house whose MAC no register ONU has
	hc := e.legacyHouse(t, "Flat C", "68:22:9F:00:04:03")
	// 10: an ONU "installed" with no house, whose MAC is a house's; and one whose MAC no house has
	hd := e.legacyHouse(t, "Flat D", "68:22:9F:00:04:04")
	od := e.ont(t, "ONU-D", "68:22:9F:00:04:44", "")
	oe := e.ont(t, "ONU-E", "68:22:9F:00:04:05", "")
	gone := e.flat(t, "Flat Z", "68:22:9F:00:04:99") // a house closed since (its id is still known: no FK breaks on Postgres)
	if err := e.svc.DeleteAccount(context.Background(), gone.ID, gone.Code); err != nil {
		t.Fatal(err)
	}
	if err := e.st.Update(func(d *store.Data) error {
		x := d.Equipment[od.ID]
		x.MAC, x.Status, x.AccountID, x.SiteID = "68:22:9F:00:04:04", store.EqInstalled, "", e.site // the owner's V26051300488 row
		d.Equipment[od.ID] = x
		y := d.Equipment[oe.ID]
		y.Status, y.AccountID, y.SiteID = store.EqInstalled, gone.ID, e.site // still "installed" at the closed house
		d.Equipment[oe.ID] = y
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	rep, err := e.svc.RepairHouseONUs()
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Matched) != 1 || len(rep.Relinked) != 1 || len(rep.Restocked) != 1 || len(rep.Missing) != 1 || len(rep.Elsewhere) != 1 {
		t.Fatalf("report: %+v", rep)
	}
	if x := e.eq(oa.ID); x.Status != store.EqInstalled || x.AccountID != ha.ID {
		t.Fatalf("(a) %+v", x)
	}
	var note bool
	e.st.View(func(d *store.Data) {
		for _, ev := range d.EquipmentEvents {
			if ev.EquipmentID == oa.ID && ev.Note == "matched by MAC during repair" {
				note = true
			}
		}
	})
	if !note {
		t.Fatal("(a) no event note")
	}
	if x := e.eq(ob.ID); x.AccountID != hb2.ID || e.get(hb).MAC != "68:22:9F:00:04:02" {
		t.Fatalf("(b) changed: %+v", x)
	}
	if h, bad := e.svc.HouseONUIssueOf(hb.ID); !bad || h.Kind != HouseONUElsewhere || h.ONU.ID != ob.ID {
		t.Fatalf("(b) issue %+v", h)
	}
	if got := e.get(hc); got.MAC != "68:22:9F:00:04:03" || got.Suspended {
		t.Fatalf("(c) the house must keep working: %+v", got)
	}
	if h, bad := e.svc.HouseONUIssueOf(hc.ID); !bad || h.Kind != HouseONUMissing {
		t.Fatalf("(c) issue %+v", h)
	}
	if x := e.eq(od.ID); x.Status != store.EqInstalled || x.AccountID != hd.ID {
		t.Fatalf("installed ONU with no house, linked by MAC: %+v", x)
	}
	if x := e.eq(oe.ID); x.Status != store.EqInStock || x.AccountID != "" {
		t.Fatalf("installed ONU with no house of its MAC: %+v", x)
	}
	if n := len(e.svc.HouseONUIssues(nil)); n != 2 {
		t.Fatalf("issues left for the owner: %d", n)
	}
	// idempotent
	var before int
	e.st.View(func(d *store.Data) { before = len(d.EquipmentEvents) })
	rep2, err := e.svc.RepairHouseONUs()
	if err != nil || rep2.Changed() || len(rep2.Missing) != 1 || len(rep2.Elsewhere) != 1 {
		t.Fatalf("second run: %+v %v", rep2, err)
	}
	e.st.View(func(d *store.Data) {
		if len(d.EquipmentEvents) != before {
			t.Fatal("second run wrote events")
		}
	})
	// the owner clears (c): Add it to the register links it to the house
	if _, err := e.svc.SaveEquipment(EquipmentInput{Kind: store.KindONT, Serial: "ONU-C", MAC: "68:22:9F:00:04:03"}); err != nil {
		t.Fatal(err)
	}
	if _, bad := e.svc.HouseONUIssueOf(hc.ID); bad {
		t.Fatal("(c) still flagged after adding its ONU")
	}
}

func TestInstallHouseONUFromTheToDo(t *testing.T) {
	e := newEnv(t)
	h := e.flat(t, "Flat 1", "68:22:9F:00:05:01")
	o, _ := e.svc.ONTByMAC("68:22:9F:00:05:01")
	if err := e.svc.ReturnEquipment(o.ID, store.EqReturned, "by mistake"); err != nil {
		t.Fatal(err)
	}
	if hi, bad := e.svc.HouseONUIssueOf(h.ID); !bad || hi.Kind != HouseONUNotInstalled {
		t.Fatalf("%+v", hi)
	}
	if err := e.svc.InstallHouseONU(context.Background(), h.ID); err != nil {
		t.Fatal(err)
	}
	if x := e.eq(o.ID); x.Status != store.EqInstalled || x.AccountID != h.ID {
		t.Fatalf("%+v", x)
	}
}

// Item 10: an installed ONU with no OLT recorded is listed with its house when the view is one router (the owner's
// single-router bench: the ONU list said "no house" while the subscriber page listed the ONU).
func TestTreeListsAnUnplacedInstalledONUUnderItsRouter(t *testing.T) {
	e := newEnv(t)
	h := e.flat(t, "Flat 1", "68:22:9F:12:7C:87")
	tr := e.svc.Tree(func(id string) bool { return id == e.site }) // one router in scope, "" not
	found := false
	for _, n := range tr.UnplacedONUs {
		if n.Equip.MAC == "68:22:9F:12:7C:87" {
			found = n.AccountID == h.ID && n.Code == h.Code
		}
	}
	if !found {
		t.Fatalf("unplaced: %+v", tr.UnplacedONUs)
	}
}

// Service continuity: the startup repair never takes an ONU off a live house, never changes a house (MAC, IP, plan,
// time, suspension) and never queues a router task or releases an ONU row (no factory reset); a house it cannot fix
// keeps working through every operation; editing such an ONU's other fields leaves the house's MAC alone.
func TestRepairNeverTouchesAWorkingHouse(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	// A: a house whose installed ONU has another WAN MAC in the register (a MAC typed on the house after install)
	ha := e.legacyHouse(t, "Flat A", "68:22:9F:00:06:01")
	e.pay(t, ha, "1 Day", "")
	oa := e.ont(t, "ONU-A", "68:22:9F:00:06:A1", "")
	// B: the same with no WAN MAC in the register at all
	hb := e.legacyHouse(t, "Flat B", "68:22:9F:00:06:02")
	ob := e.ont(t, "ONU-B", "", "")
	e.st.Update(func(d *store.Data) error {
		for _, p := range []struct{ eq, acct string }{{oa.ID, ha.ID}, {ob.ID, hb.ID}} {
			x := d.Equipment[p.eq]
			x.Status, x.AccountID, x.SiteID = store.EqInstalled, p.acct, e.site
			d.Equipment[p.eq] = x
		}
		return nil
	})
	// C: a house with no register ONU at all
	hc := e.legacyHouse(t, "Flat C", "68:22:9F:00:06:03")
	e.pay(t, hc, "1 Day", "")
	if err := e.svc.SetSuspended(ctx, hc.ID, true); err != nil {
		t.Fatal(err)
	}
	type snap struct {
		accts map[string]store.Account
		tasks map[string]store.Task
		onus  int
	}
	take := func() snap {
		s := snap{accts: map[string]store.Account{}, tasks: map[string]store.Task{}}
		e.st.View(func(d *store.Data) {
			for k, v := range d.Accounts {
				s.accts[k] = v
			}
			for k, v := range d.Tasks {
				s.tasks[k] = v
			}
			s.onus = len(d.ONUs)
		})
		return s
	}
	before := take()
	for run := 0; run < 2; run++ {
		rep, err := e.svc.RepairHouseONUs()
		if err != nil {
			t.Fatal(err)
		}
		if rep.Changed() || len(rep.Restocked) != 0 || len(rep.Mismatch) != 2 || len(rep.Missing) != 1 {
			t.Fatalf("run %d: %+v", run, rep)
		}
		after := take()
		for k, a := range before.accts {
			b := after.accts[k]
			if b.MAC != a.MAC || b.IP != a.IP || b.PackageID != a.PackageID || !b.ExpiresAt.Equal(a.ExpiresAt) || b.Suspended != a.Suspended || b.SiteID != a.SiteID {
				t.Fatalf("run %d: house %s changed: %+v -> %+v", run, a.Code, a, b)
			}
		}
		if len(after.tasks) != len(before.tasks) || after.onus != before.onus {
			t.Fatalf("run %d: router tasks %d -> %d, ONU rows %d -> %d", run, len(before.tasks), len(after.tasks), before.onus, after.onus)
		}
		for k, tk := range before.tasks {
			if after.tasks[k].Rev != tk.Rev {
				t.Fatalf("run %d: task re-queued: %+v", run, after.tasks[k])
			}
		}
	}
	for _, p := range []struct {
		eq   string
		acct store.Account
	}{{oa.ID, ha}, {ob.ID, hb}} {
		if x := e.eq(p.eq); x.Status != store.EqInstalled || x.AccountID != p.acct.ID {
			t.Fatalf("an ONU at a live house was taken off it: %+v", x)
		}
		if h, bad := e.svc.HouseONUIssueOf(p.acct.ID); !bad || h.Kind != HouseONUMismatch || !strings.Contains(h.Text(), "keeps working") {
			t.Fatalf("not flagged: %+v %q", h, h.Text())
		}
	}
	// the mismatched ONU is not offered to another house
	for _, c := range e.svc.ONUStock("") {
		if c.ID == oa.ID || c.ID == ob.ID {
			t.Fatal("an ONU at a house is in the chooser")
		}
	}
	// editing the ONU's notes (its MAC unchanged) never rewrites the house's MAC
	if _, err := e.svc.SaveEquipment(EquipmentInput{ID: oa.ID, Kind: store.KindONT, Serial: "ONU-A", MAC: "68:22:9F:00:06:A1", Notes: "checked"}); err != nil {
		t.Fatal(err)
	}
	if got := e.get(ha); got.MAC != "68:22:9F:00:06:01" {
		t.Fatalf("editing the ONU's notes changed the house MAC: %s", got.MAC)
	}
	// correcting the register to the house's MAC clears the flag and leaves the house as it is
	if _, err := e.svc.SaveEquipment(EquipmentInput{ID: oa.ID, Kind: store.KindONT, Serial: "ONU-A", MAC: "68:22:9F:00:06:01"}); err != nil {
		t.Fatal(err)
	}
	if got := e.get(ha); got.MAC != "68:22:9F:00:06:01" {
		t.Fatalf("house MAC: %s", got.MAC)
	}
	if _, bad := e.svc.HouseONUIssueOf(ha.ID); bad {
		t.Fatal("still flagged after the register was corrected")
	}
	// the house with no register ONU still renews, resumes, changes plan and is deleted like any other
	if err := e.svc.SetSuspended(ctx, hc.ID, false); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.ExtendAccount(ctx, hc.ID, e.pkg("1 Day").ID, "renewed", true); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.ChangePackage(ctx, hc.ID, e.pkg("1 Week").ID, true); err != nil {
		t.Fatal(err)
	}
	if got := e.get(hc); got.MAC != "68:22:9F:00:06:03" || got.Suspended {
		t.Fatalf("house C: %+v", got)
	}
	if err := e.svc.DeleteAccount(ctx, hb.ID, hb.Code); err != nil {
		t.Fatal(err)
	}
	if x := e.eq(ob.ID); x.Status != store.EqReturned || x.AccountID != "" {
		t.Fatalf("delete keeps both sides: %+v", x)
	}
}

// Replace the ONU with the ONU the house already has, while an old record is also "installed" there (data from before
// the register rule): the old record leaves the house and the change is kept (never an ErrNoChange after a change).
func TestSwapToTheHousesOwnONUReturnsAStraySecondONU(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	h := e.flat(t, "Flat 1", "68:22:9F:00:07:01")
	own, _ := e.svc.ONTByMAC("68:22:9F:00:07:01")
	stray := e.ont(t, "STRAY", "68:22:9F:00:07:99", "")
	if err := e.st.Update(func(d *store.Data) error {
		x := d.Equipment[stray.ID]
		x.Status, x.AccountID, x.SiteID = store.EqInstalled, h.ID, e.site
		d.Equipment[stray.ID] = x
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.SwapONU(ctx, h.ID, own.ID, store.EqInStock, "tidy"); err != nil {
		t.Fatal(err)
	}
	e.open(t) // what was saved, not what is in memory
	if x := e.eq(stray.ID); x.Status != store.EqInStock || x.AccountID != "" {
		t.Fatalf("stray record: %+v", x)
	}
	if x := e.eq(own.ID); x.Status != store.EqInstalled || x.AccountID != h.ID {
		t.Fatalf("own ONU: %+v", x)
	}
	if got := e.get(h); got.MAC != "68:22:9F:00:07:01" {
		t.Fatalf("house MAC: %s", got.MAC)
	}
	if err := e.svc.SwapONU(ctx, h.ID, own.ID, store.EqReturned, "again"); err != nil {
		t.Fatalf("nothing to do is not an error: %v", err)
	}
}
