package acs

import (
	"testing"

	"ispbill/internal/store"
)

// A V-SOL ONU's WANs use the label MAC + 1 and + 2: that is the ONU of the register, with nothing to warn about.
func TestWANMACsNextToTheLabelAreTheRegistersONU(t *testing.T) {
	const label = "68:22:9F:12:7C:87"
	neighbour := store.Equipment{ID: "e2", Kind: store.KindONT, Status: store.EqInstalled, MAC: "68:22:9F:12:7C:88"}
	for _, tc := range []struct {
		name  string
		macs  []string
		other bool
		warn  bool
	}{
		{"label+1 and +2", []string{"68:22:9F:12:7C:88", "68:22:9F:12:7C:89"}, false, false},
		{"the label itself", []string{label}, false, false},
		{"label+3", []string{"68:22:9F:12:7C:8A"}, false, true},
		{"below the label", []string{"68:22:9F:12:7C:86"}, false, true},
		{"another box", []string{"AA:BB:CC:00:11:22"}, false, true},
		{"label+1 is another ONU's label", []string{"68:22:9F:12:7C:88"}, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			d := &store.Data{Equipment: map[string]store.Equipment{"e1": {ID: "e1", Kind: store.KindONT, Status: store.EqInstalled, Serial: "SN1", MAC: label}}}
			if tc.other {
				d.Equipment["e2"] = neighbour
			}
			var v ONUView
			f.svc.inventoryView(d, store.ONU{Serial: "SN1", MACs: tc.macs}, &v)
			if got := len(v.Warnings) > 0; got != tc.warn {
				t.Fatalf("warnings: %v", v.Warnings)
			}
			if !tc.warn && len(v.UseMACs) != 0 {
				t.Fatalf("offers to replace the label MAC: %v", v.UseMACs)
			}
		})
	}
}
