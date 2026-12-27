package web

import (
	"net/http"
	"sort"
	"strings"
	"time"

	"ispbill/internal/acs"
	"ispbill/internal/billing"
	"ispbill/internal/store"
)

// Equipment is one place in the main navigation with four tabs (Routers, OLT, ONU, Other) and the hierarchy tree as a
// fifth view. Every tab is a plain link (/admin/equipment?tab=...), so it can be bookmarked and works without JS.
// The old addresses (/admin/routers, /admin/onus, /admin/equipment?view=list...) still work and light up Equipment.

// Tab keys, in display order.
const (
	eqTabRouters = "routers"
	eqTabOLT     = "olt"
	eqTabONU     = "onu"
	eqTabOther   = "other"
	eqTabTree    = "tree"
)

var eqTabKeys = []string{eqTabRouters, eqTabOLT, eqTabONU, eqTabOther, eqTabTree}

var eqTabLabels = map[string]string{eqTabRouters: "Routers", eqTabOLT: "OLT", eqTabONU: "ONU", eqTabOther: "Other", eqTabTree: "Tree"}

// eqHref is the address of a tab.
func eqHref(tab string) string { return "/admin/equipment?tab=" + tab }

// eqTabForKind says which tab lists a register kind: ont is ONU, olt is OLT, everything else is Other.
func eqTabForKind(kind string) string {
	switch kind {
	case store.KindONT:
		return eqTabONU
	case store.KindOLT:
		return eqTabOLT
	}
	return eqTabOther
}

// eqKindOf is the register kind a tab's add form creates ("" for tabs with a choice).
func eqIsOther(kind string) bool { return kind != store.KindONT && kind != store.KindOLT }

type eqTabLink struct {
	Key, Label, Href string
	N                int
	Count            bool // false for the tree view, which has no count
}

// eqCounts counts what each tab lists in the scope (the same predicate the lists use).
func (s *Server) eqCounts(sc scope, routers int) map[string]int {
	c := map[string]int{eqTabRouters: routers}
	s.st.View(func(d *store.Data) {
		for _, e := range d.Equipment {
			if e.SiteID != "" && !sc.Has(e.SiteID) {
				continue
			}
			c[eqTabForKind(e.Kind)]++
		}
	})
	return c
}

func (s *Server) eqTabLinks(r *http.Request) []eqTabLink {
	c := s.eqCounts(s.scopeOf(r), len(s.scopeOf(r).Sites))
	var out []eqTabLink
	for _, k := range eqTabKeys {
		out = append(out, eqTabLink{Key: k, Label: eqTabLabels[k], Href: eqHref(k), N: c[k], Count: k != eqTabTree})
	}
	return out
}

// eqPage is s.page for a page that lives under Equipment: the tab bar, the breadcrumb (Equipment > tab) and the nav.
func (s *Server) eqPage(r *http.Request, active, tab string) adminPage {
	p := s.page(r, active)
	p.Data["EqTabs"], p.Data["EqTab"] = s.eqTabLinks(r), tab
	p.eqCrumb(tab)
	return p
}

// eqCrumb makes the breadcrumb read Equipment / <tab>; a Detail added later reads Equipment / <tab> / <name>.
func (p *adminPage) eqCrumb(tab string) {
	p.Group, p.Label, p.Href = "Equipment", eqTabLabels[tab], eqHref(tab)
}

// eqTabOf is the tab a request asks for. The old Equipment list (?view=list, ?kind=, ?status=, ?q=) maps to the tab of
// its kind; no hint at all is the Routers tab.
func eqTabOf(r *http.Request) string {
	q := r.URL.Query()
	if t := q.Get("tab"); t != "" {
		for _, k := range eqTabKeys {
			if k == t {
				return t
			}
		}
	}
	if k := q.Get("kind"); k != "" {
		return eqTabForKind(k)
	}
	if q.Get("view") == "list" || q.Get("status") != "" || q.Get("q") != "" {
		return eqTabONU
	}
	return eqTabRouters
}

func (s *Server) adminEquipment(w http.ResponseWriter, r *http.Request) {
	switch eqTabOf(r) {
	case eqTabOLT:
		s.eqOLTs(w, r)
	case eqTabONU:
		s.eqONUs(w, r)
	case eqTabOther:
		s.eqOther(w, r)
	case eqTabTree:
		s.eqTree(w, r)
	default:
		s.adminSites(w, r)
	}
}

