package web

import (
	"context"
	"errors"
	"net/http"
	"sort"
	"strings"
	"time"

	"ispbill/internal/billing"
	"ispbill/internal/oui"
	"ispbill/internal/store"
)

type apiPkg struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	SpeedMbps int    `json:"speed_mbps"`
	PriceKES  int    `json:"price_kes"`
}

type apiRouterState struct {
	InSync            bool   `json:"in_sync"`
	SuspendedOnRouter bool   `json:"suspended_on_router"`
	LeaseStatus       string `json:"lease_status"`
	LastSeen          any    `json:"last_seen"`
	Port              string `json:"port"` // the router port the ONT's MAC sits on (bridge host table); "" = not known
	PendingTask       bool   `json:"pending_task"`
	LastError         string `json:"last_error"`
	// pppoe additions (additive; ipoe accounts report access_mode "ipoe" and leave ppp_* empty, so older
	// app builds that ignore unknown keys are unaffected). For access_mode=pppoe the identity is the
	// PPPoE username (= Code) and liveness is the live RADIUS session (radacct), not the DHCP lease/MAC.
	AccessMode  string `json:"access_mode"`
	PPPUsername string `json:"ppp_username"`
	PPPOnline   bool   `json:"ppp_online"`
	PPPLastSeen any    `json:"ppp_last_seen"`
	PPPFramedIP string `json:"ppp_framed_ip"`
}

type apiAptRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type apiAccount struct {
	ID          string         `json:"id"`
	Code        string         `json:"code"`
	SiteID      string         `json:"site_id"`
	SiteName    string         `json:"site_name"`
	Apartment   *apiAptRef     `json:"apartment"` // null for an account made before apartments and never assigned
	Unit        string         `json:"unit"`
	Problem     string         `json:"problem"` // why it is not provisioned, in words ("" = none)
	Flat        string         `json:"flat"`
	Floor       string         `json:"floor"`
	MAC         string         `json:"mac"`
	MACConflict bool           `json:"mac_conflict"`
	MACVendor   string         `json:"mac_vendor"` // the maker of the MAC, from the compiled-in OUI tables ("" = unknown)
	IP          string         `json:"ip"`
	Tenant      string         `json:"tenant"`
	Phone       string         `json:"phone"`
	WhatsApp    string         `json:"whatsapp"`
	WASamePhone bool           `json:"wa_same_phone"` // the WhatsApp number is the phone number (and follows it)
	Notes       string         `json:"notes"`
	State       string         `json:"state"`
	Suspended   bool           `json:"suspended"`
	Package     *apiPkg        `json:"package"`
	ExpiresAt   any            `json:"expires_at"`
	Router      apiRouterState `json:"router"`
	CustomerID  string         `json:"customer_id"`
	CreatedAt   string         `json:"created_at"`
}

func leaseStatus(v string) string {
	switch v {
	case "bound", "waiting", "none":
		return v
	}
	return "none"
}

