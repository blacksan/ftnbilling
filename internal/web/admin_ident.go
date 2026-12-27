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

// identPart is one fact of a channel; Href, when set, links the name in it.
type identPart struct{ Text, Href string }

// identRow is one serial of the panel, its three channels already worded.
type identRow struct {
	Serial, Href, Site string
	Register, OLT, ACS []identPart
	Reasons            []string
}

// identSection is one class of the panel.
type identSection struct {
	Key, Title, Help string
	N                int
	Rows             []identRow
}

// identNames resolves the ids the reconciler speaks in to the serials and names the team knows.
type identNames map[string]store.Equipment

func (n identNames) item(id string) identPart {
	if e, ok := n[id]; ok {
		return identPart{itemName(e), "/admin/equipment/view?id=" + id}
	}
	return identPart{Text: "an item no longer in the register"}
}

func (n identNames) olt(id string) identPart {
	if e, ok := n[id]; ok {
		return identPart{store.OLTLabel(e), "/admin/olts/view?id=" + id}
	}
	return identPart{Text: "OLT not known"}
}

// itemName is how a register item is called: its serial, else its MAC.
func itemName(e store.Equipment) string {
	if n := firstNonEmptyStr(primarySerial(e), e.MAC); n != "" {
		return n
	}
	return "item with no serial"
}

// plain says "the register" where the reconciler says "inventory" and drops the ids.
func (n identNames) plain(t string) string {
	t = strings.NewReplacer("Contacted, not in inventory", "Contacted, not in the register", "In inventory", "In the register",
		"in inventory", "in the register", "its inventory item", "its register item", "the inventory", "the register",
		"Inventory,", "The register,", "inventory,", "register,", "inventory", "register").Replace(t)
	for id, e := range n {
		if id != "" && strings.Contains(t, id) {
			if e.Kind == store.KindOLT {
				t = strings.ReplaceAll(t, id, store.OLTLabel(e))
			} else {
				t = strings.ReplaceAll(t, id, itemName(e))
			}
		}
	}
	return t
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
	names := identNames{}
	s.st.View(func(d *store.Data) {
		rep = ident.Reconcile(d, unknown)
		for id, e := range d.Equipment {
			names[id] = e
		}
	})
	sc := s.scopeOf(r)
	sites, _ := p.Data["SiteNames"].(map[string]string)
	var kept ident.Report
	for _, x := range rep.Rows {
		if x.SiteID == "" || sc.Has(x.SiteID) {
			kept.Rows = append(kept.Rows, x)
		}
	}
	var secs []identSection
	var linked identSection
	for _, c := range ident.Classes {
		sec := identSection{Key: string(c), Title: names.plain(c.Title()), Help: names.plain(c.Help())}
		for _, x := range kept.ByClass(c) {
			row := identRow{Serial: x.Serial, Site: sites[x.SiteID], Register: names.register(x.Inventory), OLT: names.poll(x.OLT), ACS: names.acs(x.ACS)}
			if x.Inventory.Found && x.Inventory.EquipmentID != "" {
				row.Href = "/admin/equipment/view?id=" + x.Inventory.EquipmentID
			}
			for _, why := range x.Reasons {
				row.Reasons = append(row.Reasons, names.plain(why))
			}
			sec.Rows = append(sec.Rows, row)
		}
		sec.N = len(sec.Rows)
		switch {
		case c == ident.ClassLinked:
			linked = sec
		case sec.N > 0:
			secs = append(secs, sec)
		}
	}
	p.Data["Sections"], p.Data["Linked"], p.Data["HasACS"] = secs, linked, s.acs != nil
	s.render(w, "admin_ident", p)
}

func (n identNames) register(v ident.InventoryEvidence) []identPart {
	if !v.Found {
		return []identPart{{Text: "not in the register"}}
	}
	it := n.item(v.EquipmentID)
	b := []identPart{it, {Text: statusLabel(v.Status)}}
	if v.OLTID != "" || v.PON > 0 || v.OnuID > 0 {
		b = append(b, n.olt(v.OLTID), identPart{Text: fmt.Sprintf("PON %d, ONU %d", v.PON, v.OnuID)})
	} else {
		b = append(b, identPart{Text: "no place on an OLT stored"})
	}
	if v.DeviceOUI != "" || v.DeviceClass != "" {
		b = append(b, identPart{Text: fmt.Sprintf("device %s / %s", orDash(v.DeviceOUI), orDash(v.DeviceClass))})
	}
	return b
}

func (n identNames) poll(v ident.OLTEvidence) []identPart {
	if !v.Seen {
		return []identPart{{Text: "not listed by the OLT"}}
	}
	st := v.State
	if st == "" {
		st = map[bool]string{true: "online", false: "offline"}[v.Online]
	}
	b := []identPart{n.olt(v.OLTID), {Text: fmt.Sprintf("PON %d, ONU %d", v.PON, v.OnuID)}, {Text: statusLabel(st)}}
	if !v.PolledAt.IsZero() {
		b = append(b, identPart{Text: "read " + whenEAT(v.PolledAt)})
	}
	return b
}

func (n identNames) acs(v ident.ACSEvidence) []identPart {
	if !v.Contacted && v.ONUID == "" {
		return []identPart{{Text: "never contacted"}}
	}
	var b []identPart
	add := func(t string) { b = append(b, identPart{Text: t}) }
	if !v.Contacted {
		add("known, no check-in yet")
	}
	if v.IdentState != "" {
		add(identWord(v.IdentState))
	}
	if v.EquipmentID != "" {
		it := n.item(v.EquipmentID)
		b = append(b, identPart{"linked to " + it.Text, it.Href})
	}
	if v.OUI != "" || v.ProductClass != "" {
		add(fmt.Sprintf("device %s / %s", orDash(v.OUI), orDash(v.ProductClass)))
	}
	if v.IP != "" {
		add("from " + v.IP)
	}
	if v.Count > 0 {
		add(fmt.Sprintf("seen %d time%s", v.Count, plural(v.Count)))
	}
	if !v.LastInform.IsZero() {
		add("last " + whenEAT(v.LastInform))
	}
	if len(b) == 0 {
		add("contacted")
	}
	return b
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}