func (s *Server) eqTree(w http.ResponseWriter, r *http.Request) {
	p := s.eqPage(r, "equipment", eqTabTree)
	s.addEquipment(r, &p, eqTabTree)
	p.H1a, p.H1b, p.Lead = "Equipment", "tree.", "Router, OLT, PON port and ONU: what hangs off what."
	p.Data["Tree"] = s.treeFor(s.scopeOf(r))
	s.render(w, "admin_equipment_tree", p)
}

// ---- Add equipment ------------------------------------------------------------------------------

// eqChoice is one of the four things Add equipment offers. ID is the dialog with its form.
type eqChoice struct{ Tab, Icon, Name, Line, ID string }

// addEq is what the shared Add equipment dialogs of an Equipment tab need. The ONU and Other forms are "#add" on their
// own tab (old links keep working); elsewhere "#add" is the ONU form.
type addEq struct {
	Choices        []eqChoice
	ONUID, OtherID string
	Next           string
	Kinds          []string
	OLT            map[string]any
	OLTOpen        bool // a refused Add OLT: the server shows its dialog
}

// addEquipment puts the one Add equipment button (and any secondary ones) in the lead row of an Equipment tab, with the
// dialogs behind it. Only what the role may add is offered: a router needs an owner, the rest an operator.
func (s *Server) addEquipment(r *http.Request, p *adminPage, tab string, extra ...heroAct) {
	p.Acts = extra
	if !p.CanWrite {
		return
	}
	a := addEq{ONUID: "add", OtherID: "add-other", Next: eqHref(tab), Kinds: addKinds()}
	if tab == eqTabOther {
		a.ONUID, a.OtherID = "add-onu", "add"
	}
	all := []eqChoice{
		{eqTabRouters, "sites", "Router", "Builds a MikroTik from one pasted line", "addrouter"},
		{eqTabOLT, "map", "OLT", "The box that feeds the PON ports", "add-olt"},
		{eqTabONU, "dashboard", "ONU", "The box in a house. Starts in stock", a.ONUID},
		{eqTabOther, "devices", "Other", "Switch, access point, splitter, UPS", a.OtherID},
	}
	if !p.IsOwner {
		all = all[1:]
	}
	for _, c := range all { // the current tab's choice is first
		if c.Tab == tab {
			a.Choices = append([]eqChoice{c}, a.Choices...)
		} else {
			a.Choices = append(a.Choices, c)
		}
	}
	sc := s.scopeOf(r)
	a.OLT = s.oltNewForm(sc, store.Equipment{Kind: store.KindOLT, SiteID: sc.ID, PONPorts: 4, Status: store.EqInstalled}, "")
	to := "addeq"
	if len(a.Choices) == 1 {
		to = a.Choices[0].ID
	}
	p.Acts = append([]heroAct{{Label: "Add equipment", Href: "#" + to, Plus: true}}, extra...)
	p.Data["AddEq"] = &a
}

// addKinds are the Other kinds in the order the Add form offers them: a router comes last, so it is never the default
// (a router that bills is added with its own choice).
func addKinds() (kinds []string) {
	for _, k := range otherKinds() {
		if k != store.KindRouter {
			kinds = append(kinds, k)
		}
	}
	rank := map[string]int{store.KindSwitch: 1, store.KindSplitter: 2, store.KindOther: 3}
	sort.SliceStable(kinds, func(i, j int) bool { return rank[kinds[i]] < rank[kinds[j]] })
	return append(kinds, store.KindRouter)
}

// otherKinds are the register kinds of the Other tab.
func otherKinds() (kinds []string) {
	for _, k := range billing.EquipmentKinds {
		if eqIsOther(k) {
			kinds = append(kinds, k)
		}
	}
	return kinds
}

// ---- OLT tab ------------------------------------------------------------------------------------

type eqOLTRow struct {
	E          store.Equipment
	Label      string
	Router     string
	Apartments []string // served by its PON ports
	ONUs       int
	Online     int
	Warnings   int
}

