package web

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"ispbill/internal/billing"
	"ispbill/internal/metrics"
	"ispbill/internal/routeros"
	"ispbill/internal/store"
)

// ---- accounts ----------------------------------------------------------------

type acctRow struct {
	A         store.Account
	Pkg       store.Package
	State     string
	Router    string
	Apartment string // building name
	Seen      string
	Sync      string
	SyncCls   string
	Online    bool
	New       bool // created in the last 7 days
	Expiring7 bool
}

func (s *Server) adminAccounts(w http.ResponseWriter, r *http.Request) {
	p := s.page(r, "accounts")
	now := s.svc.Now()
	sc := s.scopeOf(r)
	live := map[string]bool{}
	for _, row := range s.liveRows(sc).Rows {
		if row.Kind == "flat" {
			live[row.SiteID+"/"+row.Code] = true
		}
	}
	names := map[string]string{}
	for _, st := range sc.Sites {
		names[st.ID] = st.Name
	}
	tab := r.URL.Query().Get("tab")
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	var all []acctRow
	s.st.View(func(d *store.Data) {
		for _, a := range d.AccountList() {
			if !sc.Has(a.SiteID) {
				continue
			}
			row := acctRow{A: a, Pkg: d.Packages[a.PackageID], State: billing.AccountState(a, now), Router: names[a.SiteID], Apartment: d.Apartments[a.ApartmentID].Name, Online: live[a.SiteID+"/"+a.Code]}
			row.New = now.Sub(a.CreatedAt) < 7*24*time.Hour
			row.Expiring7 = row.State == billing.StateActive && a.ExpiresAt.Sub(now) <= 7*24*time.Hour
			all = append(all, row)
		}
	})
	var atRisk int
	for i := range all {
		rs := s.svc.AccountRouterState(all[i].A.ID)
		switch {
		case rs.PendingTask:
			all[i].Sync, all[i].SyncCls = "pending", "pending"
		case !rs.InSync:
			all[i].Sync, all[i].SyncCls = "drift", "drift"
		default:
			all[i].Sync, all[i].SyncCls = "in sync", "synced"
		}
		switch {
		case all[i].Online:
			all[i].Seen = "online now"
		case !rs.LastSeen.IsZero():
			all[i].Seen = shortAge(now.Sub(rs.LastSeen)) + " ago"
			if all[i].State == billing.StateActive && now.Sub(rs.LastSeen) > 7*24*time.Hour {
				atRisk++
			}
		}
	}
	matches := func(x acctRow) bool {
		return q == "" || store.ContainsFold(x.A.Flat, q) || store.ContainsFold(x.A.Tenant, q) || strings.EqualFold(x.A.Code, q) || store.ContainsFold(x.A.MAC, q) || strings.Contains(x.A.Phone, q)
	}
	// The figures count every subscriber; a chip counts what clicking it shows, so it follows the search.
	cnt := map[string]int{}
	var online, expiring, fresh, active int
	var rows []acctRow
	for _, x := range all {
		found := matches(x)
		if found {
			cnt["all"]++
			cnt[x.State]++
			if x.A.MACConflict {
				cnt["conflict"]++
			}
		}
		if x.State == billing.StateActive {
			active++
		}
		if x.New {
			fresh++
		}
		if x.Online {
			online++
		}
		if x.Expiring7 {
			expiring++
		}
		ok := true
		switch tab {
		case "active", "expired", "suspended":
			ok = x.State == tab
		case "new":
			ok = x.State == billing.StateNew
		case "conflict":
			ok = x.A.MACConflict
		}
		if ok && found {
			rows = append(rows, x)
		}
	}
	if tab == "" {
		tab = "all"
	}
	p.Data["Rows"] = rows
	p.Data["Figs"] = []listFig{
		{K: "All subscribers", V: len(all), S: fmt.Sprintf("%d active", active)},
		{K: "Online", V: online, Href: "/admin/performance?tab=live"},
		{K: "Expiring in 7 days", V: expiring, Href: "/admin/accounts?tab=active", Tone: "warn", AlertAt: 1},
		{K: "New this week", V: fresh},
		{K: "At risk", V: atRisk, S: "unseen 7 days", Tone: "bad", AlertAt: 1},
	}
	const path = "/admin/accounts"
	bar := listBar{Action: path, Keep: []listParam{{"tab", tab}}, ChipsLabel: "Filter by status", Q: q,
		Placeholder: "Search name, house, phone, MAC", Label: "Search subscribers", ClearSearch: listHref(path, listParam{"tab", tab})}
	for _, c := range [][2]string{{"all", "All"}, {"active", "Active"}, {"expired", "Expired"}, {"suspended", "Suspended"}, {"new", "New"}, {"conflict", "MAC conflict"}} {
		bar.Chips = append(bar.Chips, listChip{Label: c[1], Href: listHref(path, listParam{"tab", c[0]}, listParam{"q", q}), N: cnt[c[0]], HasN: true, On: c[0] == tab})
	}
	p.Data["Bar"] = bar
	empty := listEmpty{None: "No subscribers yet"}
	if len(all) > 0 && (q != "" || tab != "all") {
		empty.Clear = path
	}
	if p.CanWrite {
		empty.Add = &heroAct{Label: "Add customer", Modal: "addcustomer"}
	}
	p.Data["Empty"] = empty
	// Deep links: ?onu=<register id> opens Add customer with that ONU chosen. The older ?mac= is mapped to the
	// register: the in-stock ONU with that WAN MAC is chosen; a MAC the register does not know opens Add ONU with it.
	formONU := r.URL.Query().Get("onu")
	if m := strings.TrimSpace(r.URL.Query().Get("mac")); m != "" && formONU == "" {
		e, ok := s.svc.ONTByMAC(m)
		switch {
		case ok && e.Status == store.EqInStock:
			formONU = e.ID
		case !ok:
			if n, err := billing.NormalizeMAC(m); err == nil {
				http.Redirect(w, r, "/admin/equipment?tab=onu&add_mac="+url.QueryEscape(n)+"#add", http.StatusSeeOther)
				return
			}
		}
	}
	p.Data["FormONU"] = formONU
	p.Data["FormFlat"] = r.URL.Query().Get("flat")
	p.Data["FormSite"] = r.URL.Query().Get("site")
	s.render(w, "admin_accounts", p)
}

