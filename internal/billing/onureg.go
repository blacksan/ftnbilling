package billing

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	"ispbill/internal/store"
)

// The register rule: all equipment is entered in the register first. A house's MAC is always the WAN MAC of an ONU
// (kind ont) of the register that is installed at that house, and an ONU is installed only at a live house whose
// MAC is its WAN MAC. Nobody types a MAC onto a house: the ONU is chosen from the register (searchable by serial
// or MAC), and a wrong MAC is corrected on the ONU in the register, which carries the house with it.

var (
	// ErrChooseONU: a house is made, or given another device, only by choosing the ONU from the register.
	ErrChooseONU = errors.New("Choose the ONU from the register. If it is not there yet, add it to the register first.")
	// ErrONUNotInRegister: a device seen on a router (or reported) is not an ONU of the register that can be given
	// to a house.
	ErrONUNotInRegister = errors.New("This device is not an ONU in stock in the register. Add it to the register first, then give it to a house.")
	// ErrHouseONUNotInRegister: the house's ONU must be in the register before its MAC can change.
	ErrHouseONUNotInRegister = errors.New("This house's ONU is not in the register. Add it to the register first (Add it to the register on the subscriber page).")
)

// ONUChoice is one ONU the chooser offers: in stock, kind ont, with a WAN MAC.
type ONUChoice struct {
	store.Equipment
	ApartmentIDs []string // the apartments its PON port serves (empty when it is not placed)
}

// MatchONU says whether an ONU matches a chooser search: part of its serial (any of its serials), MAC or model,
// case-insensitive; a MAC part matches with or without separators.
func MatchONU(e store.Equipment, q string) bool {
	q = strings.TrimSpace(q)
	if q == "" {
		return true
	}
	if store.ContainsFold(e.Serial, q) || store.ContainsFold(e.GPONSerial, q) || store.ContainsFold(e.TR069Serial, q) ||
		store.ContainsFold(e.MAC, q) || store.ContainsFold(e.Model, q) {
		return true
	}
	hex := macHexOnly(q)
	return hex != "" && len(hex) == len(strings.Map(dropSep, q)) && strings.Contains(macHexOnly(e.MAC), hex)
}

func dropSep(r rune) rune {
	if r == ':' || r == '-' || r == '.' || r == ' ' {
		return -1
	}
	return r
}

