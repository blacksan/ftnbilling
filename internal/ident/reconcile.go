// Package ident cross-checks the three channels that know an ONU's identity: the equipment register (inventory), the
// OLT poll (placement) and the ACS (what the box itself reported). It only reads: it never writes the store, never
// repairs a disagreement and never touches an OLT or the ACS. Repair belongs to a later step; this is what lets the
// owner see WHY a box is not cleanly identified.
package ident

import (
	"fmt"
	"sort"
	"time"

	"ispbill/internal/acs"
	"ispbill/internal/store"
)

// Class is how the three channels agree about one serial.
type Class string

// The classes, in the order the panel lists them (the worst first is the panel's call; this is the reading order).
const (
	// ClassLinked: inventory has the serial, the OLT placement matches the stored one and the ACS has linked it.
	ClassLinked Class = "linked"
	// ClassAuthorisedNotContacted: in inventory (usually authorised on the OLT) but the ACS has never heard from it.
	ClassAuthorisedNotContacted Class = "authorised_not_contacted"
	// ClassContactedNotLinked: in inventory and the ACS has heard from it, but it is not bound to the item yet
	// (held for the management-MAC check, or a row from before identity tracking).
	ClassContactedNotLinked Class = "contacted_not_linked"
	// ClassUnknown: a box reached the ACS and its serial is not in inventory.
	ClassUnknown Class = "unknown"
	// ClassPlacementMismatch: the serial is known but the OLT reports it somewhere other than the stored placement.
	ClassPlacementMismatch Class = "placement_mismatch"
	// ClassSerialMismatch: the box's serial is in inventory but its OUI / product class (or the item it is bound to)
	// conflicts with the item: not an exact identity match.
	ClassSerialMismatch Class = "serial_mismatch"
)

// Classes lists every class in display order.
var Classes = []Class{ClassSerialMismatch, ClassPlacementMismatch, ClassUnknown, ClassContactedNotLinked, ClassAuthorisedNotContacted, ClassLinked}

// Title is the section heading of a class.
func (c Class) Title() string {
	switch c {
	case ClassLinked:
		return "Linked"
	case ClassAuthorisedNotContacted:
		return "Authorised, not contacted"
	case ClassContactedNotLinked:
		return "Contacted, not linked"
	case ClassUnknown:
		return "Contacted, not in inventory"
	case ClassPlacementMismatch:
		return "Placement mismatch"
	case ClassSerialMismatch:
		return "Serial mismatch"
	}
	return string(c)
}

// Help is one line saying what the class means.
func (c Class) Help() string {
	switch c {
	case ClassLinked:
		return "The register, the OLT and the ACS agree."
	case ClassAuthorisedNotContacted:
		return "In the register, but the ACS has never heard from the box."
	case ClassContactedNotLinked:
		return "The box reached the ACS but is not bound to its register item."
	case ClassUnknown:
		return "A box reached the ACS and its serial is not in the register."
	case ClassPlacementMismatch:
		return "The OLT reports the serial on a different PON port or ONU id than the register stores."
	case ClassSerialMismatch:
		return "The serial is in the register but the box's OUI or product class (or the item it is bound to) conflicts."
	}
	return ""
}

// InventoryEvidence is what the equipment register says.
type InventoryEvidence struct {
	Found       bool
	EquipmentID string
	Status      string
	SiteID      string
	OLTID       string
	PON         int
	OnuID       int
	DeviceOUI   string
	DeviceClass string
	BoundBy     string
	BoundAt     time.Time
}

// OLTEvidence is what the last OLT poll saw.
type OLTEvidence struct {
	Seen   bool
	OLTID  string
	PON    int
	OnuID  int
	State  string
	Online bool
	// PolledAt is when that OLT was last read successfully (zero = never).
	PolledAt time.Time
}

// ACSEvidence is what the ACS knows: the ONU row it keeps, or for an unknown serial the check-in it listed.
type ACSEvidence struct {
	Contacted    bool
	ONUID        string
	OUI          string
	ProductClass string
	EquipmentID  string // the item the ONU row is bound to
	IdentState   string
	LastInform   time.Time
	// For an unknown serial only.
	Manufacturer string
	IP           string
	Count        int
	FirstSeen    time.Time
}

// Row is one serial with its class and the evidence of each channel.
type Row struct {
	Serial    string
	Class     Class
	SiteID    string
	Inventory InventoryEvidence
	OLT       OLTEvidence
	ACS       ACSEvidence
	// Reasons say why the row has its class, one short sentence each.
	Reasons []string
}

// Report is the reconciliation of every ONT.
type Report struct {
	Rows []Row
}

// ByClass returns the rows of a class, ordered by serial.
func (r Report) ByClass(c Class) []Row {
	var out []Row
	for _, x := range r.Rows {
		if x.Class == c {
			out = append(out, x)
		}
	}
	return out
}

// Counts returns how many rows each class has.
func (r Report) Counts() map[Class]int {
	m := map[Class]int{}
	for _, x := range r.Rows {
		m[x.Class]++
	}
	return m
}

