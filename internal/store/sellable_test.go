package store

import (
	"reflect"
	"testing"
)

func TestActiveAndSellablePackages(t *testing.T) {
	d := &Data{Packages: map[string]Package{
		"h": {ID: "h", Name: "Hour", PriceKES: 10, Sort: 1},
		"d": {ID: "d", Name: "Day", PriceKES: 50, Sort: 2},
		"w": {ID: "w", Name: "Week", PriceKES: 250, Sort: 3, Disabled: true},
		"z": {ID: "z", Name: "Staff", PriceKES: 0, Sort: 4},
		"x": {ID: "x", Name: "Old", PriceKES: 5, Sort: 5, Deleted: true, Disabled: true},
		"y": {ID: "y", Name: "Odd", PriceKES: 6, Sort: 6, Deleted: true}, // deleted, never disabled
		"m": {ID: "m", Name: "Month", PriceKES: 2000, Sort: 7},
	}, Sites: map[string]Site{
		"s1": {ID: "s1", PkgOverrides: map[string]PkgOverride{"h": {PriceKES: 30}, "d": {Hidden: true}, "z": {PriceKES: 15}, "w": {PriceKES: 99}}},
	}}
	ids := func(ps []Package) (out []string) {
		for _, p := range ps {
			out = append(out, p.ID+":"+itoa(p.PriceKES))
		}
		return
	}
	for _, c := range []struct {
		site             string
		active, sellable []string
	}{
		{"", []string{"h:10", "d:50", "z:0", "m:2000"}, []string{"h:10", "d:50", "m:2000"}},
		// at s1: Hour at 30, Day hidden, Week still disabled whatever its price, Staff priced 15 there
		{"s1", []string{"h:30", "z:15", "m:2000"}, []string{"h:30", "z:15", "m:2000"}},
		{"unknown", []string{"h:10", "d:50", "z:0", "m:2000"}, []string{"h:10", "d:50", "m:2000"}},
	} {
		if got := ids(d.ActivePackages(c.site)); !reflect.DeepEqual(got, c.active) {
			t.Errorf("active %q: %v, want %v", c.site, got, c.active)
		}
		if got := ids(d.SellablePackages(c.site)); !reflect.DeepEqual(got, c.sellable) {
			t.Errorf("sellable %q: %v, want %v", c.site, got, c.sellable)
		}
	}
}