// macHexOnly is the hex digits of a MAC (or of a search for one), upper case.
func macHexOnly(s string) string {
	var b strings.Builder
	for _, r := range strings.ToUpper(s) {
		if (r >= '0' && r <= '9') || (r >= 'A' && r <= 'F') {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// ONUStock lists the ONUs that can be given to a house (in stock, kind ont, with a WAN MAC), filtered by q (see
// MatchONU), sorted by serial.
func (s *Service) ONUStock(q string) []ONUChoice {
	var out []ONUChoice
	s.st.View(func(d *store.Data) {
		for _, e := range d.Equipment {
			if e.Kind == store.KindONT && e.Status == store.EqInStock && e.MAC != "" && MatchONU(e, q) {
				out = append(out, ONUChoice{e, ONUApartmentIDs(d, e)})
			}
		}
	})
	sort.Slice(out, func(i, j int) bool {
		if out[i].Serial != out[j].Serial {
			return out[i].Serial < out[j].Serial
		}
		return out[i].ID < out[j].ID
	})
	return out
}

// ONTByMAC is the live register ONT with that WAN MAC (an in-stock one first).
func (s *Service) ONTByMAC(raw string) (store.Equipment, bool) {
	mac, err := NormalizeMAC(raw)
	if err != nil {
		return store.Equipment{}, false
	}
	var e store.Equipment
	var ok bool
	s.st.View(func(d *store.Data) { e, ok = d.ONTByMAC(mac) })
	return e, ok
}

// DeviceONU is the register ONU a device seen on a router is (whatever its status: giving it to a house then says
// who has it). A router's or an OLT's MAC is refused as such; a MAC the register does not know is ErrONUNotInRegister.
func (s *Service) DeviceONU(raw string) (store.Equipment, error) {
	mac, err := NormalizeMAC(raw)
	if err != nil {
		return store.Equipment{}, err
	}
	if s.isRouterMAC(mac) {
		return store.Equipment{}, ErrRouterOwnMAC
	}
	var e store.Equipment
	var ok bool
	s.st.View(func(d *store.Data) {
		if err = oltMACLocked(d, mac); err == nil {
			e, ok = d.ONTByMAC(mac)
		}
	})
	if err != nil {
		return store.Equipment{}, err
	}
	if !ok {
		return store.Equipment{}, ErrONUNotInRegister
	}
	return e, nil
}

// stockONTForMACLocked is the in-stock register ONT whose WAN MAC is mac: the ONU a device seen on a router is.
func stockONTForMACLocked(d *store.Data, mac string) (store.Equipment, bool) {
	e, ok := d.ONTByMAC(mac)
	if !ok || e.Status != store.EqInStock {
		return store.Equipment{}, false
	}
	return e, true
}

// followAccountSiteLocked keeps the router of the equipment installed at a house the house's router (after a move).
func followAccountSiteLocked(d *store.Data, a store.Account) {
	for k, e := range d.Equipment {
		if e.AccountID == a.ID && e.Status == store.EqInstalled && e.SiteID != a.SiteID {
			e.SiteID = a.SiteID
			d.Equipment[k] = e
		}
	}
}

// ---- what is wrong with a house's ONU ----------------------------------------------------------------------------

// House ONU issues: why a house's MAC is not the WAN MAC of an ONU of the register installed at the house.
const (
	HouseONUMissing      = "missing"       // no ONU of the register has the house's MAC
	HouseONUElsewhere    = "elsewhere"     // the ONU with this MAC is installed at another house
	HouseONUNotInstalled = "not_installed" // the ONU with this MAC is in the register but not installed (in stock, returned or faulty)
	HouseONUMismatch     = "mismatch"      // an ONU is installed at the house but the register has another WAN MAC for it
)

// HouseONUIssue is a house whose ONU is not (rightly) in the register.
type HouseONUIssue struct {
	Kind      string
	Account   store.Account
	ONU       store.Equipment // the register ONU with the house's MAC (elsewhere, not_installed)
	OtherCode string          // elsewhere: the account code of the house it is installed at
	OtherUnit string
}

// Text says the issue in one line for the subscriber page.
func (h HouseONUIssue) Text() string {
	switch h.Kind {
	case HouseONUElsewhere:
		return fmt.Sprintf("This house's MAC is the WAN MAC of ONU %s, which the register has at house %s (%s). Check which house really has it.", h.ONU.Serial, h.OtherUnit, h.OtherCode)
	case HouseONUNotInstalled:
		return fmt.Sprintf("This house's ONU %s is in the register but marked %s. Install it at this house.", h.ONU.Serial, strings.ReplaceAll(h.ONU.Status, "_", " "))
	case HouseONUMismatch:
		if h.ONU.MAC == "" {
			return fmt.Sprintf("ONU %s is installed at this house, but the register has no WAN MAC for it; the house uses %s. The house keeps working. Enter %s as the WAN MAC on the ONU in the register if that is its MAC; if the house has another box, use Replace the ONU.", h.ONU.Serial, h.Account.MAC, h.Account.MAC)
		}
		return fmt.Sprintf("ONU %s is installed at this house, but the register has its WAN MAC as %s while the house uses %s. The house keeps working. If %s is right, correct the WAN MAC on the ONU in the register; if the house has another box, use Replace the ONU.", h.ONU.Serial, h.ONU.MAC, h.Account.MAC, h.Account.MAC)
	}
	return "Add it to the register with its serial: the house keeps working meanwhile."
}

// houseONUIssueLocked: what is wrong with a house's ONU, if anything.
func houseONUIssueLocked(d *store.Data, a store.Account) (HouseONUIssue, bool) {
	if a.MAC == "" {
		return HouseONUIssue{}, false
	}
	for _, e := range d.Equipment {
		if e.Kind == store.KindONT && e.Status == store.EqInstalled && e.AccountID == a.ID && strings.EqualFold(e.MAC, a.MAC) {
			return HouseONUIssue{}, false
		}
	}
	// An ONU the register has at this house under another WAN MAC (a MAC typed on the house after the ONU was
	// installed, before the register rule): which one is right is the owner's call, nothing is changed for it.
	if e, ok := ONTOfAccount(d, a.ID); ok {
		// The house was saved with the MAC the router saw, which is the label's plus one or two: the same ONU.
		if _, other := d.ONTByMAC(a.MAC); !other && store.IsWANMACOf(e.MAC, a.MAC) {
			return HouseONUIssue{}, false
		}
		return HouseONUIssue{Kind: HouseONUMismatch, Account: a, ONU: e}, true
	}
	var at store.Equipment
	found := false
	for _, e := range d.Equipment {
		if e.Kind != store.KindONT || e.Status == store.EqRetired || !strings.EqualFold(e.MAC, a.MAC) {
			continue
		}
		if !found || e.Status == store.EqInstalled {
			at, found = e, true
		}
	}
	switch {
	case !found:
		return HouseONUIssue{Kind: HouseONUMissing, Account: a}, true
	case at.Status == store.EqInstalled && at.AccountID != "" && at.AccountID != a.ID:
		h := HouseONUIssue{Kind: HouseONUElsewhere, Account: a, ONU: at}
		if o, ok := d.AnyAccount(at.AccountID); ok {
			h.OtherCode, h.OtherUnit = o.Code, firstNonEmpty(o.Unit, o.Flat)
		}
		return h, true
	}
	return HouseONUIssue{Kind: HouseONUNotInstalled, Account: a, ONU: at}, true
}

// HouseONUIssueOf is the issue of one house (ok false: its ONU is right).
func (s *Service) HouseONUIssueOf(accountID string) (HouseONUIssue, bool) {
	var h HouseONUIssue
	var ok bool
	s.st.View(func(d *store.Data) {
		if a, found := d.Accounts[accountID]; found {
			h, ok = houseONUIssueLocked(d, a)
		}
	})
	return h, ok
}

// HouseONUIssues lists the houses (on routers siteOK accepts; nil = all) whose ONU is not rightly in the register.
func (s *Service) HouseONUIssues(siteOK func(string) bool) []HouseONUIssue {
	var out []HouseONUIssue
	s.st.View(func(d *store.Data) {
		for _, a := range d.AccountList() {
			if siteOK != nil && !siteOK(a.SiteID) {
				continue
			}
			if h, ok := houseONUIssueLocked(d, a); ok {
				out = append(out, h)
			}
		}
	})
	return out
}

// InstallHouseONU installs at a house the register ONU whose WAN MAC is the house's MAC (the to-do "Install it at
// this house" for an ONU that is in the register but not installed).
func (s *Service) InstallHouseONU(ctx context.Context, accountID string) error {
	err := s.st.Update(func(d *store.Data) error {
		a, ok := d.Accounts[accountID]
		if !ok {
			return ErrNotFound
		}
		h, bad := houseONUIssueLocked(d, a)
		if !bad {
			return store.ErrNoChange
		}
		if h.Kind != HouseONUNotInstalled {
			return errors.New(h.Text())
		}
		e := h.ONU
		now := s.now()
		from := e.Status
		if e.Status == store.EqFaulty {
			d.ClearMACTrust(e.Serial, e.GPONSerial, e.TR069Serial)
		}
		e.AccountID, e.SiteID, e.Status, e.InstalledAt, e.UpdatedAt = a.ID, a.SiteID, store.EqInstalled, now, now
		d.Equipment[e.ID] = e
		addEqEvent(d, e, store.EqEvAssigned, from, e.Status, "installed at the house that has its MAC", now)
		return nil
	})
	if err == nil {
		s.runAccountSite(ctx, accountID)
	}
	return err
}

// ---- the startup repair ------------------------------------------------------------------------------------------

// RepairReport says what RepairHouseONUs did. Every list holds plain-words lines for the log.
type RepairReport struct {
	Matched   []string // (a) an in-stock ONU with the house's MAC is now installed there
	Relinked  []string // an installed ONU with no (right) house is now installed at the house that has its MAC
	Restocked []string // an installed ONU with no house of its MAC is back in stock
	Elsewhere []string // (b) the ONU with the house's MAC is installed at another house: left for the owner
	Missing   []string // (c) no register ONU has the house's MAC: the house keeps working, flagged
	Mismatch  []string // an ONU is installed at a live house whose MAC is not its WAN MAC: left for the owner
	Other     []string // the ONU with the house's MAC is returned or faulty: left for the owner
}

// Changed: did the repair change the register?
func (r RepairReport) Changed() bool { return len(r.Matched)+len(r.Relinked)+len(r.Restocked) > 0 }

// RepairHouseONUs brings existing data under the register rule. It runs once at every start and is idempotent:
//
//   - an installed ONU whose house is gone (no account, a closed account) or whose house's MAC is not its WAN MAC is
//     installed at the one live house whose MAC is its WAN MAC (when that house has no right ONU yet); else, when it
//     is at a live house (whose MAC differs), it is left there and flagged (HouseONUMismatch: the box may well be
//     serving that house); else it goes back in stock with a note;
//   - (a) a house whose MAC is the WAN MAC of an in-stock ONU gets that ONU installed ("matched by MAC during repair");
//   - (b) a house whose MAC is the WAN MAC of an ONU installed at another house is left as it is, for the owner;
//   - (c) a house whose MAC no register ONU has keeps working and is flagged (HouseONUIssues).
func (s *Service) RepairHouseONUs() (RepairReport, error) {
	var rep RepairReport
	err := s.st.Update(func(d *store.Data) error {
		rep = RepairReport{}
		now := s.now()
		right := func(e store.Equipment) bool {
			a, ok := d.Accounts[e.AccountID]
			return ok && e.AccountID != "" && e.MAC != "" && strings.EqualFold(a.MAC, e.MAC)
		}
		hasRightONU := func(accountID string) bool {
			for _, o := range d.Equipment {
				if o.Kind == store.KindONT && o.Status == store.EqInstalled && o.AccountID == accountID && right(o) {
					return true
				}
			}
			return false
		}
		install := func(e store.Equipment, a store.Account, note string) {
			from := e.Status
			e.AccountID, e.SiteID, e.Status, e.UpdatedAt = a.ID, a.SiteID, store.EqInstalled, now
			if e.InstalledAt.IsZero() || from != store.EqInstalled {
				e.InstalledAt = now
			}
			d.Equipment[e.ID] = e
			addEqEvent(d, e, store.EqEvAssigned, from, e.Status, note, now)
		}
		// 1. installed ONUs with no right house
		ids := make([]string, 0, len(d.Equipment))
		for id := range d.Equipment {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		for _, id := range ids {
			e := d.Equipment[id]
			if e.Kind != store.KindONT || e.Status != store.EqInstalled || right(e) {
				continue
			}
			var match []store.Account
			if e.MAC != "" {
				for _, a := range d.Accounts {
					if strings.EqualFold(a.MAC, e.MAC) {
						match = append(match, a)
					}
				}
			}
			if len(match) == 1 && !hasRightONU(match[0].ID) {
				a := match[0]
				install(e, a, "matched by MAC during repair")
				rep.Relinked = append(rep.Relinked, fmt.Sprintf("ONU %s installed at house %s (%s): its WAN MAC %s is that house's MAC", e.Serial, a.Unit, a.Code, e.MAC))
				continue
			}
			if _, live := d.Accounts[e.AccountID]; live && e.AccountID != "" {
				continue // at a live house under another MAC: flagged below, never taken off a house that may be using it
			}
			was := "no house"
			if a, ok := d.AnyAccount(e.AccountID); ok && e.AccountID != "" {
				was = "house " + firstNonEmpty(a.Unit, a.Flat) + " (" + a.Code + ")"
			}
			// Only the register row changes: the box's TR-069 link and trusted MAC are left alone (it may well be at a
			// house; the owner installs it from the subscriber page's to-do).
			addEqEvent(d, e, store.EqEvUnassigned, e.Status, store.EqInStock, "repair: installed at "+was+" whose MAC is not its WAN MAC; back in stock", now)
			e.AccountID, e.SiteID, e.Status, e.UpdatedAt = "", "", store.EqInStock, now
			d.Equipment[id] = e
			rep.Restocked = append(rep.Restocked, fmt.Sprintf("ONU %s (WAN MAC %s) was installed at %s: back in stock", e.Serial, e.MAC, was))
		}
		// 2. every house
		for _, a := range d.AccountList() {
			if a.MAC == "" || hasRightONU(a.ID) {
				continue
			}
			h, bad := houseONUIssueLocked(d, a)
			if !bad {
				continue
			}
			where := fmt.Sprintf("house %s (%s), MAC %s", firstNonEmpty(a.Unit, a.Flat), a.Code, a.MAC)
			switch {
			case h.Kind == HouseONUNotInstalled && h.ONU.Status == store.EqInStock:
				install(h.ONU, a, "matched by MAC during repair")
				rep.Matched = append(rep.Matched, fmt.Sprintf("%s: ONU %s installed", where, h.ONU.Serial))
			case h.Kind == HouseONUNotInstalled:
				rep.Other = append(rep.Other, fmt.Sprintf("%s: ONU %s with this MAC is %s", where, h.ONU.Serial, strings.ReplaceAll(h.ONU.Status, "_", " ")))
			case h.Kind == HouseONUMismatch:
				rep.Mismatch = append(rep.Mismatch, fmt.Sprintf("%s: ONU %s is installed here with WAN MAC %s in the register", where, h.ONU.Serial, h.ONU.MAC))
			case h.Kind == HouseONUElsewhere:
				rep.Elsewhere = append(rep.Elsewhere, fmt.Sprintf("%s: ONU %s with this MAC is installed at house %s (%s)", where, h.ONU.Serial, h.OtherUnit, h.OtherCode))
			default:
				rep.Missing = append(rep.Missing, where+": no ONU of the register has this MAC")
			}
		}
		if !rep.Changed() {
			return store.ErrNoChange
		}
		return nil
	})
	if errors.Is(err, store.ErrNoChange) {
		err = nil
	}
	for _, l := range rep.Matched {
		s.log.Info("register repair: matched by MAC", "what", l)
	}
	for _, l := range rep.Relinked {
		s.log.Info("register repair: ONU linked to its house", "what", l)
	}
	for _, l := range rep.Restocked {
		s.log.Warn("register repair: ONU back in stock", "what", l)
	}
	for _, l := range rep.Elsewhere {
		s.log.Warn("register repair: left for the owner", "what", l)
	}
	for _, l := range rep.Mismatch {
		s.log.Warn("register repair: ONU MAC differs from its house's, left for the owner", "what", l)
	}
	for _, l := range append(append([]string{}, rep.Missing...), rep.Other...) {
		s.log.Warn("register repair: house ONU not in the register", "what", l)
	}
	return rep, err
}