// customerForm is everything the Add customer form can say.
type customerForm struct {
	SiteID, ApartmentID, Flat, Tenant, Phone, WhatsApp, MAC, PackageID, Notes string
	EquipmentID                                                               string // an ONU of the register
	WASame, Activate                                                          bool
	ConfirmNoAddress                                                          bool // the operator confirmed a device that never asked for an address
}

func customerFormOf(r *http.Request, site string) customerForm {
	f := func(k string) string { return strings.TrimSpace(r.PostFormValue(k)) }
	unit := f("unit")
	if unit == "" {
		unit = f("flat") // the older field name
	}
	return customerForm{SiteID: site, ApartmentID: f("apartment_id"), Flat: unit, Tenant: f("tenant"), Phone: f("phone"), WhatsApp: f("whatsapp"), MAC: f("mac"), EquipmentID: f("equipment_id"),
		PackageID: f("package"), Notes: f("notes"), WASame: r.PostFormValue("wa_same") == "1", Activate: r.PostFormValue("activate") == "1", ConfirmNoAddress: r.PostFormValue("confirm_no_address") == "1"}
}

// createCustomer is the single place the web admin creates a customer account.
// It is billing.CreateCustomer (the call behind POST /accounts): the account,
// its package, optionally the package's time, and one synchronous attempt to
// put the flat on the router. The router state it returns is what the dialog
// shows ("Provisioned", "Queued", or the error).
func (s *Server) createCustomer(ctx context.Context, in customerForm) (store.Account, billing.AccountRouterState, error) {
	if in.ApartmentID == "" {
		return store.Account{}, billing.AccountRouterState{}, errors.New("choose an apartment")
	}
	if in.Activate && in.PackageID == "" {
		return store.Account{}, billing.AccountRouterState{}, errors.New("choose a plan to activate")
	}
	mac := in.MAC
	if n, err := billing.NormalizeMAC(in.MAC); err == nil {
		mac = n
	}
	// billing uses Note for both the account note and the activation note; the
	// customer's note is set on the account afterwards so the two stay apart.
	note := in.Notes
	if in.Activate {
		note = "activated on create"
	}
	a, rs, err := s.svc.CreateCustomer(ctx, billing.AddCustomerInput{ApartmentID: in.ApartmentID, SiteID: in.SiteID, Unit: in.Flat, Flat: in.Flat, Tenant: in.Tenant, Phone: in.Phone, MAC: mac,
		PackageID: in.PackageID, Activate: in.Activate, Note: note, EquipmentID: in.EquipmentID, ConfirmNoAddress: in.ConfirmNoAddress})
	if a.ID != "" {
		if in.Activate && in.Notes != "" {
			_ = s.svc.UpdateAccount(a.ID, a.Flat, a.Tenant, a.Phone, in.Notes)
		}
		if in.WhatsApp != "" || in.WASame {
			if werr := s.svc.SetWhatsApp(a.ID, in.WhatsApp, in.WASame, false); werr != nil && err == nil {
				err = werr // not silent: a WhatsApp number that was refused must be said
			}
		}
		a, _ = s.svc.GetAccount(a.ID)
	}
	if err != nil && a.ID != "" {
		if in.Activate && billing.AccountState(a, s.svc.Now()) != billing.StateActive {
			err = fmt.Errorf("the account was created but could not be activated: %w", err)
		} else {
			err = fmt.Errorf("the account was created, but: %w", err)
		}
	}
	return a, rs, err
}

