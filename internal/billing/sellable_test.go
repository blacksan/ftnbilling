package billing

import (
	"context"
	"testing"

	"ispbill/internal/store"
)

// A KES 0 plan can be saved enabled (an admin grant or voucher plan), never collides on price with
// another one (Paybill matches by amount and nobody pays KES 0), and a deleted plan collides with nothing.
func TestZeroPriceAndDeletedPlansNeverCollide(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	for _, n := range []string{"Staff", "Guest"} {
		if _, err := e.svc.SavePackage(ctx, store.Package{Name: n, DurationMin: 60, SpeedMbps: 5}); err != nil {
			t.Fatalf("%s at KES 0: %v", n, err)
		}
	}
	if p := e.pkg("Staff"); p.Disabled || p.PriceKES != 0 {
		t.Fatalf("saved as %+v", p)
	}
	spare, err := e.svc.SavePackage(ctx, store.Package{Name: "Spare", DurationMin: 60, SpeedMbps: 3, PriceKES: 77})
	if err != nil {
		t.Fatal(err)
	}
	if err := e.svc.DeletePackage(ctx, spare.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.SavePackage(ctx, store.Package{Name: "Spare 2", DurationMin: 60, SpeedMbps: 3, PriceKES: 77}); err != nil {
		t.Fatalf("a deleted plan's price is free again: %v", err)
	}
}

// The setup step "Create your first plan" is done once a plan is on sale.
func TestFirstPlanStepNeedsAPlanOnSale(t *testing.T) {
	e := newEnv(t)
	step := func() bool {
		for _, s := range e.svc.Overview(OverviewInput{}).Setup.Steps {
			if s.Key == "first_plan" {
				return s.Done
			}
		}
		t.Fatal("no first_plan step")
		return false
	}
	if !step() {
		t.Fatal("seeded plans are on sale")
	}
	if err := e.st.Update(func(d *store.Data) error {
		for id, p := range d.Packages {
			p.Disabled = true
			d.Packages[id] = p
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if step() {
		t.Fatal("every plan is disabled")
	}
	if err := e.st.Update(func(d *store.Data) error {
		d.Packages["free"] = store.Package{ID: "free", Name: "Staff", Slug: "staff", DurationMin: 60, SpeedMbps: 5, Sort: 1}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if step() {
		t.Error("a KES 0 plan alone is not a plan on sale")
	}
}