func (s *Server) eqOLTs(w http.ResponseWriter, r *http.Request) { s.eqOLTsPage(w, r, nil) }

// oltRefused is a new OLT the server did not take: the values typed (never the password) and why.
type oltRefused struct {
	E   store.Equipment
	Msg string
}

// eqOLTsPage is the OLT tab; with refused set it shows the Add OLT dialog again, with status 422.
func (s *Server) eqOLTsPage(w http.ResponseWriter, r *http.Request, refused *oltRefused) {
	p := s.eqPage(r, "equipment", eqTabOLT)
	p.H1a, p.H1b, p.Lead = "Your", "OLTs.", "Each OLT, the router port it hangs off, the apartments its PON ports serve and how many ONUs are online."
	s.addEquipment(r, &p, eqTabOLT)
	sc := s.scopeOf(r)
	qv := r.URL.Query()
	status, rtr, q := qv.Get("status"), qv.Get("router"), strings.TrimSpace(qv.Get("q"))
	info := map[string]billing.TreeOLT{}
	tree := s.treeFor(sc)
	for _, tr := range tree.Routers {
		for _, o := range tr.OLTs {
			info[o.Equip.ID] = o
		}
	}
	for _, o := range tree.UnplacedOLTs {
		info[o.Equip.ID] = o
	}
	names := p.Data["SiteNames"].(map[string]string)
	var rows []eqOLTRow
	counts := map[string]int{}
	s.st.View(func(d *store.Data) {
		for _, e := range d.Equipment {
			if e.Kind != store.KindOLT || (e.SiteID != "" && !sc.Has(e.SiteID)) {
				continue
			}
			if rtr != "" && e.SiteID != rtr {
				continue
			}
			if q != "" && !(store.ContainsFold(e.Name, q) || store.ContainsFold(e.Model, q) || store.ContainsFold(e.Serial, q) ||
				store.ContainsFold(strings.ReplaceAll(e.MAC, ":", ""), strings.ReplaceAll(q, ":", "")) || store.ContainsFold(e.MAC, q)) {
				continue
			}
			counts[e.Status]++
			if status != "" && e.Status != status {
				continue
			}
			row := eqOLTRow{E: e, Label: store.OLTLabel(e), Router: names[e.SiteID]}
			if t, ok := info[e.ID]; ok {
				row.ONUs, row.Online, row.Warnings = t.ONUCount, t.Online, t.Warnings
			}
			seen := map[string]bool{}
			for _, n := range d.PONPortNumbers(e) {
				for _, id := range e.PONApartmentIDs(n) {
					if a, ok := d.Apartments[id]; ok && !seen[id] {
						seen[id] = true
						row.Apartments = append(row.Apartments, a.Name)
					}
				}
			}
			sort.Strings(row.Apartments)
			rows = append(rows, row)
		}
	})
	sort.Slice(rows, func(i, j int) bool { return strings.ToLower(rows[i].Label) < strings.ToLower(rows[j].Label) })
	p.Data["Rows"] = rows
	routers := listSelect{Name: "router", Label: "Router", Value: rtr}
	for _, x := range sc.Sites {
		routers.Options = append(routers.Options, listOption{x.ID, x.Name})
	}
	s.eqList(&p, sc, eqListArgs{Tab: eqTabOLT, Statuses: billing.OLTStatuses, Counts: counts, Status: status, Q: q,
		Select: routers, Placeholder: "Search name, model, MAC", Label: "Search OLTs", None: "No OLTs yet",
		Add: heroAct{Label: "Add OLT", Href: "#add-olt"}})
	if refused != nil {
		if a, ok := p.Data["AddEq"].(*addEq); ok {
			p.Flash = "" // said once, in the dialog
			a.OLT, a.OLTOpen = s.oltNewForm(sc, refused.E, refused.Msg), true
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(http.StatusUnprocessableEntity)
		}
	}
	s.render(w, "admin_equipment_olts", p)
}

// ---- ONU tab ------------------------------------------------------------------------------------

