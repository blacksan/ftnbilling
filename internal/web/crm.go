package web

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"ispbill/internal/acs"
	"ispbill/internal/billing"
	"ispbill/internal/store"
)

func (s *Server) crmRoutes(get, post func(string, http.HandlerFunc)) {
	get("/admin/search", s.adminSearch)
	get("/admin/customers", s.adminCustomersGone)
	get("/admin/customers/view", s.adminCustomer)
	post("/admin/customers/save", s.adminCustomerSave)
	post("/admin/customers/link", s.adminCustomerLink)
	post("/admin/customers/moveout", s.adminCustomerMoveOut)
	post("/admin/customers/note", s.adminCustomerNote)
	post("/admin/customers/natid", s.adminCustomerNatID)
	post("/admin/customers/natid/reveal", s.adminCustomerReveal)
	post("/admin/customers/anonymize", s.adminCustomerAnonymize)
	post("/admin/accounts/customer", s.adminAccountCustomer)
	post("/admin/accounts/location", s.adminAccountLocation)
	post("/admin/accounts/note", s.adminAccountNote)
	get("/admin/equipment", s.adminEquipment)
	get("/admin/equipment/view", s.adminEquipmentView)
	post("/admin/equipment/save", s.adminEquipmentSave)
	post("/admin/equipment/import", s.adminEquipmentImport)
	post("/admin/equipment/assign", s.adminEquipmentAssign)
	post("/admin/equipment/return", s.adminEquipmentReturn)
	post("/admin/equipment/note", s.adminEquipmentNote)
	post("/admin/equipment/delete", s.adminEquipmentDelete)
	post("/admin/sites/profile", s.adminSiteProfile)
	// Router contacts were replaced by the apartment's caretaker and landlord.
	post("/admin/sites/contacts/save", s.adminContactGone)
	post("/admin/sites/contacts/delete", s.adminContactGone)
}

// parseDay reads an EAT calendar day (2026-11-17); empty is the zero time.
func parseDay(v string) (time.Time, error) {
	v = strings.TrimSpace(v)
	if v == "" {
		return time.Time{}, nil
	}
	return time.ParseInLocation("2006-01-02", v, billing.EAT)
}

func day(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.In(billing.EAT).Format("2006-01-02")
}

// maskCode shows the first four characters of a voucher code and hides the rest.
func maskCode(c string) string {
	if len(c) <= 4 {
		return strings.Repeat("*", len(c))
	}
	return c[:4] + strings.Repeat("*", len(c)-4)
}

func lastFour(s string) string {
	if s == "" {
		return ""
	}
	return "ID ending " + s
}

// ---- search --------------------------------------------------------------------------

func (s *Server) adminSearch(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	sc := s.scopeOf(r)
	p := s.page(r, "search")
	p.Data["Q"] = q
	if q == "" {
		s.render(w, "admin_search", p)
		return
	}
	res, ok := s.runSearch(w, r, q, sc.Has)
	if !ok {
		return
	}
	if kind, id, ok := res.Single(); ok {
		to := ""
		switch kind {
		case "customer":
			to = "/admin/customers/view?id=" + url.QueryEscape(id)
		case "account":
			to = "/admin/accounts/view?code=" + url.QueryEscape(id)
		case "equipment":
			to = "/admin/equipment/view?id=" + url.QueryEscape(id)
		case "payment":
			to = "/admin/payments?q=" + url.QueryEscape(id)
		case "apartment":
			to = aptURL(id)
		case "building":
			to = "/admin/routers/view?id=" + url.QueryEscape(id)
		}
		http.Redirect(w, r, to, http.StatusSeeOther)
		return
	}
	siteOf := map[string]string{}
	acctOf := map[string]store.Account{}
	s.st.View(func(d *store.Data) {
		for _, a := range d.Accounts {
			acctOf[a.ID] = a
		}
	})
	for _, st := range sc.Sites {
		siteOf[st.ID] = st.Name
	}
	p.Data["R"], p.Data["SiteOf"], p.Data["AcctOf"] = res, siteOf, acctOf
	s.render(w, "admin_search", p)
}

// ---- customers ------------------------------------------------------------------------

// adminCustomersGone: the Contacts list was removed (people are reached from
// their flat on Subscribers); old links land there.
func (s *Server) adminCustomersGone(w http.ResponseWriter, r *http.Request) {
	http.Redirect(w, r, "/admin/accounts", http.StatusSeeOther)
}

func (s *Server) adminCustomer(w http.ResponseWriter, r *http.Request) {
	s.customerPage(w, r, "")
}

