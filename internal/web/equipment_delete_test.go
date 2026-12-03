package web_test

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"ispbill/internal/billing"
	"ispbill/internal/store"
)

func TestEquipmentDeleteOwnerOnlyWithPassword(t *testing.T) {
	a := newApp(t, false)
	a.adminPost(t, "/admin/equipment/save", url.Values{"kind": {"ont"}, "serial": {"ZTEGDEL0001"}, "mac": {"48:8F:5A:00:40:01"}, "model": {"F670L"}})
	var id string
	a.st.View(func(d *store.Data) {
		for _, e := range d.Equipment {
			if e.Serial == "ZTEGDEL0001" {
				id = e.ID
			}
		}
	})
	if id == "" {
		t.Fatal("equipment not saved")
	}
	has := func() (ok bool) {
		a.st.View(func(d *store.Data) { _, ok = d.Equipment[id] })
		return
	}
	// the owner's page has the button; an operator's does not and is refused
	if page := a.adminGet(t, "/admin/equipment/view?id="+id); !strings.Contains(page, `id="equipment-delete"`) {
		t.Error("the owner's page has no Delete button")
	}
	op := signIn(t, a.ts, a.srv, a.st, seedUser(t, a.srv, a.st, "olga", store.RoleOperator, longPW))
	keep := a.br
	a.br = op
	_, page := getAs(t, a, op, "/admin/equipment/view?id="+id)
	if strings.Contains(page, `id="equipment-delete"`) {
		t.Error("an operator sees the Delete button")
	}
	a.admin("POST", "/admin/equipment/delete", url.Values{"id": {id}, "current_password": {longPW}}) // refused for an operator
	a.br = keep
	if !has() {
		t.Fatal("an operator deleted equipment")
	}
	// the owner needs the password
	a.adminPost(t, "/admin/equipment/delete", url.Values{"id": {id}, "current_password": {"wrong-password"}})
	if !has() {
		t.Fatal("deleted with a wrong password")
	}
	loc := a.adminPost(t, "/admin/equipment/delete", url.Values{"id": {id}, "current_password": {a.owner.Pass}})
	if has() || !strings.Contains(loc, "Deleted") || !strings.Contains(loc, "OLT") {
		t.Fatalf("not deleted: %s", loc)
	}
	// an unknown id is an error message, not a crash
	if loc := a.adminPost(t, "/admin/equipment/delete", url.Values{"id": {"nope"}, "current_password": {a.owner.Pass}}); !strings.Contains(loc, "Error") {
		t.Fatalf("unknown id: %s", loc)
	}
}

// Deleting a placed ONU purges the OLT (de-authorised by serial), the ACS and billing, and says what each did; an OLT that
// refuses is reported and does not keep the billing record.
func TestEquipmentDeletePurgesOLTAndReportsEachSystem(t *testing.T) {
	o := newOLTRig(t)
	o.f.SetRunning("vlan 100\n" + "interface gpon 0/1\n  onu add 3 profile default sn VSOL00000001\n")
	p := "/olts/" + o.id
	if g := o.call(o.owner.Access, "PUT", p+"/provisioning", map[string]any{"enabled": true, "dialect_checked": true, "password": o.ownerW.Pass}, nil); g.Status != 200 {
		t.Fatalf("provisioning: %d %s", g.Status, g.Raw)
	}
	mk := func(serial, mac string) string {
		t.Helper()
		e, err := o.svc.SaveEquipment(billing.EquipmentInput{Kind: "ont", Serial: serial, GPONSerial: serial, MAC: mac, SetPlacement: true, OLTID: o.id, PONPort: 1})
		if err != nil {
			t.Fatal(err)
		}
		return e.ID
	}
	id := mk("VSOL00000001", "48:8F:5A:00:50:01")
	ob := signIn(t, o.ts, o.srv, o.st, o.ownerW)
	cl := &http.Client{CheckRedirect: noRedirect}
	del := func(id string) string {
		t.Helper()
		resp := ob.Do(cl, o.ts.URL, "POST", "/admin/equipment/delete", url.Values{"id": {id}, "current_password": {o.ownerW.Pass}})
		resp.Body.Close()
		loc, _ := url.QueryUnescape(resp.Header.Get("Location"))
		return loc
	}
	has := func(id string) (ok bool) {
		o.st.View(func(d *store.Data) { _, ok = d.Equipment[id] })
		return
	}
	loc := del(id)
	if has(id) || !strings.Contains(loc, "billing ✓") || !strings.Contains(loc, "OLT ✓") || !strings.Contains(loc, "ACS") {
		t.Fatalf("flash: %s", loc)
	}
	for end := time.Now().Add(60 * time.Second); time.Now().Before(end) && o.svc2.JobStatus(o.id).Running; time.Sleep(25 * time.Millisecond) {
	}
	if !strings.Contains(strings.Join(o.f.Lines(), "\n"), "no onu 3") {
		t.Fatal("the ONU was not de-authorised on the OLT")
	}
	// the OLT refuses (provisioning off): billing is still deleted and the flash says what to do by hand
	if err := o.svc2.SetProvisioning(o.id, false, "test"); err != nil {
		t.Fatal(err)
	}
	o.f.SetRunning("vlan 100\n" + "interface gpon 0/1\n  onu add 4 profile default sn VSOL00000002\n")
	id2 := mk("VSOL00000002", "48:8F:5A:00:50:02")
	loc = del(id2)
	if has(id2) || !strings.Contains(loc, "billing ✓") || !strings.Contains(loc, "OLT ✗") || !strings.Contains(loc, "no onu") {
		t.Fatalf("flash: %s", loc)
	}
}
