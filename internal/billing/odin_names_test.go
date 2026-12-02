package billing

import (
	"strings"
	"testing"

	"ispbill/internal/routeros"
	"ispbill/internal/store"
)

// After the rename the reconcile writes Odin names (odin-dhcp leases, odin-<code> queues, the odin-suspended
// list, odin:acct: comments), and it writes nothing at all to a router that still carries the names of before
// the rename: such a router has no v5 layout under the current names until its setup is run again.
func TestReconcileUsesOdinNamesAndLeavesALegacyRouterAlone(t *testing.T) {
	e := newEnv(t)
	e.ipoe(t, store.AccessIPoE)
	a := e.flat(t, "Flat 1", macA)
	e.flat(t, "Flat 2", macB2)
	e.payAt(t, a, "1 Day")
	if run := e.reconcile(t); run.Failed != 0 || run.Waiting {
		t.Fatalf("%+v", run)
	}
	for _, path := range []string{"/ip/dhcp-server/lease", "/queue/simple", "/ip/firewall/address-list"} {
		for _, r := range e.rt.Table(path) {
			for k, v := range r {
				if strings.Contains(v, "ftn") {
					t.Errorf("%s %s=%q: a name of before the rename", path, k, v)
				}
			}
		}
	}
	if r := find(t, e.rt.Table("/queue/simple"), "name", "odin-"+a.Code); !strings.HasPrefix(r["comment"], "odin:acct:"+a.Code) {
		t.Errorf("queue %v", r)
	}
	if !HasLegacyLayout([]routeros.Row{{"name": CustomerBridgeName, "comment": "ftn: customer bridge"}}) ||
		HasLegacyLayout([]routeros.Row{{"name": CustomerBridgeName, "comment": CustomerBridgeComment}}) {
		t.Fatal("HasLegacyLayout")
	}

	// A router built before the rename: ftn-dhcp and the "ftn: customer bridge".
	legacy := routeros.NewMock()
	legacy.SeedRow("/ip/dhcp-server", routeros.Row{"name": "ftn-dhcp", "interface": "br-customers", "disabled": "false"})
	legacy.SeedRow("/interface/bridge", routeros.Row{"name": CustomerBridgeName, "comment": "ftn: customer bridge"})
	legacy.SeedRow("/queue/simple", routeros.Row{"name": "ftn-" + a.Code, "target": "10.5.50.60/32", "comment": "ftn:acct:" + a.Code})
	e.rt, e.routers[e.site] = legacy, legacy
	legacy.ResetWrites()
	run, err := e.svc.ReconcileSite(t.Context(), e.site)
	if err != nil && !run.Waiting {
		t.Fatalf("reconcile on a legacy router: %v %+v", err, run)
	}
	if !run.Waiting || legacy.Writes() != 0 {
		t.Fatalf("a legacy router was written to: waiting %v, %d writes", run.Waiting, legacy.Writes())
	}
}