// accountsJSON builds the API shape of accounts. It takes one read of the
// store, then asks the billing service for each router state (which reads
// again, so it must not run inside the first read).
func (s *Server) accountsJSON(accts []store.Account) []apiAccount {
	now := s.svc.Now()
	siteNames := map[string]string{}
	pkgs := map[string]*apiPkg{}
	aptRefs := map[string]*apiAptRef{}
	pppSites := map[string]bool{}
	s.st.View(func(d *store.Data) {
		for _, a := range accts {
			if apt, ok := d.Apartments[a.ApartmentID]; ok {
				aptRefs[a.ApartmentID] = &apiAptRef{apt.ID, apt.Name}
			}
			if _, ok := siteNames[a.SiteID]; !ok {
				siteNames[a.SiteID] = d.Sites[a.SiteID].Name
			}
			if accessMode(d.Sites[a.SiteID]) == store.AccessPPPoE {
				pppSites[a.SiteID] = true
			}
			if a.PackageID != "" {
				if p, ok := d.EffectivePackage(a.SiteID, a.PackageID); ok {
					pkgs[a.SiteID+"|"+a.PackageID] = &apiPkg{p.ID, p.Name, p.SpeedMbps, p.PriceKES}
				}
			}
		}
	})
	var sess map[string]store.PPPoESession
	if len(pppSites) > 0 {
		sess, _ = s.st.PPPoESessions(context.Background())
	}
	out := make([]apiAccount, 0, len(accts))
	for _, a := range accts {
		rs := s.svc.AccountRouterState(a.ID)
		router := apiRouterState{InSync: rs.InSync, SuspendedOnRouter: rs.SuspendedOnRouter, LeaseStatus: leaseStatus(rs.LeaseStatus),
			LastSeen: tp(rs.LastSeen), Port: rs.Port, PendingTask: rs.PendingTask, LastError: rs.LastError, AccessMode: store.AccessIPoE}
		if pppSites[a.SiteID] {
			router.AccessMode, router.PPPUsername = store.AccessPPPoE, a.Code
			if se, ok := sess[a.Code]; ok {
				router.PPPOnline, router.PPPFramedIP, router.PPPLastSeen = se.Online, se.FramedIP, tp(se.LastSeen)
			}
		}
		out = append(out, apiAccount{
			ID: a.ID, Code: a.Code, SiteID: a.SiteID, SiteName: siteNames[a.SiteID], Flat: a.Flat, Floor: a.Floor,
			Apartment: aptRefs[a.ApartmentID], Unit: a.Unit, Problem: s.svc.AccountProblem(a.ID),
			MAC: a.MAC, MACConflict: a.MACConflict, MACVendor: oui.Vendor(a.MAC), IP: a.IP, Tenant: a.Tenant, Phone: a.Phone, WhatsApp: a.WhatsApp, WASamePhone: a.WASamePhone, Notes: a.Notes,
			State: billing.AccountState(a, now), Suspended: a.Suspended, Package: pkgs[a.SiteID+"|"+a.PackageID], ExpiresAt: tp(a.ExpiresAt),
			Router:     router,
			CustomerID: a.CustomerID, CreatedAt: a.CreatedAt.UTC().Format(time.RFC3339),
		})
	}
	return out
}

func (s *Server) oneAccountJSON(id string) (apiAccount, bool) {
	a, ok := s.svc.GetAccount(id)
	if !ok {
		return apiAccount{}, false
	}
	return s.accountsJSON([]store.Account{a})[0], true
}

