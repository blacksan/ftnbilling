package web

import (
	"strings"
	"time"

	"ispbill/internal/acs"
	"ispbill/internal/ident"
	"ispbill/internal/store"
)

// Serial-first display. The logical identity of an ONU is the TR-069 DeviceID (OUI / ProductClass / SerialNumber); its
// MAC is a physical, stock-take detail. Everything here only READS: the reconciler class comes from internal/ident
// (run once per page or request and looked up per ONU), and nothing here binds, trusts, pushes or touches an OLT.

// identCell is what a page or the JSON API says about the identity of one ONU.
type identCell struct {
	// Serial is the primary serial (see primarySerial); DeviceID is "OUI / ProductClass / Serial".
	Serial, DeviceID string
	OUI, Class       string
	// IdentState is the ONU row's progress (store.Ident*); "" when it was never tracked.
	IdentState string
	// ReconClass is the internal/ident class key ("linked", "unknown" ...), ReconTitle its heading; "" when the
	// reconciler has no row for it.
	ReconClass, ReconTitle string
	BoundBy                string
	BoundAt                time.Time
}

// identIndex is the reconciler's answer, looked up by register item id or by ACS ONU id.
type identIndex struct {
	byEq, byONU map[string]identRec
}

type identRec struct {
	class ident.Class
	state string
}

// newIdentIndex runs the read-only reconciler over d (the caller holds a read view) and indexes its rows.
func newIdentIndex(d *store.Data) identIndex {
	idx := identIndex{byEq: map[string]identRec{}, byONU: map[string]identRec{}}
	for _, row := range ident.Reconcile(d, nil).Rows {
		rec := identRec{class: row.Class, state: row.ACS.IdentState}
		if row.Inventory.Found && row.Inventory.EquipmentID != "" {
			idx.byEq[row.Inventory.EquipmentID] = rec
		}
		if row.ACS.ONUID != "" {
			idx.byONU[row.ACS.ONUID] = rec
		}
	}
	return idx
}

// primarySerial is the serial an ONU is known by: the one it reports over TR-069, else its GPON serial, else the
// register's own serial (the label on the box).
func primarySerial(e store.Equipment) string {
	return firstNonEmptyStr(e.TR069Serial, e.GPONSerial, e.Serial)
}

// deviceIDText writes a DeviceID as "OUI / ProductClass / Serial"; a part that is not known yet is a dash.
func deviceIDText(oui, class, serial string) string {
	return orDash(strings.TrimSpace(oui)) + " / " + orDash(strings.TrimSpace(class)) + " / " + orDash(strings.TrimSpace(serial))
}

// equipIdent is the identity cell of a register item (kind ont). onuID may be "" (then only the item id is tried).
func (idx identIndex) equipIdent(e store.Equipment, onuID string) identCell {
	sn := primarySerial(e)
	c := identCell{Serial: sn, DeviceID: deviceIDText(e.DeviceOUI, e.DeviceClass, sn), OUI: e.DeviceOUI, Class: e.DeviceClass,
		BoundBy: e.BoundBy, BoundAt: e.BoundAt}
	rec, ok := idx.byEq[e.ID]
	if !ok && onuID != "" {
		rec, ok = idx.byONU[onuID]
	}
	if ok {
		c.ReconClass, c.ReconTitle, c.IdentState = string(rec.class), rec.class.Title(), rec.state
	}
	return c
}

// onuIdent is the identity cell of an ACS ONU row: the serial and DeviceID are the box's own; the bind provenance is
// that of the register item it is bound to (or that its serial matches).
func (idx identIndex) onuIdent(d *store.Data, v acs.ONUView) identCell {
	o := d.ONUs[v.ID]
	eqID := firstNonEmptyStr(o.EquipmentID, v.InventoryID)
	e := d.Equipment[eqID]
	oui, class := firstNonEmptyStr(o.OUI, e.DeviceOUI), firstNonEmptyStr(o.ProductClass, e.DeviceClass)
	c := identCell{Serial: v.Serial, DeviceID: deviceIDText(oui, class, v.Serial), OUI: oui, Class: class, IdentState: o.IdentState,
		BoundBy: e.BoundBy, BoundAt: e.BoundAt}
	rec, ok := idx.byONU[v.ID]
	if !ok && eqID != "" {
		rec, ok = idx.byEq[eqID]
	}
	if ok {
		c.ReconClass, c.ReconTitle = string(rec.class), rec.class.Title()
		if c.IdentState == "" {
			c.IdentState = rec.state
		}
	}
	return c
}

// onuIdentMap is the identity cell of each ONU of list by ONU id, for the pages (one reconciler run for the list).
func (s *Server) onuIdentMap(list []acs.ONUView) map[string]identCell {
	m := make(map[string]identCell, len(list))
	s.st.View(func(d *store.Data) {
		idx := newIdentIndex(d)
		for _, v := range list {
			m[v.ID] = idx.onuIdent(d, v)
		}
	})
	return m
}

// identFor is the template function: the cell of an ONU id out of a map made by onuIdentMap (zero when there is none).
func identFor(m any, id string) identCell {
	if mm, ok := m.(map[string]identCell); ok {
		return mm[id]
	}
	return identCell{}
}
