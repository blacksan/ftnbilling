// Package onutest helps tests make houses under the register rule: a house's device is always an ONU of the
// register. Tests that used to type a MAC call these instead; they add the ONU to the register first (or use the
// one that has the MAC), then choose it, exactly as a person does.
package onutest

import (
	"context"
	"strings"

	"ispbill/internal/billing"
	"ispbill/internal/store"
)

// ONU is the register ONU whose WAN MAC is mac, added (in stock, serial "T" + the MAC's hex) when there is none.
func ONU(s *billing.Service, mac string) (string, error) {
	if e, ok := s.ONTByMAC(mac); ok {
		if e.Status == store.EqReturned || e.Status == store.EqFaulty {
			// a box that came back (a closed house) is reset and put back in stock before it goes out again
			if err := s.ReturnEquipment(e.ID, store.EqInStock, "reset"); err != nil {
				return "", err
			}
		}
		return e.ID, nil
	}
	n, err := billing.NormalizeMAC(mac)
	if err != nil {
		return "", err
	}
	e, err := s.SaveEquipment(billing.EquipmentInput{Kind: store.KindONT, Serial: "T" + strings.ReplaceAll(n, ":", ""), MAC: n, Model: "test"})
	return e.ID, err
}

// Account is CreateAccount with the ONU of in.MAC chosen from the register (added first when needed).
func Account(s *billing.Service, in billing.AccountInput) (store.Account, error) {
	if in.EquipmentID == "" && strings.TrimSpace(in.MAC) != "" {
		id, err := ONU(s, in.MAC)
		if err != nil {
			return store.Account{}, err
		}
		in.EquipmentID = id
	}
	return s.CreateAccount(in)
}

// Customer is CreateCustomer with the ONU of in.MAC chosen from the register.
func Customer(ctx context.Context, s *billing.Service, in billing.AddCustomerInput) (store.Account, billing.AccountRouterState, error) {
	if in.EquipmentID == "" && strings.TrimSpace(in.MAC) != "" {
		id, err := ONU(s, in.MAC)
		if err != nil {
			return store.Account{}, billing.AccountRouterState{}, err
		}
		in.EquipmentID = id
	}
	return s.CreateCustomer(ctx, in)
}

// ChangeMAC gives a house the ONU whose WAN MAC is mac (Replace the ONU; the old one is returned).
func ChangeMAC(ctx context.Context, s *billing.Service, accountID, mac string) error {
	id, err := ONU(s, mac)
	if err != nil {
		return err
	}
	return s.SwapONU(ctx, accountID, id, store.EqReturned, "test")
}