func hexOnlyLower(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if r >= '0' && r <= '9' || r >= 'a' && r <= 'f' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func (s *Server) apartmentExists(id string) bool {
	ok := false
	s.st.View(func(d *store.Data) { _, ok = d.Apartments[id] })
	return ok
}

func (s *Server) siteExists(id string) bool {
	ok := false
	s.st.View(func(d *store.Data) { st, f := d.Sites[id]; ok = f && !st.Removed })
	return ok
}

// apiAccounts lists accounts: ?site=&state=&q=&cursor=&limit=.
func (s *Server) apiAccounts(w http.ResponseWriter, r *http.Request, c *apiCtx) {
	pg, ok := parsePage(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	site, state, text := q.Get("site"), q.Get("state"), strings.ToLower(strings.TrimSpace(q.Get("q")))
	apartment := q.Get("apartment")
	switch state {
	case "", "active", "expired", "suspended", "new", "mac_conflict":
	default:
		validationErr(w, map[string]string{"state": "must be active, expired, suspended, new or mac_conflict"})
		return
	}
	hexq := hexOnlyLower(text)
	now := s.svc.Now()
	var list []store.Account
	s.st.View(func(d *store.Data) {
		for _, a := range d.AccountList() {
			if site != "" && a.SiteID != site {
				continue
			}
			if apartment != "" && a.ApartmentID != apartment {
				continue
			}
			switch state {
			case "":
			case "mac_conflict":
				if !a.MACConflict {
					continue
				}
			default:
				if billing.AccountState(a, now) != state {
					continue
				}
			}
			if text != "" {
				hit := strings.Contains(strings.ToLower(a.Unit), text) || strings.Contains(strings.ToLower(d.Apartments[a.ApartmentID].Name), text) || strings.Contains(strings.ToLower(a.Code), text) ||
					strings.Contains(strings.ToLower(a.Tenant), text) || strings.Contains(strings.ToLower(a.Phone), text)
				if !hit && len(hexq) >= 4 && strings.Contains(hexOnlyLower(a.MAC), hexq) {
					hit = true
				}
				if !hit {
					continue
				}
			}
			list = append(list, a)
		}
	})
	rows, next := slicePage(list, pg)
	writeJSON(w, http.StatusOK, map[string]any{"items": s.accountsJSON(rows), "next_cursor": next})
}

type apiCustomer struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Phone string `json:"phone"`
	Email string `json:"email"`
}

// apiAcctDevice is the account's bound MAC as the "Devices on this account" card shows it.
type apiAcctDevice struct {
	MAC      string `json:"mac"`
	Vendor   string `json:"vendor"`
	Online   bool   `json:"online"`
	LastSeen any    `json:"last_seen"`
	Port     string `json:"port"`
}

// apiEquipItem is one item of the equipment register installed at the account's house.
type apiEquipItem struct {
	ID     string `json:"id"`
	Kind   string `json:"kind"`
	Serial string `json:"serial"`
	MAC    string `json:"mac"`
	Model  string `json:"model"`
	Status string `json:"status"`
}

type apiEvent struct {
	Time  string `json:"time"`
	Msg   string `json:"msg"`
	Actor string `json:"actor"`
}

func (s *Server) apiAccount(w http.ResponseWriter, r *http.Request, c *apiCtx) {
	id := r.PathValue("id")
	a, ok := s.svc.GetAccount(id)
	if !ok {
		apiErr(w, http.StatusNotFound, codeNotFound, "No such account.", nil)
		return
	}
	base := s.accountsJSON([]store.Account{a})[0]
	// Always an object: with no customer record linked, the id is empty and
	// the name and phone are the account's tenant and phone.
	cust := &apiCustomer{"", a.Tenant, a.Phone, ""}
	s.st.View(func(d *store.Data) {
		if cu, ok := d.Customers[a.CustomerID]; ok && a.CustomerID != "" {
			cust = &apiCustomer{cu.ID, cu.Name, cu.Phone, cu.Email}
		}
	})
	pays, _ := s.svc.FilterPayments(billing.PaymentFilter{AccountID: id})
	if len(pays) > 20 {
		pays = pays[:20]
	}
	events := []apiEvent{}
	if evs, err := s.st.Events(r.Context(), store.EventQuery{AccountID: id, Limit: 20}); err == nil {
		for _, e := range evs {
			events = append(events, apiEvent{e.Time.UTC().Format(time.RFC3339), e.Msg, e.Actor})
		}
	}
	var dev *apiAcctDevice
	if ad, ok := s.svc.AccountDevice(id); ok {
		dev = &apiAcctDevice{ad.MAC, ad.Vendor, ad.Online, tp(ad.LastSeen), ad.Port}
	}
	equip := []apiEquipItem{}
	s.st.View(func(d *store.Data) {
		for _, e := range d.Equipment {
			if e.AccountID == id {
				equip = append(equip, apiEquipItem{e.ID, e.Kind, e.Serial, e.MAC, e.Model, e.Status})
			}
		}
	})
	sort.Slice(equip, func(i, j int) bool { return equip[i].Kind+equip[i].Serial < equip[j].Kind+equip[j].Serial })
	var monthBytes float64
	if col := s.mgr.Collector(a.SiteID); col != nil {
		fr := col.BuildFlat(a.Code, "month", s.svc.Now())
		monthBytes = (fr.Row.DownGB + fr.Row.UpGB) * 1e9
	}
	writeJSON(w, http.StatusOK, struct {
		apiAccount
		Customer *apiCustomer   `json:"customer"`
		Payments []apiPayment   `json:"payments"`
		Events   []apiEvent     `json:"events"`
		Usage    map[string]any `json:"usage"`
		Device   *apiAcctDevice `json:"device"`
		Equip    []apiEquipItem `json:"equipment"`
	}{base, cust, s.paymentsJSON(pays), events, map[string]any{"month_bytes": int64(monthBytes)}, dev, equip})
}

// ---- writes ------------------------------------------------------------------------------

func (s *Server) accountOr404(w http.ResponseWriter, id string) (store.Account, bool) {
	a, ok := s.svc.GetAccount(id)
	if !ok {
		apiErr(w, http.StatusNotFound, codeNotFound, "No such account.", nil)
	}
	return a, ok
}

func (s *Server) respondAccount(w http.ResponseWriter, status int, id string) {
	if a, ok := s.oneAccountJSON(id); ok {
		writeJSON(w, status, a)
		return
	}
	apiErr(w, http.StatusNotFound, codeNotFound, "No such account.", nil)
}

func (s *Server) apiAccountCreate(w http.ResponseWriter, r *http.Request, c *apiCtx) {
	var req struct {
		ApartmentID string `json:"apartment_id"`
		SiteID      string `json:"site_id"` // the router; optional when the apartment has one
		Unit        string `json:"unit"`
		Flat        string `json:"flat"` // older name of unit
		MAC         string `json:"mac"`
		Tenant      string `json:"tenant"`
		Phone       string `json:"phone"`
		Notes       string `json:"notes"`
		// Extended body (v4): one form for the whole customer.
		PackageID   string `json:"package_id"`
		EquipmentID string `json:"equipment_id"` // an in-stock ONU of the register: its WAN MAC becomes the house MAC (mac may be empty)
		Activate    bool   `json:"activate"`
		Note        string `json:"note"`
		// ConfirmNoAddress: yes, this device that never asked for an address is the customer's ONU.
		ConfirmNoAddress bool `json:"confirm_no_address"`
	}
	if !decode(w, r, &req, false) {
		return
	}
	fields := map[string]string{}
	if req.Activate && req.PackageID == "" {
		fields["package_id"] = "choose a package to activate"
	}
	if strings.TrimSpace(req.ApartmentID) == "" {
		fields["apartment_id"] = "choose an apartment"
	} else if !s.apartmentExists(req.ApartmentID) {
		fields["apartment_id"] = "no such apartment"
	}
	if req.SiteID != "" && !s.siteExists(req.SiteID) {
		fields["site_id"] = "no such router"
	}
	if strings.TrimSpace(req.Unit) == "" {
		req.Unit = req.Flat
	}
	if strings.TrimSpace(req.Unit) == "" {
		fields["unit"] = "a house number is required, e.g. B4"
	}
	// The house's device is an ONU chosen from the register (equipment_id). A mac sent alone is refused; one sent
	// with the ONU must be its WAN MAC (older apps send both).
	if strings.TrimSpace(req.EquipmentID) == "" {
		onuRequiredErr(w, billing.ErrChooseONU.Error())
		return
	}
	mac, merr := billing.NormalizeMAC(req.MAC)
	if strings.TrimSpace(req.MAC) == "" {
		merr, mac = nil, "" // the ONU's own WAN MAC is used
	}
	if merr != nil {
		fields["mac"] = "must be 12 hex digits, like AA:BB:CC:DD:EE:FF"
	}
	if len(fields) > 0 {
		validationErr(w, fields)
		return
	}
	note := req.Note
	if note == "" {
		note = req.Notes
	}
	a, _, err := s.svc.CreateCustomer(r.Context(), billing.AddCustomerInput{ApartmentID: req.ApartmentID, SiteID: req.SiteID, Unit: req.Unit, MAC: mac, Tenant: req.Tenant, Phone: req.Phone,
		PackageID: req.PackageID, Activate: req.Activate, Note: note, EquipmentID: req.EquipmentID, ConfirmNoAddress: req.ConfirmNoAddress})
	if err != nil {
		s.billingErr(w, err, mac)
		return
	}
	c.audit(s, "account "+a.Code+" ("+a.Unit+") created")
	s.respondAccount(w, http.StatusCreated, a.ID)
}

func (s *Server) apiAccountPatch(w http.ResponseWriter, r *http.Request, c *apiCtx) {
	a, ok := s.accountOr404(w, r.PathValue("id"))
	if !ok {
		return
	}
	var req struct {
		Flat        *string `json:"flat"`
		Unit        *string `json:"unit"`
		ApartmentID *string `json:"apartment_id"` // a different apartment (or site_id) moves the customer
		SiteID      *string `json:"site_id"`
		Tenant      *string `json:"tenant"`
		Phone       *string `json:"phone"`
		Notes       *string `json:"notes"`
		WhatsApp    *string `json:"whatsapp"`
		WASamePhone *bool   `json:"wa_same_phone"` // true wins over a "whatsapp" sent with it (WhatsApp becomes the phone); a "whatsapp" alone clears it
	}
	if !decode(w, r, &req, false) {
		return
	}
	if req.Unit == nil {
		req.Unit = req.Flat
	}
	flat, tenant, phone, notes := a.Unit, a.Tenant, a.Phone, a.Notes
	if flat == "" {
		flat = a.Flat
	}
	if req.Unit != nil {
		flat = *req.Unit
	}
	if req.Tenant != nil {
		tenant = *req.Tenant
	}
	if req.Phone != nil {
		phone = *req.Phone
	}
	if req.Notes != nil {
		notes = *req.Notes
	}
	if strings.TrimSpace(flat) == "" {
		validationErr(w, map[string]string{"unit": "a house number is required, e.g. B4"})
		return
	}
	// Everything that can be refused for its own form is checked BEFORE a move is committed: a request that
	// answers an error must not have moved the customer.
	if err := s.svc.ValidateAccountEdit(flat, phone); err != nil {
		s.billingErr(w, err, "")
		return
	}
	// Moving first: the unit may change with it, and it is the call that can be refused.
	moveApt, moveSite := "", ""
	if req.ApartmentID != nil {
		moveApt = *req.ApartmentID
	}
	if req.SiteID != nil {
		moveSite = *req.SiteID
	}
	if (moveApt != "" && moveApt != a.ApartmentID) || (moveSite != "" && moveSite != a.SiteID) {
		in := billing.MoveInput{AccountID: a.ID, ApartmentID: moveApt, SiteID: moveSite}
		if req.Unit != nil {
			in.Unit = *req.Unit
		}
		if _, err := s.svc.MoveToApartment(r.Context(), in); err != nil && !errors.Is(err, store.ErrNoChange) {
			s.billingErr(w, err, "")
			return
		}
		a, _ = s.svc.GetAccount(a.ID)
		c.audit(s, "account "+a.Code+" moved to apartment "+a.ApartmentID)
		if req.Unit == nil {
			flat = a.Unit // the move may have settled the unit itself
			if flat == "" {
				flat = a.Flat
			}
		}
	}
	if err := s.svc.UpdateAccount(a.ID, flat, tenant, phone, notes); err != nil {
		s.billingErr(w, err, "")
		return
	}
	if req.WhatsApp != nil || req.WASamePhone != nil {
		cur, _ := s.svc.GetAccount(a.ID)
		wa, same := cur.WhatsApp, cur.WASamePhone
		if req.WhatsApp != nil {
			wa = *req.WhatsApp
			if req.WASamePhone == nil {
				same = false // a number typed on its own means "not the same as the phone"
			}
		}
		if req.WASamePhone != nil {
			// Like the web form's ticked box, an explicit wa_same_phone=true wins over a number sent with it:
			// WhatsApp is then set to the phone (a number sent with it is ignored).
			same = *req.WASamePhone
		}
		if err := s.svc.SetWhatsApp(a.ID, wa, same, cur.WAOptOut); err != nil {
			s.billingErr(w, err, "")
			return
		}
	}
	c.audit(s, "account "+a.Code+" edited")
	s.respondAccount(w, http.StatusOK, a.ID)
}

// apiAccountMAC is the old "change the house MAC" call. A typed MAC is no longer accepted: the house gets another
// ONU from the register (equipment_id, the same as POST /accounts/{id}/onu/swap with old "returned").
func (s *Server) apiAccountMAC(w http.ResponseWriter, r *http.Request, c *apiCtx) {
	a, ok := s.accountOr404(w, r.PathValue("id"))
	if !ok {
		return
	}
	var req struct {
		MAC         string `json:"mac"`
		EquipmentID string `json:"equipment_id"`
	}
	if !decode(w, r, &req, false) {
		return
	}
	if strings.TrimSpace(req.EquipmentID) == "" {
		onuRequiredErr(w, billing.ErrChooseONU.Error())
		return
	}
	var e store.Equipment
	s.st.View(func(d *store.Data) { e = d.Equipment[req.EquipmentID] })
	if strings.TrimSpace(req.MAC) != "" {
		if m, err := billing.NormalizeMAC(req.MAC); err != nil || !strings.EqualFold(m, e.MAC) {
			onuRequiredErr(w, "The MAC sent is not the WAN MAC of the chosen ONU: choose the ONU only.")
			return
		}
	}
	if err := s.svc.SwapONU(r.Context(), a.ID, req.EquipmentID, store.EqReturned, "replaced from the app"); err != nil && !errors.Is(err, store.ErrNoChange) {
		s.billingErr(w, err, e.MAC)
		return
	}
	s.acsAutoLink(a.SiteID)
	c.audit(s, "account "+a.Code+" ONU replaced with "+e.Serial)
	s.respondAccount(w, http.StatusOK, a.ID)
}

func (s *Server) apiAccountSuspend(suspend bool) apiFunc {
	return func(w http.ResponseWriter, r *http.Request, c *apiCtx) {
		a, ok := s.accountOr404(w, r.PathValue("id"))
		if !ok {
			return
		}
		if err := s.svc.SetSuspended(r.Context(), a.ID, suspend); err != nil {
			s.billingErr(w, err, "")
			return
		}
		verb := "unsuspended"
		if suspend {
			verb = "suspended"
		}
		c.audit(s, "account "+a.Code+" "+verb)
		s.respondAccount(w, http.StatusOK, a.ID)
	}
}

func (s *Server) apiAccountPackage(w http.ResponseWriter, r *http.Request, c *apiCtx) {
	a, ok := s.accountOr404(w, r.PathValue("id"))
	if !ok {
		return
	}
	var req struct {
		PackageID string `json:"package_id"`
		KeepTime  *bool  `json:"keep_time"` // default true, like the web: only an explicit false starts a fresh period
	}
	if !decode(w, r, &req, false) {
		return
	}
	if req.PackageID == "" {
		validationErr(w, map[string]string{"package_id": "choose a package"})
		return
	}
	if err := s.svc.ChangePackage(r.Context(), a.ID, req.PackageID, req.KeepTime == nil || *req.KeepTime); err != nil {
		s.billingErr(w, err, "")
		return
	}
	c.audit(s, "account "+a.Code+" package changed")
	s.respondAccount(w, http.StatusOK, a.ID)
}

func (s *Server) apiAccountExtend(w http.ResponseWriter, r *http.Request, c *apiCtx) {
	a, ok := s.accountOr404(w, r.PathValue("id"))
	if !ok {
		return
	}
	var req struct {
		PackageID string `json:"package_id"`
		Note      string `json:"note"`
		Force     bool   `json:"force"`
	}
	if !decode(w, r, &req, false) {
		return
	}
	if req.PackageID == "" {
		validationErr(w, map[string]string{"package_id": "choose a package"})
		return
	}
	if err := s.svc.ExtendAccount(r.Context(), a.ID, req.PackageID, req.Note, req.Force); err != nil {
		s.billingErr(w, err, "")
		return
	}
	c.audit(s, "account "+a.Code+" extended")
	s.respondAccount(w, http.StatusOK, a.ID)
}

func (s *Server) apiAccountReconcile(w http.ResponseWriter, r *http.Request, c *apiCtx) {
	a, ok := s.accountOr404(w, r.PathValue("id"))
	if !ok {
		return
	}
	if err := s.svc.QueueReconcile(a.ID, "reconcile requested in the app"); err != nil {
		s.billingErr(w, err, "")
		return
	}
	c.audit(s, "account "+a.Code+" reconcile queued")
	writeJSON(w, http.StatusAccepted, map[string]any{"queued": true})
}