func (s *Server) customerPage(w http.ResponseWriter, r *http.Request, revealed string) {
	id := r.URL.Query().Get("id")
	if id == "" {
		id = r.PostFormValue("id")
	}
	prof, ok := s.svc.Customer(r.Context(), id)
	if !ok {
		http.NotFound(w, r)
		return
	}
	p := s.page(r, "accounts")
	sc := s.scopeOf(r)
	var free []store.Account
	siteOf := map[string]string{}
	for _, st := range sc.Sites {
		siteOf[st.ID] = st.Name
	}
	s.st.View(func(d *store.Data) {
		for _, a := range d.AccountList() {
			if sc.Has(a.SiteID) && a.CustomerID != id {
				free = append(free, a)
			}
		}
	})
	p.Data["P"], p.Data["Free"], p.Data["SiteOf"] = prof, free, siteOf
	p.Data["NatID"], p.Data["Revealed"] = s.svc.NationalIDEnabled(), revealed
	p.Data["Anon"] = !prof.Customer.AnonymizedAt.IsZero()
	p.Data["SeeID4"] = p.Role == store.RoleOwner
	p.Data["SiteNames"] = siteOf
	// The page opens with its own title row (name, phone and the actions), so the hero keeps only the h1.
	p.Detail, p.H1a, p.H1b, p.Lead, p.Acts = prof.Customer.Name, "", prof.Customer.Name, "", nil
	p.Label, p.Href, p.Group = "Subscribers", "/admin/accounts", "Customers"
	s.render(w, "admin_customer", p)
}

func (s *Server) adminCustomerSave(w http.ResponseWriter, r *http.Request) {
	in := billing.CustomerInput{ID: r.PostFormValue("id"), Name: r.PostFormValue("name"), Phone: r.PostFormValue("phone"),
		Phone2: r.PostFormValue("phone2"), WhatsApp: r.PostFormValue("whatsapp"), Email: r.PostFormValue("email"),
		Note: r.PostFormValue("notes"), WASamePhone: r.PostFormValue("wa_same") == "1", WAOptOut: r.PostFormValue("wa_optout") == "1"}
	c, err := s.svc.SaveCustomer(in)
	if err != nil {
		to := "/admin/accounts"
		if in.ID != "" {
			to = "/admin/customers/view?id=" + url.QueryEscape(in.ID)
		}
		s.back(w, r, to, "Error: "+err.Error())
		return
	}
	s.back(w, r, "/admin/customers/view?id="+url.QueryEscape(c.ID), "Saved "+c.Name)
}

func (s *Server) adminCustomerLink(w http.ResponseWriter, r *http.Request) {
	cid := r.PostFormValue("id")
	at, err := parseDay(r.PostFormValue("move_in"))
	if err == nil {
		err = s.svc.LinkCustomer(r.PostFormValue("account"), cid, at)
	}
	s.back(w, r, "/admin/customers/view?id="+url.QueryEscape(cid), msgOr(err, "Linked to the house"))
}

func (s *Server) adminCustomerMoveOut(w http.ResponseWriter, r *http.Request) {
	at, err := parseDay(r.PostFormValue("move_out"))
	if err == nil {
		err = s.svc.MoveOut(r.PostFormValue("account"), at)
	}
	to := r.PostFormValue("next")
	if to == "" || !strings.HasPrefix(to, "/admin/") {
		to = "/admin/accounts"
	}
	s.back(w, r, to, msgOr(err, "Moved out. The house is vacant."))
}

func (s *Server) adminCustomerNote(w http.ResponseWriter, r *http.Request) {
	cid := r.PostFormValue("id")
	err := s.svc.AddNote(cid, "", "", "", r.PostFormValue("text"))
	s.back(w, r, "/admin/customers/view?id="+url.QueryEscape(cid), msgOr(err, "Note added"))
}

func (s *Server) adminCustomerNatID(w http.ResponseWriter, r *http.Request) {
	cid := r.PostFormValue("id")
	err := s.svc.SetNationalID(cid, r.PostFormValue("national_id"))
	s.back(w, r, "/admin/customers/view?id="+url.QueryEscape(cid), msgOr(err, "National ID saved (encrypted)"))
}

// adminCustomerReveal shows the ID once, in the response to this POST. The
// reveal is written to the audit log by the service before it is returned.
func (s *Server) adminCustomerReveal(w http.ResponseWriter, r *http.Request) {
	plain, err := s.svc.RevealNationalID(r.PostFormValue("id"))
	if err != nil {
		s.back(w, r, "/admin/customers/view?id="+url.QueryEscape(r.PostFormValue("id")), "Error: "+err.Error())
		return
	}
	q := r.URL.Query()
	q.Set("id", r.PostFormValue("id"))
	r.URL.RawQuery = q.Encode()
	s.customerPage(w, r, plain)
}

