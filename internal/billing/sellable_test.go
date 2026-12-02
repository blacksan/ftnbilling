package billing

import (
	"context"
	"errors"
	"testing"
	"time"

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
	// Priced at a router only: on sale there, so the step is done (the home page, which shows the
	// shared price list, still leaves it out: TestPlansOnSaleOnThePayAndHomePages).
	if err := e.st.Update(func(d *store.Data) error {
		s := d.Sites[e.site]
		s.PkgOverrides = map[string]store.PkgOverride{"free": {PriceKES: 30}}
		d.Sites[e.site] = s
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if !step() {
		t.Error("a plan priced at a router is on sale there")
	}
}

// A hand-recorded payment may be dated up to FutureSlack ahead (a clock a little fast), not later:
// later it would count in no money figure until that time.
func TestRecordManualRefusesAFutureTime(t *testing.T) {
	e := newEnv(t)
	a := e.flat(t, "Flat 3B", mac1)
	ctx := context.Background()
	if _, err := e.svc.RecordManual(ctx, ManualInput{AccountID: a.ID, TransCode: "FUT0000001", AmountKES: 50, PaidAt: e.now.Add(FutureSlack + time.Minute)}); !errors.Is(err, ErrPaidInFuture) {
		t.Fatalf("an hour and a minute ahead: %v", err)
	}
	if n := e.paymentCount(); n != 0 {
		t.Fatalf("%d payments stored", n)
	}
	if _, err := e.svc.RecordManual(ctx, ManualInput{AccountID: a.ID, TransCode: "FUT0000002", AmountKES: 50, PaidAt: e.now.Add(FutureSlack)}); err != nil {
		t.Fatalf("at the limit: %v", err)
	}
}

func (e *env) paymentCount() (n int) {
	e.st.View(func(d *store.Data) { n = len(d.Payments) })
	return
}

// A KES 0 plan cannot be ordered for money (a forged pay form would start a KES 0 prompt); a voucher
// for it still redeems and an admin can still grant it.
func TestZeroPricePlanOnlyByVoucherOrGrant(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	a := e.flat(t, "Flat 3B", mac1)
	free, err := e.svc.SavePackage(ctx, store.Package{Name: "Staff", DurationMin: 60, SpeedMbps: 5})
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range []string{"mpesa", "test", "kcbbuni"} {
		if _, err := e.svc.CreateOrder(OrderInput{AccountID: a.ID, PackageID: free.ID, Phone: "254712345678", Method: m}); err == nil {
			t.Errorf("%s order for a KES 0 plan accepted", m)
		}
	}
	_, vs, err := e.svc.GenerateVouchers(free.ID, "", 1)
	if err != nil {
		t.Fatal(err)
	}
	o, err := e.svc.CreateOrder(OrderInput{AccountID: a.ID, PackageID: free.ID, Method: "voucher", VoucherCode: vs[0].Code})
	if err != nil || o.AmountKES != 0 {
		t.Fatalf("voucher order: %+v %v", o, err)
	}
	if err := e.svc.ExtendAccount(ctx, a.ID, free.ID, "staff", false); err != nil {
		t.Fatalf("admin grant: %v", err)
	}
	if got := e.pkg("1 Day"); got.PriceKES > 0 {
		if _, err := e.svc.CreateOrder(OrderInput{AccountID: a.ID, PackageID: got.ID, Phone: "254712345678", Method: "mpesa"}); err != nil {
			t.Errorf("a priced plan must still be orderable: %v", err)
		}
	}
}