// routerStateJSON says what the router side of one account looks like:
// state ok (provisioned), wait (queued: router offline or not joined yet),
// work (being applied) or bad (the router refused or failed, with the message).
// done is true once nothing more will change without the operator.
func (s *Server) routerStateJSON(ctx context.Context, a store.Account, rs billing.AccountRouterState) map[string]any {
	out := map[string]any{"in_sync": rs.InSync, "pending_task": rs.PendingTask, "lease_status": rs.LeaseStatus, "last_error": rs.LastError}
	st, _ := s.siteByID(a.SiteID)
	switch {
	case !st.Runnable():
		out["state"], out["done"], out["text"] = "wait", true, "Saved. Queued: the router has not joined yet, it applies when it does"
	case rs.PendingTask && !s.siteOnline(ctx, a.SiteID):
		out["state"], out["done"], out["text"] = "wait", true, "Queued: the router is offline, this applies automatically"
	case rs.PendingTask && rs.LastError != "":
		out["state"], out["done"], out["text"] = "bad", false, "Failed on the router: "+rs.LastError+". The server keeps trying"
	case rs.PendingTask || !rs.InSync:
		out["state"], out["done"], out["text"] = "work", false, "Applying on the router"
	default:
		out["state"], out["done"], out["text"] = "ok", true, "Provisioned on router"
	}
	return out
}

func (s *Server) adminAccountCreate(w http.ResponseWriter, r *http.Request) {
	// The router is the form's own choice; empty means the apartment's only router.
	in := customerFormOf(r, strings.TrimSpace(r.PostFormValue("site")))
	a, rs, err := s.createCustomer(r.Context(), in)
	if wantsJSON(r) {
		if err != nil && a.ID == "" {
			out := map[string]any{"ok": false, "error": err.Error()}
			if errors.Is(err, billing.ErrConfirmNoAddress) {
				out["confirm"] = true // the dialog asks the operator and sends the form again with confirm_no_address=1
			}
			writeJSON(w, http.StatusUnprocessableEntity, out)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), routeros.DefaultTimeout)
		defer cancel()
		out := map[string]any{"ok": true, "id": a.ID, "code": a.Code, "flat": a.Flat, "url": s.accountURL(a.ID), "router": s.routerStateJSON(ctx, a, rs)}
		if err != nil {
			out["warning"] = err.Error()
		}
		writeJSON(w, http.StatusCreated, out)
		return
	}
	if err != nil && a.ID == "" {
		s.back(w, r, "/admin/accounts?onu="+url.QueryEscape(in.EquipmentID)+"&flat="+url.QueryEscape(in.Flat)+"&apartment="+url.QueryEscape(in.ApartmentID), "Error: "+err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), routeros.DefaultTimeout)
	defer cancel()
	msg := "Account created: " + a.Flat + " (" + a.Code + "). " + routerStateText(s.routerStateJSON(ctx, a, rs))
	if err != nil {
		msg += " " + err.Error()
	}
	s.back(w, r, "/admin/accounts/view?code="+a.Code, msg)
}

func routerStateText(m map[string]any) string {
	t, _ := m["text"].(string)
	return t + "."
}