// identRank orders the IdentState values; "" (not tracked) is below all of them.
func identRank(s string) int {
	switch s {
	case store.IdentDiscovered:
		return 1
	case store.IdentAuthorised:
		return 2
	case store.IdentContacted:
		return 3
	case store.IdentLinked:
		return 4
	case store.IdentProvisioned:
		return 5
	case store.IdentConfirmed:
		return 6
	}
	return 0
}

// contacted reports whether an ONU row records a real check-in with the ACS: a row that is only discovered or
// authorised (from the OLT side) has not, and a row from before identity tracking counts by its last Inform.
func contacted(o store.ONU) bool {
	if r := identRank(o.IdentState); r > 0 {
		return r >= identRank(store.IdentContacted)
	}
	return !o.LastInform.IsZero()
}

// serialsOf are the serials an inventory item can be reported under, normalised.
func serialsOf(e store.Equipment) map[string]bool {
	m := map[string]bool{}
	for _, s := range []string{e.Serial, e.GPONSerial, e.TR069Serial} {
		if n := store.NormSerial(s); n != "" {
			m[n] = true
		}
	}
	return m
}

// Reconcile reads the three channels out of d and the ACS's unknown list and classifies every ONT of the register and
// every box that reached the ACS. d is only read; the caller holds a read view of the store.
func Reconcile(d *store.Data, unknown []acs.UnknownONU) Report {
	var rep Report

	// ONU rows in a stable order, so the same data always gives the same answer.
	onuIDs := make([]string, 0, len(d.ONUs))
	for id := range d.ONUs {
		onuIDs = append(onuIDs, id)
	}
	sort.Strings(onuIDs)

	// What the OLT polls saw, by normalised serial (an OLT id order keeps a serial seen twice stable).
	oltIDs := make([]string, 0, len(d.OLTStates))
	for id := range d.OLTStates {
		oltIDs = append(oltIDs, id)
	}
	sort.Strings(oltIDs)
	seen := map[string]OLTEvidence{}
	for _, id := range oltIDs {
		st := d.OLTStates[id]
		var at time.Time
		if st.Status.OK {
			at = st.Status.At
		}
		for _, o := range st.Status.ONUs {
			n := store.NormSerial(o.Serial)
			if n == "" {
				continue
			}
			if _, dup := seen[n]; dup {
				continue
			}
			seen[n] = OLTEvidence{Seen: true, OLTID: id, PON: o.PON, OnuID: o.ID, State: o.State, Online: o.Online, PolledAt: at}
		}
	}
	oltOf := func(serials map[string]bool) OLTEvidence {
		keys := make([]string, 0, len(serials))
		for n := range serials {
			keys = append(keys, n)
		}
		sort.Strings(keys)
		for _, n := range keys {
			if ev, ok := seen[n]; ok {
				return ev
			}
		}
		return OLTEvidence{}
	}

	used := map[string]bool{} // ONU rows that belong to an inventory item

	var eqIDs []string
	for id, e := range d.Equipment {
		if e.Kind == store.KindONT && e.Status != store.EqRetired {
			eqIDs = append(eqIDs, id)
		}
	}
	sort.Strings(eqIDs)

	for _, id := range eqIDs {
		e := d.Equipment[id]
		serials := serialsOf(e)
		row := Row{Serial: e.Serial, SiteID: e.SiteID}
		if row.Serial == "" {
			row.Serial = e.GPONSerial
		}
		row.Inventory = InventoryEvidence{Found: true, EquipmentID: e.ID, Status: e.Status, SiteID: e.SiteID, OLTID: e.OLTID, PON: e.PONPort,
			OnuID: e.OnuID, DeviceOUI: e.DeviceOUI, DeviceClass: e.DeviceClass, BoundBy: e.BoundBy, BoundAt: e.BoundAt}

		// the ONU row of this item: the one bound to it, else the one that reported one of its serials
		var o store.ONU
		haveONU := false
		usedKey := ""
		for _, oid := range onuIDs {
			if c := d.ONUs[oid]; c.EquipmentID == e.ID {
				o, haveONU, usedKey = c, true, oid
				break
			}
		}
		if !haveONU {
			for _, oid := range onuIDs {
				if c := d.ONUs[oid]; !used[oid] && c.EquipmentID == "" && serials[store.NormSerial(c.Serial)] {
					o, haveONU, usedKey = c, true, oid
					break
				}
			}
		}
		if haveONU {
			used[usedKey] = true
			row.ACS = ACSEvidence{Contacted: contacted(o), ONUID: o.ID, OUI: o.OUI, ProductClass: o.ProductClass, EquipmentID: o.EquipmentID,
				IdentState: o.IdentState, LastInform: o.LastInform}
		}
		row.OLT = oltOf(serials)

		row.Class = classify(d, e, o, haveONU, &row)
		rep.Rows = append(rep.Rows, row)
	}

	// Boxes that reached the ACS and whose serial the register does not know: the ACS's unknown list, then any ONU row
	// (a registered-only ACS lists them; one that lets everyone in keeps a row).
	listed := map[string]bool{}
	for _, u := range unknown {
		n := store.NormSerial(u.Serial)
		if n == "" || listed[n] {
			continue
		}
		listed[n] = true
		row := Row{Serial: u.Serial, Class: ClassUnknown, SiteID: u.SiteID}
		row.ACS = ACSEvidence{Contacted: true, OUI: u.OUI, Manufacturer: u.Manufacturer, ProductClass: u.Model, IP: u.IP, Count: u.Count,
			FirstSeen: u.FirstSeen, LastInform: u.LastSeen}
		row.OLT = oltOf(map[string]bool{n: true})
		row.Reasons = append(row.Reasons, fmt.Sprintf("the ACS saw this serial %d time(s) and the register has no ONT with it", u.Count))
		rep.Rows = append(rep.Rows, row)
	}
	for _, oid := range onuIDs {
		o := d.ONUs[oid]
		n := store.NormSerial(o.Serial)
		if used[oid] || n == "" || listed[n] {
			continue
		}
		if _, ok := d.ONTBySerial(o.Serial); ok {
			continue // a second record of an item that already has its box: not unknown
		}
		listed[n] = true
		row := Row{Serial: o.Serial, Class: ClassUnknown, SiteID: o.SiteID}
		row.ACS = ACSEvidence{Contacted: true, ONUID: o.ID, OUI: o.OUI, Manufacturer: o.Manufacturer, ProductClass: o.ProductClass, EquipmentID: o.EquipmentID,
			IdentState: o.IdentState, IP: o.MgmtIP, FirstSeen: o.FirstSeen, LastInform: o.LastInform}
		row.OLT = oltOf(map[string]bool{n: true})
		row.Reasons = append(row.Reasons, "the ACS keeps a record of this box and the register has no ONT with its serial")
		rep.Rows = append(rep.Rows, row)
	}

	sort.SliceStable(rep.Rows, func(i, j int) bool {
		return store.NormSerial(rep.Rows[i].Serial) < store.NormSerial(rep.Rows[j].Serial)
	})
	return rep
}