func (s *Server) adminCustomerAnonymize(w http.ResponseWriter, r *http.Request) {
	cid := r.PostFormValue("id")
	err := s.svc.AnonymizeCustomer(cid, r.PostFormValue("confirm"))
	s.back(w, r, "/admin/customers/view?id="+url.QueryEscape(cid), msgOr(err, "Customer anonymised. The payment ledger is unchanged."))
}

// adminAccountCustomer links an account to an existing customer, or makes a
// customer from the details typed on the account page and links that.
func (s *Server) adminAccountCustomer(w http.ResponseWriter, r *http.Request) {
	id := r.PostFormValue("id")
	back := s.accountURL(id)
	at, err := parseDay(r.PostFormValue("move_in"))
	if err != nil {
		s.back(w, r, back, "Error: the move-in date must look like 2026-11-17")
		return
	}
	cid := r.PostFormValue("customer")
	if cid == "" {
		c, err := s.svc.SaveCustomer(billing.CustomerInput{Name: r.PostFormValue("name"), Phone: r.PostFormValue("phone"),
			WhatsApp: r.PostFormValue("whatsapp"), WASamePhone: r.PostFormValue("wa_same") == "1"})
		if err != nil {
			s.back(w, r, back, "Error: "+err.Error())
			return
		}
		cid = c.ID
	}
	s.back(w, r, back, msgOr(s.svc.LinkCustomer(id, cid, at), "Customer linked"))
}

func (s *Server) adminAccountLocation(w http.ResponseWriter, r *http.Request) {
	id := r.PostFormValue("id")
	port, _ := strconv.Atoi(strings.TrimSpace(r.PostFormValue("port")))
	err := s.svc.SetLocation(id, r.PostFormValue("floor"), r.PostFormValue("odb"), r.PostFormValue("splitter"), port)
	s.back(w, r, s.accountURL(id), msgOr(err, "Location saved"))
}

func (s *Server) adminAccountNote(w http.ResponseWriter, r *http.Request) {
	id := r.PostFormValue("id")
	a, _ := s.svc.GetAccount(id)
	err := s.svc.AddNote(a.CustomerID, id, a.SiteID, "", r.PostFormValue("text"))
	s.back(w, r, s.accountURL(id), msgOr(err, "Note added"))
}

// accountCards adds the customer, location and equipment cards to the
// account page data.
func (s *Server) accountCards(d map[string]any, a store.Account, sc scope) {
	var cust store.Customer
	var custs []store.Customer
	var eq, stock, splitters []store.Equipment
	var notes []store.Note
	s.st.View(func(dd *store.Data) {
		cust = dd.Customers[a.CustomerID]
		for _, c := range dd.Customers {
			if c.AnonymizedAt.IsZero() {
				custs = append(custs, c)
			}
		}
		for _, e := range dd.Equipment {
			switch {
			case e.AccountID == a.ID:
				eq = append(eq, e)
			case e.Kind == store.KindSplitter && e.SiteID == a.SiteID:
				splitters = append(splitters, e)
			case e.AccountID == "" && e.Status == store.EqInStock && e.Kind != store.KindSplitter && e.Kind != store.KindONT:
				stock = append(stock, e)
			}
		}
		for _, n := range dd.Notes {
			if n.AccountID == a.ID {
				notes = append(notes, n)
			}
		}
	})
	sort.Slice(custs, func(i, j int) bool { return strings.ToLower(custs[i].Name) < strings.ToLower(custs[j].Name) })
	sort.Slice(eq, func(i, j int) bool { return eq[i].Kind < eq[j].Kind })
	sort.Slice(stock, func(i, j int) bool { return stock[i].Kind+stock[i].Serial < stock[j].Kind+stock[j].Serial })
	sort.Slice(notes, func(i, j int) bool { return notes[i].Time.After(notes[j].Time) })
	d["Cust"], d["Custs"], d["Equip"], d["Stock"], d["Splitters"], d["Notes"] = cust, custs, eq, stock, splitters, notes
	// The house's own ONU is shown once: one row with its serial, WAN MAC, model, status and last seen, not again as
	// a separate "house MAC" line. Other equipment stays listed.
	var house store.Equipment
	for _, e := range eq {
		if e.Kind == store.KindONT && e.Status == store.EqInstalled && a.MAC != "" && strings.EqualFold(e.MAC, a.MAC) {
			house = e
		}
	}
	d["HouseONU"], d["OtherEquip"] = house, len(eq) > 0 && !(len(eq) == 1 && house.ID != "")
	if h, bad := s.svc.HouseONUIssueOf(a.ID); bad {
		d["ONUIssue"] = h
	}
	d["Place"] = s.placements(eq)
	d["OLTMACWarn"] = ""
	s.st.View(func(dd *store.Data) {
		if o, ok := dd.OLTByMAC(a.MAC); ok && a.MAC != "" {
			d["OLTMACWarn"] = store.OLTMACWarning(store.OLTMACClash{Account: a, OLT: o})
		}
	})
	if dev, ok := s.svc.AccountDevice(a.ID); ok {
		d["AcctDev"] = dev
	}
	// pppoe: the subscriber's identity is the PPPoE username (= Code) and its liveness comes from the
	// RADIUS session (radacct), not the DHCP lease/MAC. The template then shows that instead.
	if st, ok := s.siteByID(a.SiteID); ok && accessMode(st) == store.AccessPPPoE {
		d["IsPPPoE"] = true
		if sess, err := s.st.PPPoESessions(context.Background()); err == nil {
			if se, ok := sess[a.Code]; ok {
				d["PPPSession"] = se
			}
		}
	}
}

