package web

import (
	"fmt"
	"net/http"
	"strings"

	"ispbill/internal/acs"
	"ispbill/internal/ident"
	"ispbill/internal/store"
)

// The serial-identity panel: a read-only page that sets what the register, the OLT poll and the ACS each say about
// every ONU side by side (internal/ident does the reading). It has no buttons and writes nothing; repair comes later.

func (s *Server) identRoutes(get func(string, http.HandlerFunc)) {
	get("/admin/ident", s.adminIdent)
}

// identRow is one serial of the panel, its three channels already worded.
type identRow struct {
	Serial, Site        string
	Inventory, OLT, ACS string
	Reasons             []string
}

// identSection is one class of the panel.
type identSection struct {
	Key, Title, Help string
	N                int
	Rows             []identRow
}

func (s *Server) adminIdent(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.ownerOnly(w, r, "/admin"); !ok {
		return
	}
	p := s.page(r, "ident")
	var unknown []acs.UnknownONU
	if s.acs != nil {
		unknown = s.acs.UnknownONUs("")
	}
	var rep ident.Report
	s.st.View(func(d *store.Data) { rep = ident.Reconcile(d, unknown) })
	sc := s.scopeOf(r)
	names, _ := p.Data["SiteNames"].(map[string]string)
	var kept ident.Report
	for _, x := range rep.Rows {
		if x.SiteID == "" || sc.Has(x.SiteID) {
			kept.Rows = append(kept.Rows, x)
		}
	}
	var secs []identSection
	for _, c := range ident.Classes {
		sec := identSection{Key: string(c), Title: c.Title(), Help: c.Help()}
		for _, x := range kept.ByClass(c) {
			sec.Rows = append(sec.Rows, identRow{Serial: x.Serial, Site: names[x.SiteID], Inventory: invText(x.Inventory), OLT: oltText(x.OLT),
				ACS: acsText(x.ACS), Reasons: x.Reasons})
		}
		sec.N = len(sec.Rows)
		secs = append(secs, sec)
	}
	p.Data["Sections"], p.Data["Total"], p.Data["HasACS"] = secs, len(kept.Rows), s.acs != nil
	s.render(w, "admin_ident", p)
}

func invText(v ident.InventoryEvidence) string {
	if !v.Found {
		return "not in the register"
	}
	var b []string
	b = append(b, fmt.Sprintf("item %s (%s)", v.EquipmentID, v.Status))
	if v.OLTID != "" || v.PON > 0 || v.OnuID > 0 {
		b = append(b, fmt.Sprintf("OLT %s, PON %d, ONU id %d", orDash(v.OLTID), v.PON, v.OnuID))
	} else {
		b = append(b, "no placement stored")
	}
	if v.DeviceOUI != "" || v.DeviceClass != "" {
		b = append(b, fmt.Sprintf("device %s / %s", orDash(v.DeviceOUI), orDash(v.DeviceClass)))
	}
	if v.BoundBy != "" {
		b = append(b, "bound "+v.BoundBy)
	}
	return strings.Join(b, "; ")
}

func oltText(v ident.OLTEvidence) string {
	if !v.Seen {
		return "not listed by the OLT poll"
	}
	st := v.State
	if st == "" {
		st = map[bool]string{true: "online", false: "offline"}[v.Online]
	}
	t := fmt.Sprintf("OLT %s, PON %d, ONU id %d, %s", v.OLTID, v.PON, v.OnuID, st)
	if !v.PolledAt.IsZero() {
		t += ", polled " + nowEAT(v.PolledAt)
	}
	return t
}

func acsText(v ident.ACSEvidence) string {
	if !v.Contacted && v.ONUID == "" {
		return "never contacted"
	}
	var b []string
	if !v.Contacted {
		b = append(b, "row exists, no check-in")
	}
	if v.IdentState != "" {
		b = append(b, "state "+v.IdentState)
	}
	if v.EquipmentID != "" {
		b = append(b, "bound to "+v.EquipmentID)
	}
	if v.OUI != "" || v.ProductClass != "" {
		b = append(b, fmt.Sprintf("device %s / %s", orDash(v.OUI), orDash(v.ProductClass)))
	}
	if v.IP != "" {
		b = append(b, "from "+v.IP)
	}
	if v.Count > 0 {
		b = append(b, fmt.Sprintf("seen %d time(s)", v.Count))
	}
	if !v.LastInform.IsZero() {
		b = append(b, "last "+nowEAT(v.LastInform))
	}
	if len(b) == 0 {
		return "contacted"
	}
	return strings.Join(b, "; ")
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}
