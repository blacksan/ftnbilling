package web

import (
	"net/http"
	"net/url"
	"sort"
	"strings"

	"ispbill/internal/sites"
	"ispbill/internal/store"
)

func (s *Server) adminRoutes(mux *http.ServeMux) {
	// D8: /admin/routers… is the page address; /admin/sites… keeps working
	// (GET redirects to the new address, POST is served on both).
	get := func(p string, h http.HandlerFunc) {
		if np, ok := routerAdminPath(p); ok {
			mux.Handle("GET "+np, s.admin(h))
			mux.Handle("GET "+p, s.admin(redirectToRouters))
			return
		}
		mux.Handle("GET "+p, s.admin(h))
	}
	post := func(p string, h http.HandlerFunc) {
		mux.Handle("POST "+p, s.admin(h))
		if np, ok := routerAdminPath(p); ok {
			mux.Handle("POST "+np, s.admin(h))
		}
	}
	get("/admin", s.adminDashboard)
	get("/admin/live.json", s.adminLiveJSON)
	get("/admin/map", s.adminMap)
	get("/admin/search.json", s.adminSearchJSON)
	get("/admin/accounts/status.json", s.adminAccountStatus)
	get("/admin/site/select", s.adminSiteSelect)
	post("/admin/accounts/move", s.adminAccountMove)
	s.siteRoutes(get, post)
	s.setupAdminRoutes(get, post)
	s.overviewAliases(get)
	get("/admin/accounts", s.adminAccounts)
	get("/admin/accounts/view", s.adminAccount)
	post("/admin/accounts/create", s.adminAccountCreate)
	post("/admin/accounts/update", s.adminAccountUpdate)
	post("/admin/accounts/mac", s.adminAccountMAC)
	post("/admin/accounts/installonu", s.adminAccountInstallONU)
	post("/admin/accounts/suspend", s.adminAccountSuspend)
	post("/admin/accounts/extend", s.adminAccountExtend)
	post("/admin/accounts/package", s.adminAccountPackage)
	post("/admin/accounts/endplan", s.adminAccountEndPlan)
	post("/admin/accounts/delete", s.adminAccountDelete)
	get("/admin/payments", s.adminPaymentsPage)
	get("/admin/payments.csv", s.adminPaymentsCSV)
	get("/admin/payments/record", s.adminRecordForm)
	post("/admin/payments/record", s.adminRecordPost)
	post("/admin/unmatched/assign", s.adminUnmatchedAssign)
	post("/admin/unmatched/resolve", s.adminUnmatchedResolve)
	post("/admin/orders/markpaid", s.adminMarkPaid)
	get("/admin/packages", s.adminPackages)
	post("/admin/packages/save", s.adminSavePackage)
	post("/admin/packages/delete", s.adminDeletePackage)
	post("/admin/vouchers/generate", s.adminGenVouchers)
	get("/admin/vouchers/print", s.adminPrintVouchers)
	s.securityRoutes(get, post)
	s.settingsRoutes(get, post)
	s.crmRoutes(get, post)
	s.apartmentRoutes(get, post)
	s.networkRoutes(get)
	s.metricsRoutes(get, post)
	s.opsRoutes(get, post)
	s.onuRoutes(get, post)
	s.oltRoutes(get, post)
	s.identRoutes(get)
	s.tr069Routes(get)
	s.navMergeRoutes(get)
}

type adminPage struct {
	Brand, Active, CSRF, Flash string
	Nav                        string       // the sidebar item this page lights up (several pages are tabs of one item)
	User, Role                 string       // who is signed in
	Sites                      []store.Site // live buildings, for the switcher
	Site                       string       // selected building id, "" = all
	SiteName                   string
	AllSites, Multi            bool
	Next                       string // where the switcher returns to
	Now                        string // banner clock, EAT
	Refresh                    int    // seconds between automatic reloads, 0 = none
	HasOps                     bool   // the fleet monitor is running
	OpenAlerts, FailedMsgs     int    // sidebar badges
	FlashBad                   bool
	UnregCount, UnmatchedCount int
	PendingRegs                int // self-registrations waiting for the owner
	NavDevices                 int // the badge of "New devices": online unknown devices plus waiting registrations
	Data                       map[string]any

	// Shell and hero (see nav.go): what the sidebar, breadcrumb and page
	// header show. Pages override Detail, Lead and Acts when they know more.
	Group, Label, Href string
	Detail             string
	H1a, H1b, Lead     string
	Acts               []heroAct
	IsOwner            bool            // the signed-in user is an owner
	CanWrite           bool            // owner or operator: the add and edit buttons show
	Pkgs               []store.Package // enabled plans, for the Add customer form
	Initial            string          // avatar letter
	UserName           string          // the account chip: the user as a name ("Brian")
	Version            string
}