type eqONURow struct {
	E         store.Equipment
	Router    string
	OLTLabel  string
	OLTID     string
	House     string // unit number
	Code      string
	Customer  string
	Apartment string
	TR069     bool
	CheckIn   time.Time
	Held      bool
	Online    bool
	// Id is the serial-first identity (primary serial, DeviceID, ident state, reconciler class, bind provenance).
	Id identCell
	// Found is the label or GPON serial a search matched when the row shows neither it nor the MAC that matched.
	Found, FoundAs string
}

func (s *Server) eqONUs(w http.ResponseWriter, r *http.Request) {
	p := s.eqPage(r, "equipment", eqTabONU)
	p.H1a, p.H1b, p.Lead = "Your", "ONUs.", "Every ONU you own and the house it is in."
	checkins := heroAct{Label: "TR-069 check-ins", Href: "/admin/onus", Ghost: true}
	if p.CanWrite {
		s.addEquipment(r, &p, eqTabONU, heroAct{Label: "Import a list", Href: "#import", Ghost: true}, checkins)
	} else {
		p.Acts = []heroAct{checkins}
	}
	sc := s.scopeOf(r)
	qv := r.URL.Query()
	status, rtr, olt, q := qv.Get("status"), qv.Get("router"), qv.Get("olt"), strings.TrimSpace(qv.Get("q"))
	info := map[string]billing.TreeONU{}
	tree := s.treeFor(sc)
	add := func(o billing.TreeOLT) {
		for _, pon := range o.PONs {
			for _, n := range pon.ONUs {
				info[n.Equip.ID] = n
			}
		}
	}
	for _, tr := range tree.Routers {
		for _, o := range tr.OLTs {
			add(o)
		}
	}
	for _, o := range tree.UnplacedOLTs {
		add(o)
	}
	for _, n := range tree.UnplacedONUs {
		info[n.Equip.ID] = n
	}
	names := p.Data["SiteNames"].(map[string]string)
	var rows []eqONURow
	counts := map[string]int{}
	s.st.View(func(d *store.Data) {
		idx := newIdentIndex(d) // the read-only reconciler, run once for the list
		for _, e := range d.Equipment {
			if e.Kind != store.KindONT || (e.SiteID != "" && !sc.Has(e.SiteID)) {
				continue
			}
			site := e.SiteID
			if site == "" && e.OLTID != "" {
				site = d.Equipment[e.OLTID].SiteID
			}
			if rtr != "" && site != rtr {
				continue
			}
			if olt != "" && e.OLTID != olt {
				continue
			}
			row := eqONURow{E: e, Router: names[site], OLTID: e.OLTID, Id: idx.equipIdent(e, "")}
			if o, ok := d.Equipment[e.OLTID]; ok && e.OLTID != "" {
				row.OLTLabel = store.OLTLabel(o)
			}
			if n, ok := info[e.ID]; ok {
				row.TR069, row.CheckIn, row.Held, row.Online = n.TR069, n.TR069Inform, n.TR069Held, n.Online
			}
			// The house comes from the register's own link (AccountID), the same source as the subscriber page's
			// equipment card, so the two never disagree.
			if a, ok := d.Accounts[e.AccountID]; ok && e.AccountID != "" {
				row.House, row.Code, row.Apartment = firstNonEmptyStr(a.Unit, a.Flat), a.Code, d.Apartments[a.ApartmentID].Name
				if c, ok := d.Customers[a.CustomerID]; ok && c.Name != "" {
					row.Customer = c.Name
				} else {
					row.Customer = a.Tenant
				}
				if row.Router == "" {
					row.Router = names[a.SiteID]
				}
			}
			if q != "" && !(store.ContainsFold(e.Serial, q) || store.ContainsFold(e.GPONSerial, q) || store.ContainsFold(e.TR069Serial, q) || store.ContainsFold(e.MAC, q) ||
				store.ContainsFold(strings.ReplaceAll(e.MAC, ":", ""), strings.ReplaceAll(q, ":", "")) || store.ContainsFold(e.Model, q) ||
				store.ContainsFold(row.House, q) || store.ContainsFold(row.Code, q) || store.ContainsFold(row.Customer, q) || store.ContainsFold(row.OLTLabel, q)) {
				continue
			}
			counts[e.Status]++
			if status != "" && e.Status != status {
				continue
			}
			if q != "" && !store.ContainsFold(row.Id.Serial, q) && !store.ContainsFold(e.MAC, q) {
				switch {
				case store.ContainsFold(e.Serial, q):
					row.Found, row.FoundAs = e.Serial, "Label"
				case store.ContainsFold(e.GPONSerial, q):
					row.Found, row.FoundAs = e.GPONSerial, "GPON"
				}
			}
			rows = append(rows, row)
		}
	})
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].E.Serial != rows[j].E.Serial {
			return rows[i].E.Serial < rows[j].E.Serial
		}
		return rows[i].E.ID < rows[j].E.ID
	})
	p.Data["Rows"] = rows
	routers := listSelect{Name: "router", Label: "Router", Value: rtr}
	for _, x := range sc.Sites {
		routers.Options = append(routers.Options, listOption{x.ID, x.Name})
	}
	olts := listSelect{Name: "olt", Label: "OLT", Value: olt}
	for _, x := range s.oltChoices(sc) {
		olts.Options = append(olts.Options, listOption{x.ID, store.OLTLabel(x)})
	}
	s.eqList(&p, sc, eqListArgs{Tab: eqTabONU, Statuses: billing.EquipmentStatuses, Counts: counts, Status: status, Q: q,
		Select: routers, Select2: &olts, Placeholder: "Search serial, MAC, model, house", Label: "Search ONUs", None: "No ONUs yet",
		Add: heroAct{Label: "Add ONU", Href: "#add"}})
	p.Data["Flash2"] = qv.Get("skipped")
	if s.acs != nil {
		var unk []acs.UnknownONU
		for _, u := range s.acs.UnknownONUs("") {
			if (u.SiteID == "" || sc.Has(u.SiteID)) && (rtr == "" || u.SiteID == rtr) {
				unk = append(unk, u)
			}
		}
		p.Data["Unknown"] = unk
	}
	p.Data["AddBack"] = "/admin/equipment?tab=onu"
	// "Add to inventory" from an unknown ONU, and "Add to the register" from a device seen on a router, open this page
	// with the form prefilled (#add opens the dialog).
	p.Data["AddSerial"], p.Data["AddModel"] = prefillText(qv.Get("add_serial")), prefillText(qv.Get("add_model"))
	if m, err := billing.NormalizeMAC(qv.Get("add_mac")); err == nil {
		p.Data["AddMAC"] = m
	}
	p.Data["AddVendor"] = prefillText(qv.Get("add_vendor"))
	if as := qv.Get("add_site"); sc.Has(as) {
		p.Data["AddSite"] = as // the router the device was seen on
	}
	// Houses whose ONU is not (rightly) in the register: the owner clears them here or on each subscriber page.
	p.Data["HouseIssues"] = s.svc.HouseONUIssues(sc.Has)
	s.render(w, "admin_equipment_onus", p)
}