// classify decides the class of one inventory item and fills its reasons. A mismatch outranks the progress states.
func classify(d *store.Data, e store.Equipment, o store.ONU, haveONU bool, row *Row) Class {
	// Serial mismatch: the box reported a DeviceID that is not exactly this item's.
	if haveONU {
		if o.Serial != "" {
			got, ok := d.ONTByIdentity(o.OUI, o.ProductClass, o.Serial)
			switch {
			case ok && got.ID != e.ID:
				row.Reasons = append(row.Reasons, fmt.Sprintf("the box bound to this item reports serial %q, which is item %s's", o.Serial, got.ID))
				return ClassSerialMismatch
			case !ok:
				row.Reasons = append(row.Reasons, fmt.Sprintf("the box reports OUI %q and class %q; the item recorded OUI %q and class %q",
					o.OUI, o.ProductClass, e.DeviceOUI, e.DeviceClass))
				return ClassSerialMismatch
			}
		}
	}

	// Placement mismatch: the OLT's view differs from what the register stores.
	if row.OLT.Seen {
		if row.OLT.OLTID != e.OLTID || row.OLT.PON != e.PONPort || row.OLT.OnuID != e.OnuID {
			row.Reasons = append(row.Reasons, fmt.Sprintf("the OLT poll has it on OLT %q PON %d ONU id %d; the register stores OLT %q PON %d ONU id %d",
				row.OLT.OLTID, row.OLT.PON, row.OLT.OnuID, e.OLTID, e.PONPort, e.OnuID))
			return ClassPlacementMismatch
		}
	} else if e.OLTID != "" && e.OnuID > 0 {
		if st, ok := d.OLTStates[e.OLTID]; ok && st.Status.OK && !st.Status.At.IsZero() {
			row.Reasons = append(row.Reasons, fmt.Sprintf("the register stores OLT %q PON %d ONU id %d but the last poll of that OLT does not list the serial",
				e.OLTID, e.PONPort, e.OnuID))
			return ClassPlacementMismatch
		}
	}

	// Progress.
	switch {
	case haveONU && o.EquipmentID == e.ID && identRank(o.IdentState) >= identRank(store.IdentLinked):
		if !row.OLT.Seen {
			row.Reasons = append(row.Reasons, "no OLT poll has covered this serial, so its placement is not verified")
		}
		row.Reasons = append(row.Reasons, "register, ACS and placement agree")
		return ClassLinked
	case haveONU && contacted(o):
		row.Reasons = append(row.Reasons, fmt.Sprintf("the ACS has heard from it (state %q) but it is not bound to the item", o.IdentState))
		return ClassContactedNotLinked
	}
	if haveONU {
		row.Reasons = append(row.Reasons, fmt.Sprintf("the ACS row is only %q: the box has not checked in", o.IdentState))
	} else {
		row.Reasons = append(row.Reasons, "the ACS has never heard from a box with this serial")
	}
	return ClassAuthorisedNotContacted
}