func (s *Server) page(r *http.Request, active string) adminPage {
	p := adminPage{Brand: s.cfg.BrandName, Active: active, Nav: navKey(active), CSRF: csrfOf(r), Flash: r.URL.Query().Get("msg"), Data: map[string]any{}}
	if u, ok := userOf(r); ok {
		p.User, p.Role = u.Username, u.Role
	}
	p.FlashBad = strings.HasPrefix(p.Flash, "Error")
	p.Now = whenEAT(s.svc.Now())
	sc := s.scopeOf(r)
	p.Sites, p.Site, p.AllSites, p.Multi = sc.Sites, sc.ID, sc.All, sc.Multi()
	p.Next = r.URL.RequestURI()
	names := map[string]string{}
	for _, st := range sc.Sites {
		names[st.ID] = st.Name
		if st.ID == sc.ID {
			p.SiteName = st.Name
		}
	}
	p.Data["SiteNames"], p.Data["ShowSite"], p.Data["Scope"] = names, sc.All && sc.Multi(), sc
	p.HasOps = s.hasOps()
	if s.ops.Alerts != nil {
		p.OpenAlerts = s.ops.Alerts.OpenCount(sc.ID)
	}
	if s.ops.Box != nil {
		p.FailedMsgs = s.ops.Box.Counts()["failed"]
	}
	p.UnregCount = s.svc.UnregisteredOnline(sc.Has) // online, unregistered devices only
	p.PendingRegs = s.svc.PendingRegistrationCount(sc.Has)
	p.NavDevices = p.UnregCount + p.PendingRegs
	p.IsOwner = p.Role == store.RoleOwner
	p.CanWrite = p.Role == store.RoleOwner || p.Role == store.RoleOperator
	p.Initial = initialOf(p.User)
	if p.UserName = titleName(p.User); p.UserName == "" {
		p.UserName = p.User
	}
	if p.CanWrite {
		rd := sites.ApplyDefaults(s.cfg, store.Site{Mode: store.SiteModeWG})
		p.Data["RouterDefaults"] = rd
		p.Data["RouterPortsNotice"], p.Data["RouterPasteHint"] = sites.PortsOffNotice(rd), sites.PasteAdminHint(rd)
		p.Data["JoinTTL"] = int(s.cfg.JoinTokenTTL.Minutes())
		p.Data["AptOpts"] = s.apartmentOptions()
		p.Data["ONUStock"] = s.onuStock()
	}
	s.st.View(func(d *store.Data) {
		p.Pkgs = d.ActivePackages(sc.ID)
	})
	sort.SliceStable(p.Pkgs, func(i, j int) bool { return p.Pkgs[i].PriceKES < p.Pkgs[j].PriceKES })
	p.setHero(active, s.svc.Now())
	s.st.View(func(d *store.Data) {
		for _, pay := range d.Payments {
			if pay.Status == store.PayUnmatched && (pay.SiteID == "" || sc.Has(pay.SiteID)) {
				p.UnmatchedCount++
			}
		}
	})
	p.tabsFor(s.hasOps())
	return p
}

// siteFor resolves the building a create form targets: the form's own site
// field, else the selected building. Empty when neither is set.
func (s *Server) siteFor(r *http.Request) string {
	if v := strings.TrimSpace(r.PostFormValue("site")); v != "" {
		return v
	}
	return s.scopeOf(r).ID
}

func (s *Server) back(w http.ResponseWriter, r *http.Request, to, msg string) {
	sep := "?"
	if strings.Contains(to, "?") {
		sep = "&"
	}
	http.Redirect(w, r, to+sep+"msg="+url.QueryEscape(msg), http.StatusSeeOther)
}

func msgOr(err error, ok string) string {
	if err != nil {
		return "Error: " + err.Error()
	}
	return ok
}

func errString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// aptOpt is one apartment in the Add customer form: its routers, so the form
// can pick the router by itself when there is only one.
type aptOpt struct {
	ID, Name string
	Address  string
	Routers  []string
	// RouterNames are the serving routers' names, shown in the picker pop-up.
	RouterNames []string
	// Subscribers counts the accounts living in the apartment.
	Subscribers int
	Only        string // the one router, when there is exactly one
}

func (s *Server) apartmentOptions() []aptOpt {
	var out []aptOpt
	s.st.View(func(d *store.Data) {
		for _, a := range d.ApartmentList() {
			o := aptOpt{ID: a.ID, Name: a.Name, Address: a.Address, Routers: d.ApartmentSiteIDs(a.ID)}
			for _, id := range o.Routers {
				o.RouterNames = append(o.RouterNames, d.Sites[id].Name)
			}
			o.Subscribers = len(d.OpenAccountsOfApartment(a.ID))
			if len(o.Routers) == 1 {
				o.Only = o.Routers[0]
			}
			out = append(out, o)
		}
	})
	return out
}
