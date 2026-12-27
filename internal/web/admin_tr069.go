package web

import (
	"net/http"
	"sort"

	"ispbill/internal/acs"
	"ispbill/internal/store"
)

// The TR-069 page (Network > TR-069): a read-only view of ACS activity. It lists the ONUs that have contacted the ACS
// (DeviceID, last inform, ident state, bound register item and house) and the serials that informed but are not in
// the register. The identity reconciler stays at /admin/ident; this page only links to it. Nothing here binds,
// trusts, pushes or touches an OLT or an ONU.

func (s *Server) tr069Routes(get func(string, http.HandlerFunc)) {
	get("/admin/tr069", s.adminTR069)
}

// tr069Sum is the line of counts at the top of the page.
type tr069Sum struct {
	Informed, Online, Unknown, Awaiting int
}

func (s *Server) adminTR069(w http.ResponseWriter, r *http.Request) {
	p := s.page(r, "tr069")
	p.Data["On"] = s.acs != nil
	p.Data["VLAN"] = store.DefaultONUMgmtVLAN
	if s.acs == nil { // ONU management is off: no ACS, so nothing to list
		s.render(w, "admin_tr069", p)
		return
	}
	port, url := s.mgr.ACSAddress()
	p.Data["URL"], p.Data["Port"] = url, port
	list := s.acs.ONUs(p.Site)
	unknown := s.acs.UnknownONUs(p.Site)
	idm := s.onuIdentMap(list)
	var sum tr069Sum
	var informed []acs.ONUView
	for _, v := range list {
		if v.LastInform.IsZero() {
			// A row the ACS made before the box ever checked in (discovered or authorised on the OLT).
			if st := idm[v.ID].IdentState; st == store.IdentDiscovered || st == store.IdentAuthorised {
				sum.Awaiting++
			}
			continue
		}
		sum.Informed++
		if v.Online {
			sum.Online++
		}
		informed = append(informed, v)
	}
	sum.Unknown = len(unknown)
	sort.SliceStable(informed, func(i, j int) bool { return informed[i].LastInform.After(informed[j].LastInform) })
	names := map[string]string{}
	s.st.View(func(d *store.Data) {
		for _, v := range informed {
			if e, ok := d.Equipment[v.InventoryID]; ok {
				names[v.InventoryID] = itemName(e)
			}
		}
	})
	p.Data["ItemName"] = names
	p.Data["Sum"], p.Data["ONUs"], p.Data["OnuIdent"], p.Data["Unknown"] = sum, informed, idm, unknown
	s.render(w, "admin_tr069", p)
}