// eqListArgs is what differs between the register's lists (ONU, OLT, Other): the status is the chips, the other
// selects are the filter popover.
type eqListArgs struct {
	Tab                string
	Statuses           []string
	Counts             map[string]int
	Status, Q          string
	Select             listSelect // router (OLT, ONU) or kind (Other)
	Select2            *listSelect
	Placeholder, Label string
	None               string
	Add                heroAct
}

// eqList is a register tab's figures, filter row and empty state.
func (s *Server) eqList(p *adminPage, sc scope, a eqListArgs) {
	const path = "/admin/equipment"
	selects := []listSelect{a.Select}
	if a.Select2 != nil {
		selects = append(selects, *a.Select2)
	}
	href := func(status, q string, withSelects bool) string {
		params := []listParam{{"tab", a.Tab}, {"status", status}, {"q", q}}
		if withSelects {
			for _, x := range selects {
				params = append(params, listParam{x.Name, x.Value})
			}
		}
		return listHref(path, params...)
	}
	bar := listBar{Action: path, Keep: []listParam{{"tab", a.Tab}, {"status", a.Status}}, ChipsLabel: "Filter by status", Q: a.Q,
		Placeholder: a.Placeholder, Label: a.Label, ClearSearch: href(a.Status, "", true), Selects: selects, ClearSelects: href(a.Status, a.Q, false),
		Chips: []listChip{{Label: "All", Href: href("", a.Q, true), On: a.Status == ""}}}
	var figs []listFig
	for _, st := range a.Statuses {
		label := statusLabel(strings.ReplaceAll(st, "_", " "))
		f := listFig{K: label, V: a.Counts[st]}
		if st == store.EqFaulty {
			f.Tone, f.AlertAt = "bad", 1
		}
		figs = append(figs, f)
		// The chips carry no count here: the figures above them are the same numbers.
		bar.Chips = append(bar.Chips, listChip{Label: label, Href: href(st, a.Q, true), On: st == a.Status})
	}
	empty := listEmpty{None: a.None}
	filtered := a.Q != "" || a.Status != ""
	for _, x := range selects {
		filtered = filtered || x.Value != ""
	}
	if filtered && s.eqCounts(sc, 0)[a.Tab] > 0 {
		empty.Clear = eqHref(a.Tab)
	}
	if p.CanWrite {
		add := a.Add
		empty.Add = &add
	}
	p.Data["Figs"], p.Data["Bar"], p.Data["Empty"] = figs, bar, empty
}