// ---- equipment ------------------------------------------------------------------------

type eqRow struct {
	E    store.Equipment
	A    store.Account
	Site string
}

type eqEvRow struct {
	Ev store.EquipmentEvent
	A  store.Account
}

func (s *Server) adminEquipmentView(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	p := s.page(r, "equipment")
	sc := s.scopeOf(r)
	var e store.Equipment
	var ok bool
	var hist []eqEvRow
	var acct store.Account
	var cust store.Customer
	var accts []store.Account
	aptNames := map[string]string{}
	var ponMax int
	var idc identCell
	s.st.View(func(d *store.Data) {
		for _, a := range d.Apartments {
			aptNames[a.ID] = a.Name
		}
		e, ok = d.Equipment[id]
		if ok && e.Kind == store.KindONT {
			idc = newIdentIndex(d).equipIdent(e, "")
		}
		if o, has := d.Equipment[e.OLTID]; has && e.OLTID != "" {
			ponMax = o.PONPorts
		}
		if !ok {
			return
		}
		acct, _ = d.AnyAccount(e.AccountID)
		cust = d.Customers[acct.CustomerID]
		for _, ev := range d.EquipmentEvents {
			if ev.EquipmentID == id {
				a, _ := d.AnyAccount(ev.AccountID)
				hist = append(hist, eqEvRow{ev, a})
			}
		}
		for _, a := range d.AccountList() {
			if e.SiteID == "" || a.SiteID == e.SiteID || sc.Has(a.SiteID) {
				accts = append(accts, a)
			}
		}
	})
	if !ok {
		http.NotFound(w, r)
		return
	}
	if e.Kind == store.KindOLT {
		http.Redirect(w, r, "/admin/olts/view?id="+url.QueryEscape(e.ID), http.StatusSeeOther)
		return
	}
	p.eqCrumb(eqTabForKind(e.Kind))
	p.Data["BackTab"] = eqTabForKind(e.Kind)
	p.Detail = firstNonEmpty(e.Serial, e.MAC, e.Model, "Item")
	p.Lead = "" // a detail page shows its own description, not the list page's
	sort.Slice(hist, func(i, j int) bool { return hist[i].Ev.Time.After(hist[j].Ev.Time) })
	p.Data["E"], p.Data["Acct"], p.Data["Cust"], p.Data["Hist"], p.Data["Accts"] = e, acct, cust, hist, accts
	p.Data["Ident"] = idc
	p.Data["Kinds"], p.Data["Statuses"] = billing.EquipmentKinds, billing.EquipmentStatuses
	p.Data["Sites"] = sc.Sites
	p.Data["SiteName"] = p.Data["SiteNames"].(map[string]string)[e.SiteID]
	var served []string
	if e.Kind == store.KindONT {
		p.Data["OLTs"] = s.oltChoices(sc)
		pl := s.svc.PlacementOf(e.ID)
		p.Data["Place"] = pl
		served = pl.ApartmentIDs
	}
	if ponMax <= 0 {
		ponMax = 64
	}
	p.Data["PONMax"] = ponMax
	p.Data["AcctGroups"], p.Data["AcctFiltered"] = groupHouses(accts, aptNames, served)
	p.Data["Offer"] = r.URL.Query().Get("offer") == "1"
	s.render(w, "admin_equipment_view", p)
}