// adminAccountStatus is what the Add customer dialog polls after a create: has
// the router caught up with the new account?
func (s *Server) adminAccountStatus(w http.ResponseWriter, r *http.Request) {
	a, ok := s.svc.GetAccount(r.URL.Query().Get("id"))
	if !ok || !s.scopeOf(r).Has(a.SiteID) {
		http.NotFound(w, r)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), routeros.DefaultTimeout)
	defer cancel()
	writeJSON(w, http.StatusOK, s.routerStateJSON(ctx, a, s.svc.AccountRouterState(a.ID)))
}

func (s *Server) adminAccount(w http.ResponseWriter, r *http.Request) {
	p := s.page(r, "accounts")
	a, ok := s.svc.AccountByCode(r.URL.Query().Get("code"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	var pays []store.Payment
	var pkg store.Package
	pkgMap := map[string]store.Package{}
	var pkgs []store.Package
	s.st.View(func(d *store.Data) {
		for _, pay := range d.PaymentList() {
			if pay.AccountID == a.ID {
				pays = append(pays, pay)
			}
		}
		pkg = d.Packages[a.PackageID]
		for k, v := range d.Packages {
			pkgMap[k] = v
		}
		pkgs = d.EffectivePackages(a.SiteID)
		for _, ep := range pkgs {
			pkgMap[ep.ID] = ep
		}
		if ep, ok := d.EffectivePackage(a.SiteID, a.PackageID); ok {
			pkg = ep
		}
	})
	tab := r.URL.Query().Get("tab")
	if tab != "payments" && tab != "usage" && tab != "events" {
		tab = "overview"
	}
	p.Data["Tab"] = tab
	who := a.Tenant
	if who == "" {
		who = houseLabel(a.Unit)
	}
	if who == "" {
		who = a.Flat
	}
	var aptNm string
	s.st.View(func(d *store.Data) { aptNm = d.Apartments[a.ApartmentID].Name })
	p.Detail, p.H1a, p.H1b = who, "", who
	lead := aptHouse(aptNm, a) + " · account " + a.Code
	if aptNm == "" && houseLabel(a.Unit) == "" {
		lead = "account " + a.Code
	}
	// The page opens with its own title row (name, status, this line and the actions), so the hero keeps only the h1.
	p.Lead, p.Data["Lead"] = "", lead
	p.Acts = nil
	p.Label, p.Href, p.Group = "Subscribers", "/admin/accounts", "Customers"
	var evs []store.Event
	s.st.View(func(d *store.Data) {
		for i := len(d.Events) - 1; i >= 0 && len(evs) < 60; i-- {
			if d.Events[i].AccountID == a.ID {
				evs = append(evs, d.Events[i])
			}
		}
	})
	p.Data["Events"] = evs
	if col := s.mgr.Collector(a.SiteID); col != nil && tab == "usage" {
		fr := col.BuildFlat(a.Code, metrics.PeriodMonth, s.svc.Now())
		if fr.Found {
			p.Data["Usage"] = fr.Row
		}
	}
	p.Data["RS"] = s.svc.AccountRouterState(a.ID)
	p.Data["A"], p.Data["Pkg"], p.Data["State"] = a, pkg, billing.AccountState(a, s.svc.Now())
	p.Data["Payments"], p.Data["PkgMap"], p.Data["Pkgs"] = pays, pkgMap, pkgs
	p.Data["AcctSite"] = p.Data["SiteNames"].(map[string]string)[a.SiteID]
	p.Data["Problem"] = s.svc.AccountProblem(a.ID)
	s.st.View(func(d *store.Data) { p.Data["AptName"] = d.Apartments[a.ApartmentID].Name })
	var others []store.Site
	for _, st := range p.Sites {
		if st.ID != a.SiteID {
			others = append(others, st)
		}
	}
	p.Data["MoveTo"] = others
	s.accountCards(p.Data, a, s.scopeOf(r))
	s.onuCardData(p.Data, a)
	s.render(w, "admin_account", p)
}

func (s *Server) accountURL(id string) string {
	if a, ok := s.svc.GetAccount(id); ok {
		return "/admin/accounts/view?code=" + a.Code
	}
	return "/admin/accounts"
}

func (s *Server) adminAccountMove(w http.ResponseWriter, r *http.Request) {
	id := r.PostFormValue("id")
	to := r.PostFormValue("to")
	a, _ := s.svc.GetAccount(id)
	if strings.ToUpper(strings.TrimSpace(r.PostFormValue("confirm"))) != a.Code {
		s.back(w, r, s.accountURL(id), "Error: type the account code to confirm the move")
		return
	}
	if err := s.svc.MoveAccount(r.Context(), id, to); err != nil {
		s.back(w, r, s.accountURL(id), "Error: "+err.Error())
		return
	}
	s.back(w, r, s.accountURL(id), "Moved. Its ONU MAC must now be on the new router's network. Payments already made stay with the old router in the ledger.")
}

func (s *Server) adminAccountUpdate(w http.ResponseWriter, r *http.Request) {
	id := r.PostFormValue("id")
	// The house number is changed only by the apartment move form. An old form that still posts "flat" is ignored.
	cur, ok := s.svc.GetAccount(id)
	var err error
	if !ok {
		err = billing.ErrNotFound
	} else {
		unit := cur.Unit
		if unit == "" {
			unit = cur.Flat
		}
		err = s.svc.UpdateAccount(id, unit, r.PostFormValue("tenant"), r.PostFormValue("phone"), r.PostFormValue("notes"))
	}
	if err == nil {
		err = s.svc.SetWhatsApp(id, r.PostFormValue("whatsapp"), r.PostFormValue("wa_same") == "1", r.PostFormValue("wa_optout") == "1")
	}
	s.back(w, r, s.accountURL(id), msgOr(err, "Details saved"))
}

// adminAccountMAC was "enter the new ONU's MAC by hand". A house's device now changes only by Replace the ONU with
// an ONU of the register; an old form that still posts a typed MAC gets the rule in words.
func (s *Server) adminAccountMAC(w http.ResponseWriter, r *http.Request) {
	s.back(w, r, s.accountURL(r.PostFormValue("id")), "Error: "+billing.ErrChooseONU.Error())
}

// adminAccountInstallONU is the to-do "Install it at this house": the register ONU whose WAN MAC is the house's MAC
// (in stock, returned or faulty) is installed at the house.
func (s *Server) adminAccountInstallONU(w http.ResponseWriter, r *http.Request) {
	id := r.PostFormValue("id")
	err := s.svc.InstallHouseONU(r.Context(), id)
	if err == nil {
		if a, ok := s.svc.GetAccount(id); ok {
			s.acsAutoLink(a.SiteID)
		}
	}
	s.back(w, r, s.accountURL(id), msgOr(err, "The ONU is installed at this house in the register."))
}

func (s *Server) adminAccountSuspend(w http.ResponseWriter, r *http.Request) {
	id := r.PostFormValue("id")
	on := r.PostFormValue("suspend") == "1"
	err := s.svc.SetSuspended(r.Context(), id, on)
	msg := "Account unsuspended"
	if on {
		msg = "Account suspended"
	}
	s.back(w, r, s.accountURL(id), msgOr(err, msg))
}

func (s *Server) adminAccountExtend(w http.ResponseWriter, r *http.Request) {
	id := r.PostFormValue("id")
	err := s.svc.ExtendAccount(r.Context(), id, r.PostFormValue("package"), r.PostFormValue("note"), r.PostFormValue("force") == "1")
	s.back(w, r, s.accountURL(id), msgOr(err, "Plan added (free grant, logged in the payments list)"))
}

func (s *Server) adminAccountPackage(w http.ResponseWriter, r *http.Request) {
	id := r.PostFormValue("id")
	keep := r.PostFormValue("mode") != "fresh"
	err := s.svc.ChangePackage(r.Context(), id, r.PostFormValue("package"), keep)
	msg := "Plan changed; expiry kept. The session restarts at the new speed."
	if !keep {
		msg = "Plan changed and started fresh from now. The session restarts at the new speed."
	}
	s.back(w, r, s.accountURL(id), msgOr(err, msg))
}

func (s *Server) adminAccountEndPlan(w http.ResponseWriter, r *http.Request) {
	id := r.PostFormValue("id")
	s.back(w, r, s.accountURL(id), msgOr(s.svc.EndPlan(r.Context(), id), "Plan ended. The house is offline until it buys again."))
}

func (s *Server) adminAccountDelete(w http.ResponseWriter, r *http.Request) {
	id := r.PostFormValue("id")
	a, _ := s.svc.GetAccount(id)
	if err := s.svc.DeleteAccount(r.Context(), id, strings.ToUpper(strings.TrimSpace(r.PostFormValue("confirm")))); err != nil {
		s.back(w, r, s.accountURL(id), "Error: "+err.Error())
		return
	}
	s.back(w, r, "/admin/accounts", "Account deleted: "+a.Flat+" ("+a.Code+"). Its payments stay in the ledger.")
}
