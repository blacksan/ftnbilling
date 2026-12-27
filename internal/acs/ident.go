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
// A lease MAC never binds anything. The one exception is the MAC a box carries *inside its own reported serial*: some
// ONUs (e.g. V-SOL V2804N-Z) report a TR-069 SerialNumber that is neither their OLT GPON SN nor the serial the owner
// typed, but that embeds their label MAC (<prefix> + OUI + last 3 MAC bytes, e.g. "12345" + "68229F" + "127C87"). When
// such a serial does not match the register directly, that embedded MAC locates the one register ONT the owner already
// entered (by stock-take MAC, or by the tail of the ONT's GPON SN), the box binds to it, and the reported serial is
// stamped on the ONT so every later Inform is an exact match. This never creates a register item and never relaxes the
// trust gate: an Inform for a serial with no register ONT is only listed as an unknown ONU (registered.go).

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
	macBound := false
	if !found {
		// Serial did not match directly. Fall back to the one register ONT this box's serial points at by the MAC it
		// carries (see the package note): the box's self-reported identity, not a lease MAC, used only to locate an ONT
		// the owner already entered. On a bind below the reported serial is stamped so the next Inform matches directly.
		if em, ok := ontByEmbeddedMAC(d, in.OUI, in.Serial); ok {
			e, found, macBound = em, true, true
		}
	}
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
	changed, first := false, e.BoundBy == ""
	if e.BoundBy != store.BoundExact {
		e.BoundBy, e.BoundAt, changed = store.BoundExact, now, true
	}
	if e.DeviceOUI != in.OUI || e.DeviceClass != cls {
		e.DeviceOUI, e.DeviceClass, changed = in.OUI, cls, true
	}
	if macBound && store.NormSerial(e.TR069Serial) != store.NormSerial(in.Serial) {
		// remember the serial this box actually reports so the next Inform is a direct ONTByIdentity hit, not a re-match
		e.TR069Serial, changed = store.NormSerial(in.Serial), true
	}
	if changed {
		e.UpdatedAt = now
		d.Equipment[e.ID] = e
		if first {
			note := "bound to the ONU that reported serial " + cleanText(in.Serial)
			if macBound {
				note = "linked by its embedded MAC to the ONU reporting serial " + cleanText(in.Serial)
			}
			ev := store.EquipmentEvent{ID: newONUID(), EquipmentID: e.ID, Kind: store.EqEvEdited, FromStatus: e.Status, ToStatus: e.Status, SiteID: e.SiteID,
				AccountID: e.AccountID, Note: note, Time: now}
			d.EquipmentEvents[ev.ID] = ev
		}
	}
	return o
}

// matchEmbedded finds the register item of a box at its first contact when it reports another serial than the register has: a
// V-SOL ONU (GPON SN VSOL00127C87) informs as 1234568229F127C87, its label MAC with a prefix. The caller stamps the reported
// serial on the item once nothing else holds the box back. It is not taken on the box's own word: the router must have leased
// the address it calls from to that MAC or one next to it. An item that has a TR-069 serial or a device record already (the
// owner's link, or the box in service), or that was recorded with another OUI or product class, is not matched: the box is
// listed as unknown and the owner decides.
func matchEmbedded(d *store.Data, in Inform, lease leaseResult) (store.Equipment, bool) {
	mac := macFromSerial(in.OUI, in.Serial)
	if mac == "" || !lease.ok || !macNear(lease.mac, mac) {
		return store.Equipment{}, false
	}
	e, ok := ontByEmbeddedMAC(d, in.OUI, in.Serial)
	if !ok || e.TR069Serial != "" || e.DeviceOUI != "" && !strings.EqualFold(e.DeviceOUI, in.OUI) ||
		e.DeviceClass != "" && !strings.EqualFold(e.DeviceClass, cleanText(in.ProductClass)) {
		return store.Equipment{}, false
	}
	if _, taken := d.ONTBySerial(in.Serial); taken {
		return store.Equipment{}, false // the register has this serial, under another OUI or class
	}
	for _, o := range d.ONUs {
		if o.EquipmentID == e.ID {
			return store.Equipment{}, false
		}
		if x, ok := d.ONTBySerial(o.Serial); ok && x.ID == e.ID {
			return store.Equipment{}, false
		}
	}
	return e, true
}

// ontByEmbeddedMAC finds the one register ONT a V-SOL-style Inform points at when its serial did not match the register
// directly. The serial embeds the box's label MAC as its trailing OUI + 6 hex: that MAC is matched against the ONT's
// stock-take MAC (store.ONTByMAC), and, failing that, the trailing 6 hex (the last 3 MAC bytes) against the tail of the
// ONT's GPON SN — V-SOL GPON SNs end in those same 3 bytes (e.g. "VSOL00127C87"). It binds only on a single non-retired
// match; anything ambiguous returns false and the box stays an unknown ONU.
func ontByEmbeddedMAC(d *store.Data, oui, serial string) (store.Equipment, bool) {
	if mac := macFromSerial(oui, serial); mac != "" {
		if e, ok := d.ONTByMAC(mac); ok {
			return e, true
		}
	}
	tail := serialTail6(serial)
	if tail == "" {
		return store.Equipment{}, false
	}
	var hit store.Equipment
	n := 0
	for _, e := range d.Equipment {
		if e.Kind != store.KindONT || e.Status == store.EqRetired || e.GPONSerial == "" {
			continue
		}
		g := store.NormSerial(e.GPONSerial)
		if len(g) >= 6 && strings.EqualFold(g[len(g)-6:], tail) {
			hit, n = e, n+1
		}
	}
	if n == 1 {
		return hit, true
	}
	return store.Equipment{}, false
}

// macFromSerial returns the canonical label MAC a box embeds in its reported serial, or "". The serial's trailing 12 hex
// are the MAC, led by the Inform's OUI (e.g. OUI "68229F", serial "...68229F127C87" -> "68:22:9F:12:7C:87").
func macFromSerial(oui, serial string) string {
	o := strings.ToUpper(strings.TrimSpace(oui))
	s := strings.ToUpper(strings.TrimSpace(serial))
	if len(o) != 6 || len(s) < 12 {
		return ""
	}
	tail := s[len(s)-12:]
	if tail[:6] != o {
		return ""
	}
	mac, ok := store.CanonMAC(tail)
	if !ok {
		return ""
	}
	return mac
}

// serialTail6 returns the trailing 6 hex digits of a normalised serial (the last 3 MAC bytes), upper-cased, or "" when
// the serial is too short or does not end in 6 hex digits.
func serialTail6(serial string) string {
	s := strings.ToUpper(store.NormSerial(serial))
	if len(s) < 6 {
		return ""
	}
	t := s[len(s)-6:]
	for i := 0; i < len(t); i++ {
		c := t[i]
		if !(c >= '0' && c <= '9' || c >= 'A' && c <= 'F') {
			return ""
		}
	}
	return t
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