func (s *Server) adminEquipmentSave(w http.ResponseWriter, r *http.Request) {
	in := billing.EquipmentInput{ID: r.PostFormValue("id"), Kind: r.PostFormValue("kind"), Serial: r.PostFormValue("serial"),
		MAC: r.PostFormValue("mac"), Model: r.PostFormValue("model"), Firmware: r.PostFormValue("firmware"), GPONSerial: r.PostFormValue("gpon_serial"),
		SiteID: r.PostFormValue("site"), Notes: r.PostFormValue("notes")}
	if _, sent := r.PostForm["tr069_serial"]; sent {
		// The TR-069 serial decides which box is this ONU: only an owner sets it, behind their password, when it changes.
		v := r.PostFormValue("tr069_serial")
		if u, _ := userOf(r); u.Role == store.RoleOwner && s.tr069SerialChanged(in.ID, v) {
			if !s.reauth(w, r, "/admin/equipment/view?id="+url.QueryEscape(in.ID)) {
				return
			}
			in.TR069Serial = &v
		}
	}
	if in.ID == "" && in.SiteID == "" {
		in.SiteID = s.scopeOf(r).ID
	}
	if in.ID == "" && strings.EqualFold(in.Kind, store.KindOLT) { // an OLT has its own form (name, router port, PON ports)
		http.Redirect(w, r, "/admin/olts/new?site="+url.QueryEscape(in.SiteID), http.StatusSeeOther)
		return
	}
	if r.PostFormValue("placement") == "1" { // the ONU form: its OLT and PON port
		in.SetPlacement, in.OLTID = true, r.PostFormValue("olt")
		in.PONPort, _ = strconv.Atoi(strings.TrimSpace(r.PostFormValue("pon_port")))
	}
	e, err := s.svc.SaveEquipment(in)
	if err != nil {
		to := nextOr(r, "/admin/equipment?tab="+eqTabForKind(strings.ToLower(in.Kind)))
		if in.ID != "" {
			to = "/admin/equipment/view?id=" + url.QueryEscape(in.ID)
		}
		s.back(w, r, to, "Error: "+err.Error())
		return
	}
	msg := "Saved"
	switch {
	case in.ID == "" && e.Kind == store.KindONT && e.Status == store.EqInstalled:
		if a, ok := s.svc.GetAccount(e.AccountID); ok {
			msg = "ONU added to the register and installed at house " + houseLabel(a.Unit) + " (" + a.Code + "): its WAN MAC is that house's MAC."
			s.acsAutoLink(a.SiteID)
		}
	case in.ID == "" && e.Kind == store.KindONT && e.Status == store.EqInStock && e.MAC != "":
		msg = "ONU added to the register, in stock. Add a subscriber with this ONU when it is installed."
	}
	if done := r.PostFormValue("done"); in.ID == "" && strings.HasPrefix(done, "/admin/") {
		s.back(w, r, stripMsg(done), msg)
		return
	}
	to := "/admin/equipment/view?id=" + url.QueryEscape(e.ID)
	if in.ID == "" && e.Kind == store.KindONT && e.Status == store.EqInStock && e.MAC != "" {
		to += "&offer=1" // the page offers "Add a subscriber with this ONU"
	}
	s.back(w, r, to, msg)
}

// stripMsg drops a msg parameter from an admin address (a page address sent back by a form).
func stripMsg(to string) string {
	u, err := url.Parse(to)
	if err != nil {
		return to
	}
	q := u.Query()
	q.Del("msg")
	u.RawQuery = q.Encode()
	return u.String()
}

// tr069SerialChanged: does the form's TR-069 serial differ from the stored one (normalised)?
func (s *Server) tr069SerialChanged(id, v string) bool {
	var cur string
	s.st.View(func(d *store.Data) { cur = d.Equipment[id].TR069Serial })
	return store.NormSerial(v) != store.NormSerial(cur)
}

func (s *Server) adminEquipmentImport(w http.ResponseWriter, r *http.Request) {
	res, err := s.svc.ImportEquipment(r.PostFormValue("lines"))
	if err != nil {
		s.back(w, r, nextOr(r, "/admin/equipment?tab=onu"), "Error: "+err.Error())
		return
	}
	msg := "Imported " + strconv.Itoa(res.Added) + " items"
	if len(res.Skipped) > 0 {
		msg += ". Skipped: " + strings.Join(res.Skipped, "; ")
	}
	s.back(w, r, nextOr(r, "/admin/equipment?tab=onu"), msg)
}

