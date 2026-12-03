package billing

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"ispbill/internal/store"
)

// ONU inventory flows. The equipment register already holds ONTs as serial + WAN MAC pairs; these functions make
// the ONU serial the identity of a house: assigning an ONU sets the house MAC from the pair, and a swap moves the
// house to another ONU in one step.

// ONTOfAccount is the ONT installed at a house.
func ONTOfAccount(d *store.Data, accountID string) (store.Equipment, bool) {
	var best store.Equipment
	found := false
	for _, e := range d.Equipment {
		if e.Kind == store.KindONT && e.AccountID == accountID && e.Status == store.EqInstalled {
			if !found || e.InstalledAt.After(best.InstalledAt) {
				best, found = e, true
			}
		}
	}
	return best, found
}

// installONTLocked puts an in-stock ONT at a house and, when it has a MAC, makes that the house MAC.
func (s *Service) installONTLocked(d *store.Data, equipID string, a store.Account, now time.Time) error {
	e, ok := d.Equipment[equipID]
	if !ok || e.Kind != store.KindONT {
		return ErrNotFound
	}
	if e.MAC == "" {
		return errors.New("this ONU has no WAN MAC in the register yet: add it first (the MAC the router sees, not the label's)")
	}
	if other, ok := d.AccountByMAC(e.MAC); ok && other.ID != a.ID {
		return duplicateMAC(d, other, a.ApartmentID) // says which house has it
	}
	if e.Status != store.EqInStock {
		return fmt.Errorf("this ONU is %s; only an ONU in stock can be given to a house", strings.ReplaceAll(e.Status, "_", " "))
	}
	if err := s.changeMACLocked(d, a.ID, e.MAC); err != nil {
		return err
	}
	from := e.Status
	e.AccountID, e.SiteID, e.Status, e.InstalledAt, e.UpdatedAt = a.ID, a.SiteID, store.EqInstalled, now, now
	d.Equipment[e.ID] = e
	addEqEvent(d, e, store.EqEvAssigned, from, e.Status, "", now)
	return nil
}

// SwapONU gives a house another ONU from the register. The old ONU leaves the house with oldStatus (returned unless
// the owner says in stock, faulty or retired): its ONU row is unlinked at once and a factory reset is queued for its
// next check-in, so it never carries the house's Wi-Fi away. The house MAC becomes the new ONU's WAN MAC and the
// router is updated; the new box gets the house's Wi-Fi on its first verified session.
func (s *Service) SwapONU(ctx context.Context, accountID, newEquipID, oldStatus, note string) error {
	switch oldStatus {
	case store.EqInStock, store.EqFaulty, store.EqReturned, store.EqRetired:
	case "":
		oldStatus = store.EqReturned
	default:
		return errors.New("the old ONU can go back in stock, or be faulty, returned or retired")
	}
	err := s.st.Update(func(d *store.Data) error {
		a, ok := d.Accounts[accountID]
		if !ok {
			return ErrNotFound
		}
		now := s.now()
		already := false
		if cur, ok := d.Equipment[newEquipID]; ok && cur.AccountID == accountID && cur.Status == store.EqInstalled {
			already = true
			if cur.MAC == "" {
				return errors.New("this ONU has no WAN MAC in the register yet: add it first (the MAC the router sees, not the label's)")
			}
		}
		changed := false
		for _, e := range d.Equipment {
			if e.Kind == store.KindONT && e.AccountID == accountID && e.Status == store.EqInstalled && e.ID != newEquipID {
				returnLocked(d, e.ID, e, oldStatus, note, now)
				changed = true
			}
		}
		if already {
			// Already the house's ONU: only the house MAC may need to follow it (never an ErrNoChange after a change).
			if !strings.EqualFold(a.MAC, d.Equipment[newEquipID].MAC) || a.MACConflict {
				if err := s.changeMACLocked(d, a.ID, d.Equipment[newEquipID].MAC); err != nil {
					return err
				}
				changed = true
			}
			if !changed {
				return store.ErrNoChange
			}
			return nil
		}
		return s.installONTLocked(d, newEquipID, a, now)
	})
	if err == nil || errors.Is(err, store.ErrNoChange) {
		s.runAccountSite(ctx, accountID)
	}
	return err
}

// UseReportedMAC trusts the WAN MAC an ONU reported over TR-069 over the register: the house's ONU in the register
// and the house get that MAC together. It is the one-click answer to a MAC mismatch warning. A house whose ONU is
// not in the register is refused (ErrHouseONUNotInRegister): the register is corrected first, never the house alone.
func (s *Service) UseReportedMAC(ctx context.Context, accountID, rawMAC string) error {
	mac, err := NormalizeMAC(rawMAC)
	if err != nil {
		return err
	}
	if s.isRouterMAC(mac) {
		return ErrRouterOwnMAC
	}
	err = s.st.Update(func(d *store.Data) error {
		a, ok := d.Accounts[accountID]
		if !ok {
			return ErrNotFound
		}
		e, ok := ONTOfAccount(d, accountID)
		if !ok {
			return ErrHouseONUNotInRegister
		}
		if err := oltMACLocked(d, mac); err != nil {
			return err
		}
		if err := onuMgmtMACLocked(d, mac); err != nil {
			return err
		}
		if err := uniqueRegisterMACLocked(d, e.ID, mac); err != nil {
			return err
		}
		if strings.EqualFold(e.MAC, mac) && strings.EqualFold(a.MAC, mac) {
			return store.ErrNoChange
		}
		if err := s.changeMACLocked(d, a.ID, mac); err != nil {
			return err
		}
		e.MAC, e.UpdatedAt = mac, s.now()
		d.Equipment[e.ID] = e
		addEqEvent(d, e, store.EqEvEdited, e.Status, e.Status, "WAN MAC set to the one the ONU reported: "+mac, s.now())
		return nil
	})
	if err == nil {
		s.runAccountSite(ctx, accountID)
	}
	return err
}
