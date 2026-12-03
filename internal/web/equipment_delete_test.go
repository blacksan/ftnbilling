package web_test

import (
	"net/url"
	"strings"
	"testing"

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
	if r := a.admin("POST", "/admin/equipment/delete", url.Values{"id": {id}, "current_password": {longPW}}); r.StatusCode == 303 && !strings.Contains(r.Header.Get("Location"), "only+an+owner") && !strings.Contains(r.Header.Get("Location"), "only%20an%20owner") {
		t.Errorf("operator post: %d %s", r.StatusCode, r.Header.Get("Location"))
	}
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