func (s *Server) adminEquipmentAssign(w http.ResponseWriter, r *http.Request) {
	id := r.PostFormValue("id")
	to := r.PostFormValue("next")
	if !strings.HasPrefix(to, "/admin/") {
		to = "/admin/equipment/view?id=" + url.QueryEscape(id)
	}
	// Optional Wi-Fi name and password for the house, typed when an ONU is bound to it. Checked before the install so
	// a bad name or password does not leave the box installed without it.
	ssid, pass := strings.TrimSpace(r.PostFormValue("wifi_ssid")), r.PostFormValue("wifi_password")
	wantWiFi := ssid != "" || pass != ""
	if wantWiFi {
		if s.acs == nil {
			s.back(w, r, to, "Error: ONU management is off, so the Wi-Fi name and password cannot be saved. Leave them empty.")
			return
		}
		if m := acs.ValidSSID(ssid); m != "" {
			s.back(w, r, to, "Error: "+m)
			return
		}
		if m := acs.ValidPassphrase(pass); m != "" {
			s.back(w, r, to, "Error: "+m)
			return
		}
	}
	var err error
	if old := r.PostFormValue("old"); old != "" {
		// an ONU given to a house: the form says what the house's current ONU becomes, as Replace the ONU does
		err = s.svc.AssignONU(r.Context(), id, r.PostFormValue("account"), old)
	} else {
		err = s.svc.AssignEquipment(r.Context(), id, r.PostFormValue("account"), r.PostFormValue("site"), r.PostFormValue("use_mac") == "1")
	}
	if err != nil || !wantWiFi {
		s.back(w, r, to, msgOr(err, "Installed"))
		return
	}
	// The Wi-Fi goes to the ONU over TR-069 (the V-SOL profile has wifi-mng-via-non-omci), not by OLT commands.
	if acct := r.PostFormValue("account"); acct == "" {
		s.back(w, r, to, "Installed. The Wi-Fi name and password were not saved: they belong to a house.")
	} else if werr := s.acs.SaveHomeWiFi(s.actorOf(r), realIP(r), acct, ssid, pass); werr != nil {
		s.back(w, r, to, "Installed, but the Wi-Fi was not saved: "+werr.Error())
	} else {
		s.back(w, r, to, "Installed. The Wi-Fi name and password are sent to the ONU when it reports in.")
	}
}

func (s *Server) adminEquipmentReturn(w http.ResponseWriter, r *http.Request) {
	id := r.PostFormValue("id")
	err := s.svc.ReturnEquipment(id, r.PostFormValue("status"), r.PostFormValue("note"))
	to := r.PostFormValue("next")
	if !strings.HasPrefix(to, "/admin/") {
		to = "/admin/equipment/view?id=" + url.QueryEscape(id)
	}
	s.back(w, r, to, msgOr(err, "Updated"))
}

// adminEquipmentDelete purges an item from the register for good (Retire/Return keeps it). Owners only, with their
// password. An ONU is purged from three systems, best effort and each reported: the ACS record first (the box is still
// online), then the OLT (de-authorised by serial; this takes it offline), then the billing record. A system that fails
// is reported and never blocks the billing delete.
func (s *Server) adminEquipmentDelete(w http.ResponseWriter, r *http.Request) {
	id := r.PostFormValue("id")
	back := "/admin/equipment/view?id=" + url.QueryEscape(id)
	u, ok := s.ownerOnly(w, r, back)
	if !ok {
		return
	}
	if !s.reauth(w, r, back) {
		return
	}
	var cur store.Equipment
	var found bool
	s.st.View(func(d *store.Data) { cur, found = d.Equipment[id] })
	if !found {
		s.back(w, r, "/admin/equipment?tab=onu", "Error: "+billing.ErrNotFound.Error())
		return
	}
	if cur.Kind == store.KindOLT {
		s.back(w, r, back, "Error: "+billing.ErrDeleteOLT.Error())
		return
	}
	var acsRes, oltRes string
	if cur.Kind == store.KindONT {
		acsRes = s.purgeACS(r, cur)
		oltRes = s.purgeOLT(r, cur, u.Username)
	}
	e, err := s.svc.DeleteEquipment(id, s.actorOf(r), realIP(r))
	if err != nil {
		s.back(w, r, back, "Error: "+err.Error()+". ACS: "+acsRes+"; OLT: "+oltRes)
		return
	}
	name := strings.TrimSpace(e.Kind + " " + firstNonEmpty(e.Serial, e.MAC))
	msg := "Deleted " + name + ": billing \u2713"
	if e.Kind == store.KindONT {
		msg += ", OLT " + oltRes + ", ACS " + acsRes
	}
	s.back(w, r, "/admin/equipment?tab="+eqTabForKind(e.Kind), msg)
}

