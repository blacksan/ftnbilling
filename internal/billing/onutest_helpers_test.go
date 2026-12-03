package billing

import (
	"context"
	"strings"

	"ispbill/internal/store"
)

// The register rule in tests: a house's device is an ONU of the register. These helpers add the ONU with the MAC
// a test names (or use the one that has it) and choose it, as a person does. See package onutest for other packages.

func testONU(s *Service, mac string) (string, error) {
	if e, ok := s.ONTByMAC(mac); ok {
		if e.Status == store.EqReturned || e.Status == store.EqFaulty {
			// a box that came back (a closed house) is reset and put back in stock before it goes out again
			if err := s.ReturnEquipment(e.ID, store.EqInStock, "reset"); err != nil {
				return "", err
			}
		}
		return e.ID, nil
	}
	n, err := NormalizeMAC(mac)
	if err != nil {
		return "", err
	}
	e, err := s.SaveEquipment(EquipmentInput{Kind: store.KindONT, Serial: "T" + strings.ReplaceAll(n, ":", ""), MAC: n, Model: "test"})
	return e.ID, err
}

func testAcct(s *Service, in AccountInput) (store.Account, error) {
	if in.EquipmentID == "" && strings.TrimSpace(in.MAC) != "" {
		id, err := testONU(s, in.MAC)
		if err != nil {
			return store.Account{}, err
		}
		in.EquipmentID = id
	}
	return s.CreateAccount(in)
}

func testCust(s *Service, ctx context.Context, in AddCustomerInput) (store.Account, AccountRouterState, error) {
	if in.EquipmentID == "" && strings.TrimSpace(in.MAC) != "" {
		id, err := testONU(s, in.MAC)
		if err != nil {
			return store.Account{}, AccountRouterState{}, err
		}
		in.EquipmentID = id
	}
	return s.CreateCustomer(ctx, in)
}

func testFromDevice(s *Service, ctx context.Context, in DeviceAccountInput) (store.Account, error) {
	if in.EquipmentID == "" {
		if _, err := testONU(s, in.MAC); err != nil {
			return store.Account{}, err
		}
	}
	return s.CreateFromDevice(ctx, in)
}

func testChangeMAC(s *Service, ctx context.Context, accountID, mac string) error {
	id, err := testONU(s, mac)
	if err != nil {
		return err
	}
	return s.SwapONU(ctx, accountID, id, store.EqReturned, "test")
}
