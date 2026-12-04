package acs

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"ispbill/internal/store"
)

// Serial-first identity on an Inform.
//
// The TR-069 DeviceID (OUI + ProductClass + SerialNumber) is what ties a box to its register item: store.ONTByIdentity
// finds the item by the serial, and the box's ONU row gets EquipmentID and an IdentState that only ever moves forward.
// A MAC never binds anything. An Inform never creates a register item: a serial the register does not know is only
// listed as an unknown ONU (registered.go) for the owner to act on.

// identRank orders the IdentState values; "" (not tracked) is below all of them.
var identRank = map[string]int{
	"":                    0,
	store.IdentDiscovered: 1, store.IdentAuthorised: 2, store.IdentContacted: 3,
	store.IdentLinked: 4, store.IdentProvisioned: 5, store.IdentConfirmed: 6,
}

// identForward returns next when it is further along than cur, else cur (the state never goes back).
func identForward(cur, next string) string {
	if identRank[next] > identRank[cur] {
		return next
	}
	return cur
}

// Errors of Preregister.
var (
	ErrNoSerial    = errors.New("enter the serial number the box will report")
	ErrSerialTaken = errors.New("that serial number already belongs to another ONT in the register")
)

// bindIdentity runs inside the Inform's store update, after decide has stored the ONU row. A box that is allowed to be
// linked (stOK, stNew) and whose DeviceID serial is exactly an item's is bound to it: the ONU row gets EquipmentID and
// IdentLinked, the item gets BoundExact, BoundAt and the DeviceOUI / DeviceClass reported. A box that reached the ACS
// but is held (management MAC wait, unverified) only gets IdentContacted. A quarantined box, a second record of an
// ONT that already has one (v.noLink), and a serial the register does not know bind nothing. It returns the ONU row as
// stored.
func (s *Service) bindIdentity(d *store.Data, cur store.ONU, v verdict, in Inform, now time.Time) store.ONU {
	o, ok := d.ONUs[cur.ID]
	if !ok || v.noLink {
		return cur
	}
	switch v.state {
	case stOK, stNew, stMACWait, stUnverified:
	default:
		return cur
	}
	e, found := d.ONTByIdentity(in.OUI, in.ProductClass, in.Serial)
	if !found {
		return o // not the register's: nothing is bound (a registered-only ACS has listed it as unknown already)
	}
	for _, x := range d.ONUs {
		if x.ID != o.ID && x.EquipmentID == e.ID {
			return o // another record already is this item's box
		}
	}
	if o.EquipmentID != "" && o.EquipmentID != e.ID {
		return o // bound to another item (by the owner, say): the serial does not move it
	}
	next := store.IdentContacted
	if v.state == stOK || v.state == stNew {
		next = store.IdentLinked
	}
	// first contact is Contacted, then Linked: a row that had neither moves through both in this one update
	o.IdentState = identForward(identForward(o.IdentState, store.IdentContacted), next)
	if next == store.IdentLinked {
		o.EquipmentID = e.ID
	}
	d.ONUs[o.ID] = o
	if next != store.IdentLinked {
		return o
	}
	cls := cleanText(in.ProductClass)
	if e.BoundBy == store.BoundOwner {
		return o // the owner's own link stays as it is
	}
	if e.BoundBy != store.BoundExact || e.DeviceOUI != in.OUI || e.DeviceClass != cls {
		first := e.BoundBy == ""
		if e.BoundBy != store.BoundExact {
			e.BoundBy, e.BoundAt = store.BoundExact, now
		}
		e.DeviceOUI, e.DeviceClass, e.UpdatedAt = in.OUI, cls, now
		d.Equipment[e.ID] = e
		if first {
			ev := store.EquipmentEvent{ID: newONUID(), EquipmentID: e.ID, Kind: store.EqEvEdited, FromStatus: e.Status, ToStatus: e.Status, SiteID: e.SiteID,
				AccountID: e.AccountID, Note: "bound to the ONU that reported serial " + cleanText(in.Serial), Time: now}
			d.EquipmentEvents[ev.ID] = ev
		}
	}
	return o
}

// Preregister authorises a serial before the box has contacted the ACS: the owner enters the serial the box will report
// (and, when known, its OUI and product class) on an ONT of the register. The next Inform with that DeviceID finds the
// item (store.ONTByIdentity) and binds. A serial that is already the item's Serial, GPONSerial or TR069Serial needs no
// new field and only records the expected OUI / class. A box that was already seen (a discovered ONU row) moves to
// IdentAuthorised, never back. The caller has checked that the user is an owner.
func (s *Service) Preregister(by, ip, equipmentID, serial, oui, class string) (store.Equipment, error) {
	n := store.NormSerial(serial)
	if n == "" {
		return store.Equipment{}, ErrNoSerial
	}
	oui, class = strings.ToUpper(strings.TrimSpace(oui)), cleanText(class)
	var out store.Equipment
	err := s.st.Update(func(d *store.Data) error {
		now := s.now()
		e, ok := d.Equipment[equipmentID]
		if !ok {
			return ErrNoItem
		}
		if e.Kind != store.KindONT || e.Status == store.EqRetired {
			return ErrItemUnfit
		}
		own := n == store.NormSerial(e.Serial) || n == store.NormSerial(e.GPONSerial) || n == store.NormSerial(e.TR069Serial)
		if !own {
			if e.TR069Serial != "" {
				return ErrItemUnfit // it already expects another serial: the owner edits that one
			}
			for _, x := range d.Equipment {
				if x.ID != e.ID && x.Kind == store.KindONT && x.Status != store.EqRetired &&
					(store.NormSerial(x.Serial) == n || store.NormSerial(x.GPONSerial) == n || store.NormSerial(x.TR069Serial) == n) {
					return ErrSerialTaken
				}
			}
			e.TR069Serial = n
		}
		if oui != "" {
			e.DeviceOUI = oui
		}
		if class != "" {
			e.DeviceClass = class
		}
		e.UpdatedAt = now
		d.Equipment[e.ID] = e
		for _, o := range d.ONUs {
			if store.NormSerial(o.Serial) == n && o.IdentState != identForward(o.IdentState, store.IdentAuthorised) {
				o.IdentState = store.IdentAuthorised
				d.ONUs[o.ID] = o
			}
		}
		ev := store.EquipmentEvent{ID: newONUID(), EquipmentID: e.ID, Kind: store.EqEvEdited, FromStatus: e.Status, ToStatus: e.Status, SiteID: e.SiteID,
			AccountID: e.AccountID, Note: "serial " + n + " expected (preregistered)", Time: now}
		d.EquipmentEvents[ev.ID] = ev
		d.AddEvent(store.Event{Time: now, SiteID: e.SiteID, Kind: "audit", AccountID: e.AccountID, Actor: by, IP: ip,
			Msg: fmt.Sprintf("ONT %s (%s): serial %s preregistered, it binds when the box checks in", e.ID, nonEmpty(e.Serial, e.GPONSerial), n)})
		out = e
		return nil
	})
	return out, err
}