// purgeACS removes the ONU's ACS records; it returns the report for the flash.
func (s *Server) purgeACS(r *http.Request, e store.Equipment) string {
	if s.acs == nil {
		return "\u2717 (ONU management is off)"
	}
	if _, err := s.acs.DeleteONU(s.actorOf(r), realIP(r), e.Serial, e.GPONSerial, e.TR069Serial); err != nil {
		return "\u2717 (" + err.Error() + ")"
	}
	return "\u2713"
}

// purgeOLT de-authorises the ONU on its OLT by its GPON serial: the OLT's own authorised list gives the ONU id, which
// is not stored here, so it is never guessed. The removal runs as the OLT's background job; "started" means the OLT
// accepted the plan.
func (s *Server) purgeOLT(r *http.Request, e store.Equipment, by string) string {
	if e.OLTID == "" || e.PONPort <= 0 {
		return "- (not placed on an OLT)"
	}
	manual := " - on the OLT run `interface gpon 0/" + strconv.Itoa(e.PONPort) + "`, `no onu <id>`, `exit`, `write`"
	if s.olt == nil {
		return "\u2717 (OLT management is off;" + manual + ")"
	}
	serial := firstNonEmpty(e.GPONSerial, e.Serial)
	ctx, cancel := s.oltCtx(r)
	defer cancel()
	_, hash, err := s.olt.PlanRemove(ctx, e.OLTID, serial)
	if err != nil {
		if strings.Contains(err.Error(), "not authorised") {
			return "\u2713 (it was not authorised on the OLT)"
		}
		return "\u2717 (" + oltErrText(err) + ";" + manual + ")"
	}
	if err := s.olt.StartRemove(ctx, e.OLTID, serial, hash, by); err != nil {
		return "\u2717 (" + oltErrText(err) + ";" + manual + ")"
	}
	return "\u2713 (removal started on the OLT; it saves in a few minutes)"
}

func (s *Server) adminEquipmentNote(w http.ResponseWriter, r *http.Request) {
	id := r.PostFormValue("id")
	err := s.svc.EquipmentNote(id, r.PostFormValue("text"))
	s.back(w, r, "/admin/equipment/view?id="+url.QueryEscape(id), msgOr(err, "Note added"))
}

// ---- building profile ---------------------------------------------------------------

func (s *Server) adminSiteProfile(w http.ResponseWriter, r *http.Request) {
	id := r.PostFormValue("id")
	to := "/admin/sites/view?id=" + url.QueryEscape(id)
	lat, e1 := parseCoord(r.PostFormValue("lat"))
	lng, e2 := parseCoord(r.PostFormValue("lng"))
	gl, e3 := parseDay(r.PostFormValue("go_live"))
	if e1 != nil || e2 != nil || e3 != nil {
		s.back(w, r, to, "Error: latitude and longitude are numbers like -1.2864, and the go-live date looks like 2026-11-17")
		return
	}
	err := s.svc.SaveSiteProfile(billing.SiteProfileInput{SiteID: id, Address: r.PostFormValue("address"), Lat: lat, Lng: lng, GoLive: gl})
	s.back(w, r, to, msgOr(err, "Router profile saved"))
}

func parseCoord(v string) (float64, error) {
	v = strings.TrimSpace(v)
	if v == "" {
		return 0, nil
	}
	return strconv.ParseFloat(v, 64)
}

// adminContactGone answers the removed router contacts forms with 410 Gone.
func (s *Server) adminContactGone(w http.ResponseWriter, r *http.Request) {
	http.Error(w, "Router contacts were removed. The caretaker and landlord are now part of each apartment: open Apartments.", http.StatusGone)
}

// ---- payment filters -----------------------------------------------------------------

type payFilterForm struct {
	From, To, Method, Status, Q string
}

func (s *Server) payFilter(r *http.Request) (billing.PaymentFilter, payFilterForm) {
	qv := r.URL.Query()
	form := payFilterForm{From: qv.Get("from"), To: qv.Get("to"), Method: qv.Get("method"), Status: qv.Get("status"), Q: strings.TrimSpace(qv.Get("q"))}
	f := billing.PaymentFilter{Site: s.scopeOf(r).Has, Method: form.Method, Status: form.Status, Q: form.Q}
	f.From, _ = parseDay(form.From)
	f.To, _ = parseDay(form.To)
	return f, form
}

