package billing

import (
	"testing"

	"ispbill/internal/store"
)

// A house saved with the MAC the router saw (label + 1) has the ONU the register has under its label MAC.
func TestHouseMACNextToTheLabelIsNoIssue(t *testing.T) {
	for _, tc := range []struct {
		house     string
		neighbour string
		issue     bool
	}{
		{"68:22:9F:12:7C:87", "", false},
		{"68:22:9F:12:7C:88", "", false},
		{"68:22:9F:12:7C:89", "", false},
		{"68:22:9F:12:7C:8A", "", true},
		{"68:22:9F:12:7C:86", "", true},
		{"68:22:9F:12:7C:88", "68:22:9F:12:7C:88", true}, // another ONU's label
	} {
		a := store.Account{ID: "a1", MAC: tc.house}
		d := &store.Data{Accounts: map[string]store.Account{"a1": a}, Equipment: map[string]store.Equipment{
			"e1": {ID: "e1", Kind: store.KindONT, Status: store.EqInstalled, AccountID: "a1", Serial: "SN1", MAC: "68:22:9F:12:7C:87"}}}
		if tc.neighbour != "" {
			d.Equipment["e2"] = store.Equipment{ID: "e2", Kind: store.KindONT, Status: store.EqInStock, Serial: "SN2", MAC: tc.neighbour}
		}
		if h, got := houseONUIssueLocked(d, a); got != tc.issue {
			t.Errorf("house %s, neighbour %q: issue %v (%s)", tc.house, tc.neighbour, got, h.Kind)
		}
	}
}