// ---- Other tab ----------------------------------------------------------------------------------

func (s *Server) eqOther(w http.ResponseWriter, r *http.Request) {
	p := s.eqPage(r, "equipment", eqTabOther)
	p.H1a, p.H1b, p.Lead = "Other", "equipment.", "Switches, access points, splitters, UPS and every other item of the register that is not an OLT or an ONU."
	if p.CanWrite {
		s.addEquipment(r, &p, eqTabOther, heroAct{Label: "Import a list", Href: "/admin/equipment?tab=onu#import", Ghost: true})
	}
	sc := s.scopeOf(r)
	qv := r.URL.Query()
	kind, status, q := qv.Get("kind"), qv.Get("status"), strings.TrimSpace(qv.Get("q"))
	if kind != "" && !eqIsOther(kind) {
		kind = ""
	}
	names := p.Data["SiteNames"].(map[string]string)
	var rows []eqRow
	counts := map[string]int{}
	s.st.View(func(d *store.Data) {
		for _, e := range d.Equipment {
			if !eqIsOther(e.Kind) || (e.SiteID != "" && !sc.Has(e.SiteID)) || (kind != "" && e.Kind != kind) {
				continue
			}
			a, _ := d.AnyAccount(e.AccountID)
			if q != "" && !(store.ContainsFold(e.Serial, q) || store.ContainsFold(e.MAC, q) || store.ContainsFold(e.Model, q) || store.ContainsFold(e.Name, q) ||
				store.ContainsFold(a.Flat, q) || store.ContainsFold(a.Code, q) || store.ContainsFold(strings.ReplaceAll(e.MAC, ":", ""), strings.ReplaceAll(q, ":", ""))) {
				continue
			}
			counts[e.Status]++
			if status != "" && e.Status != status {
				continue
			}
			rows = append(rows, eqRow{e, a, names[e.SiteID]})
		}
	})
	sort.Slice(rows, func(i, j int) bool {
		a, b := rows[i].E, rows[j].E
		if a.Kind != b.Kind {
			return a.Kind < b.Kind
		}
		return a.Serial < b.Serial
	})
	kinds := otherKinds()
	p.Data["Rows"], p.Data["Kinds"] = rows, kinds
	pick := listSelect{Name: "kind", Label: "Kind", Value: kind}
	for _, k := range kinds {
		pick.Options = append(pick.Options, listOption{k, k})
	}
	s.eqList(&p, sc, eqListArgs{Tab: eqTabOther, Statuses: billing.EquipmentStatuses, Counts: counts, Status: status, Q: q,
		Select: pick, Placeholder: "Search serial, MAC, model, house", Label: "Search equipment", None: "No other equipment yet",
		Add: heroAct{Label: "Add item", Href: "#add"}})
	p.Data["Flash2"] = qv.Get("skipped")
	s.render(w, "admin_equipment_other", p)
}

// prefillText keeps a value taken from the address bar short and printable before it goes into a form field.
func prefillText(v string) string {
	v = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, strings.TrimSpace(v))
	if len(v) > 64 {
		v = v[:64]
	}
	return v
}

func firstNonEmptyStr(v ...string) string {
	for _, x := range v {
		if x != "" {
			return x
		}
	}
	return ""
}