func (s *Server) paymentMethods() []string {
	seen := map[string]bool{}
	s.st.View(func(d *store.Data) {
		for _, p := range d.Payments {
			seen[p.Method] = true
		}
	})
	var out []string
	for m := range seen {
		if m != "" {
			out = append(out, m)
		}
	}
	sort.Strings(out)
	return out
}

// ---- settings: backup status -----------------------------------------------------------

// BackupStatus is DATA/backup-status.json, written by the backup tool after
// each dump, restore drill and Drive upload. Every field is optional.
type BackupStatus struct {
	DumpAt     time.Time `json:"dump_at"`
	DumpFile   string    `json:"dump_file"`
	DumpBytes  int64     `json:"dump_bytes"`
	DrillAt    time.Time `json:"drill_at"`
	DrillOK    *bool     `json:"drill_ok"`
	DrillMsg   string    `json:"drill_msg"`
	UploadAt   time.Time `json:"upload_at"`
	UploadOK   *bool     `json:"upload_ok"`
	Error      string    `json:"error"`
	Stale      bool      `json:"-"`
	Present    bool      `json:"-"`
	ReadFailed bool      `json:"-"`
}

func (s *Server) backupStatus() BackupStatus {
	var b BackupStatus
	raw, err := os.ReadFile(filepath.Join(s.cfg.DataDir, "backup-status.json"))
	if err != nil {
		return b
	}
	b.Present = true
	if err := json.Unmarshal(raw, &b); err != nil {
		b = BackupStatus{Present: true, ReadFailed: true}
		return b
	}
	b.Stale = b.DumpAt.IsZero() || s.svc.Now().Sub(b.DumpAt) > 36*time.Hour
	return b
}

// csvPayments writes the filtered ledger.
func (s *Server) writePaymentsCSV(w http.ResponseWriter, rows []store.Payment, names map[string]string) {
	cw := csv.NewWriter(w)
	cw.Write([]string{"key", "paid_at_eat", "recorded_at_eat", "method", "status", "amount_kes", "account_code", "house_number", "router", "package", "payer_phone", "payer_name", "bill_ref", "order_id", "customer", "note"})
	f := func(t time.Time) string {
		if t.IsZero() {
			return ""
		}
		return t.In(billing.EAT).Format("2006-01-02 15:04:05")
	}
	type ctx struct {
		a    store.Account
		pkg  string
		cust string
	}
	look := map[string]ctx{}
	s.st.View(func(d *store.Data) {
		for _, p := range d.Payments {
			a, _ := d.AnyAccount(p.AccountID)
			look[p.Key] = ctx{a, d.Packages[p.PackageID].Name, d.Customers[p.CustomerID].Name}
		}
	})
	for _, p := range rows {
		c := look[p.Key]
		cw.Write([]string{csvSafe(p.Key), f(p.PaidAt), f(p.CreatedAt), p.Method, p.Status, strconv.Itoa(p.AmountKES), c.a.Code,
			csvSafe(c.a.Flat), csvSafe(names[p.SiteID]), csvSafe(c.pkg), csvSafe(p.Phone), csvSafe(p.Name), csvSafe(p.BillRef), p.OrderID, csvSafe(c.cust), csvSafe(p.Note)})
	}
	cw.Flush()
}

// houseGroup is the houses of one apartment, for a grouped picker.
type houseGroup struct {
	Apt   string
	Accts []store.Account
}

// groupHouses groups open houses by apartment (sorted by apartment name, then
// house number). When served is not empty only those apartments are listed and
// the second result is true: the picker then says it is filtered.
func groupHouses(accts []store.Account, names map[string]string, served []string) ([]houseGroup, bool) {
	only := map[string]bool{}
	for _, id := range served {
		only[id] = true
	}
	by := map[string]*houseGroup{}
	var order []string
	for _, a := range accts {
		if len(only) > 0 && !only[a.ApartmentID] {
			continue
		}
		key := a.ApartmentID
		g, ok := by[key]
		if !ok {
			nm := names[key]
			if nm == "" {
				nm = "No apartment"
			}
			g = &houseGroup{Apt: nm}
			by[key] = g
			order = append(order, key)
		}
		g.Accts = append(g.Accts, a)
	}
	out := make([]houseGroup, 0, len(order))
	for _, k := range order {
		g := by[k]
		sort.Slice(g.Accts, func(i, j int) bool { return g.Accts[i].Unit < g.Accts[j].Unit })
		out = append(out, *g)
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Apt) < strings.ToLower(out[j].Apt) })
	return out, len(only) > 0
}
