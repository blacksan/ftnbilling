package ident

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"ispbill/internal/acs"
	"ispbill/internal/store"
)

var t0 = time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

func newData() *store.Data {
	return &store.Data{
		Equipment: map[string]store.Equipment{},
		ONUs:      map[string]store.ONU{},
		OLTStates: map[string]store.OLTState{},
	}
}

func ont(id, serial string) store.Equipment {
	return store.Equipment{ID: id, Kind: store.KindONT, Serial: serial, Status: store.EqInstalled, OLTID: "olt1", PONPort: 1, OnuID: 5}
}

func oltSees(d *store.Data, serial string, pon, id int) {
	st := d.OLTStates["olt1"]
	st.ID = "olt1"
	st.Status.OK, st.Status.At = true, t0
	st.Status.ONUs = append(st.Status.ONUs, store.OLTONU{PON: pon, ID: id, Serial: serial, State: "online", Online: true})
	d.OLTStates["olt1"] = st
}

func TestReconcileClasses(t *testing.T) {
	tests := []struct {
		name     string
		build    func(d *store.Data) []acs.UnknownONU
		serial   string
		want     Class
		reason   string // a substring one of the reasons must have
		evidence func(t *testing.T, r Row)
	}{
		{
			name: "linked: inventory, OLT and ACS agree",
			build: func(d *store.Data) []acs.UnknownONU {
				e := ont("eq1", "ZTEG0001")
				e.DeviceOUI, e.DeviceClass, e.BoundBy = "0019C6", "F670L", store.BoundExact
				d.Equipment["eq1"] = e
				d.ONUs["o1"] = store.ONU{ID: "o1", Serial: "ZTEG0001", OUI: "0019C6", ProductClass: "F670L", EquipmentID: "eq1", IdentState: store.IdentLinked, LastInform: t0}
				oltSees(d, "ZTEG0001", 1, 5)
				return nil
			},
			serial: "ZTEG0001", want: ClassLinked, reason: "agree",
			evidence: func(t *testing.T, r Row) {
				if !r.Inventory.Found || r.Inventory.OnuID != 5 || !r.OLT.Seen || r.OLT.PON != 1 || r.OLT.OnuID != 5 || !r.ACS.Contacted || r.ACS.IdentState != store.IdentLinked {
					t.Fatalf("evidence: %+v", r)
				}
			},
		},
		{
			name: "confirmed counts as linked",
			build: func(d *store.Data) []acs.UnknownONU {
				d.Equipment["eq1"] = ont("eq1", "ZTEG0002")
				d.ONUs["o1"] = store.ONU{ID: "o1", Serial: "ZTEG0002", EquipmentID: "eq1", IdentState: store.IdentConfirmed, LastInform: t0}
				oltSees(d, "ZTEG0002", 1, 5)
				return nil
			},
			serial: "ZTEG0002", want: ClassLinked,
		},
		{
			name: "authorised, never contacted",
			build: func(d *store.Data) []acs.UnknownONU {
				d.Equipment["eq1"] = ont("eq1", "ZTEG0003")
				oltSees(d, "ZTEG0003", 1, 5)
				return nil
			},
			serial: "ZTEG0003", want: ClassAuthorisedNotContacted, reason: "never heard",
			evidence: func(t *testing.T, r Row) {
				if r.ACS.Contacted || r.ACS.ONUID != "" || !r.OLT.Seen {
					t.Fatalf("evidence: %+v", r)
				}
			},
		},
		{
			name: "an ACS row that is only authorised has not contacted",
			build: func(d *store.Data) []acs.UnknownONU {
				d.Equipment["eq1"] = ont("eq1", "ZTEG0004")
				d.ONUs["o1"] = store.ONU{ID: "o1", Serial: "ZTEG0004", IdentState: store.IdentAuthorised}
				oltSees(d, "ZTEG0004", 1, 5)
				return nil
			},
			serial: "ZTEG0004", want: ClassAuthorisedNotContacted, reason: "not checked in",
		},
		{
			name: "contacted but held, not linked",
			build: func(d *store.Data) []acs.UnknownONU {
				d.Equipment["eq1"] = ont("eq1", "ZTEG0005")
				d.ONUs["o1"] = store.ONU{ID: "o1", Serial: "ZTEG0005", IdentState: store.IdentContacted, LastInform: t0}
				oltSees(d, "ZTEG0005", 1, 5)
				return nil
			},
			serial: "ZTEG0005", want: ClassContactedNotLinked,
		},
		{
			name: "unknown: on the ACS list, not in inventory",
			build: func(d *store.Data) []acs.UnknownONU {
				d.Equipment["eq1"] = ont("eq1", "ZTEG0006")
				return []acs.UnknownONU{{Serial: "STRANGER1", OUI: "0019C6", Model: "F670L", SiteID: "s1", IP: "10.6.3.9", Count: 3, FirstSeen: t0, LastSeen: t0}}
			},
			serial: "STRANGER1", want: ClassUnknown, reason: "3 time",
			evidence: func(t *testing.T, r Row) {
				if r.Inventory.Found || !r.ACS.Contacted || r.ACS.IP != "10.6.3.9" || r.ACS.Count != 3 || r.SiteID != "s1" {
					t.Fatalf("evidence: %+v", r)
				}
			},
		},
		{
			name: "unknown: an ACS row whose serial the register lacks",
			build: func(d *store.Data) []acs.UnknownONU {
				d.ONUs["o9"] = store.ONU{ID: "o9", Serial: "ORPHAN01", IdentState: store.IdentContacted, LastInform: t0}
				return nil
			},
			serial: "ORPHAN01", want: ClassUnknown,
		},
		{
			name: "placement mismatch: the OLT has another ONU id",
			build: func(d *store.Data) []acs.UnknownONU {
				d.Equipment["eq1"] = ont("eq1", "ZTEG0007")
				d.ONUs["o1"] = store.ONU{ID: "o1", Serial: "ZTEG0007", EquipmentID: "eq1", IdentState: store.IdentLinked, LastInform: t0}
				oltSees(d, "ZTEG0007", 1, 9)
				return nil
			},
			serial: "ZTEG0007", want: ClassPlacementMismatch, reason: "ONU id 9",
			evidence: func(t *testing.T, r Row) {
				if r.OLT.OnuID != 9 || r.Inventory.OnuID != 5 {
					t.Fatalf("evidence: %+v", r)
				}
			},
		},
		{
			name: "placement mismatch: the OLT has another PON",
			build: func(d *store.Data) []acs.UnknownONU {
				d.Equipment["eq1"] = ont("eq1", "ZTEG0008")
				oltSees(d, "ZTEG0008", 3, 5)
				return nil
			},
			serial: "ZTEG0008", want: ClassPlacementMismatch, reason: "PON 3",
		},
		{
			name: "placement mismatch: a polled OLT does not list a stored placement",
			build: func(d *store.Data) []acs.UnknownONU {
				d.Equipment["eq1"] = ont("eq1", "ZTEG0009")
				d.ONUs["o1"] = store.ONU{ID: "o1", Serial: "ZTEG0009", EquipmentID: "eq1", IdentState: store.IdentLinked, LastInform: t0}
				oltSees(d, "OTHERBOX", 1, 1)
				return nil
			},
			serial: "ZTEG0009", want: ClassPlacementMismatch, reason: "does not list",
		},
		{
			name: "no OLT poll at all: linked, placement unverified",
			build: func(d *store.Data) []acs.UnknownONU {
				d.Equipment["eq1"] = ont("eq1", "ZTEG0010")
				d.ONUs["o1"] = store.ONU{ID: "o1", Serial: "ZTEG0010", EquipmentID: "eq1", IdentState: store.IdentLinked, LastInform: t0}
				return nil
			},
			serial: "ZTEG0010", want: ClassLinked, reason: "not verified",
		},
		{
			name: "serial mismatch: the box's OUI differs from the recorded one",
			build: func(d *store.Data) []acs.UnknownONU {
				e := ont("eq1", "ZTEG0011")
				e.DeviceOUI, e.DeviceClass = "0019C6", "F670L"
				d.Equipment["eq1"] = e
				d.ONUs["o1"] = store.ONU{ID: "o1", Serial: "ZTEG0011", OUI: "AABBCC", ProductClass: "F670L", IdentState: store.IdentContacted, LastInform: t0}
				oltSees(d, "ZTEG0011", 1, 5)
				return nil
			},
			serial: "ZTEG0011", want: ClassSerialMismatch, reason: "AABBCC",
			evidence: func(t *testing.T, r Row) {
				if r.Inventory.DeviceOUI != "0019C6" || r.ACS.OUI != "AABBCC" {
					t.Fatalf("evidence: %+v", r)
				}
			},
		},
		{
			name: "serial mismatch: the product class differs",
			build: func(d *store.Data) []acs.UnknownONU {
				e := ont("eq1", "ZTEG0012")
				e.DeviceOUI, e.DeviceClass = "0019C6", "F670L"
				d.Equipment["eq1"] = e
				d.ONUs["o1"] = store.ONU{ID: "o1", Serial: "ZTEG0012", OUI: "0019C6", ProductClass: "F601", EquipmentID: "eq1", IdentState: store.IdentLinked, LastInform: t0}
				oltSees(d, "ZTEG0012", 1, 5)
				return nil
			},
			serial: "ZTEG0012", want: ClassSerialMismatch,
		},
		{
			name: "serial mismatch: the box bound to the item reports another item's serial",
			build: func(d *store.Data) []acs.UnknownONU {
				d.Equipment["eq1"] = ont("eq1", "ZTEG0013")
				d.Equipment["eq2"] = ont("eq2", "ZTEG0014")
				d.ONUs["o1"] = store.ONU{ID: "o1", Serial: "ZTEG0014", EquipmentID: "eq1", IdentState: store.IdentLinked, LastInform: t0}
				return nil
			},
			serial: "ZTEG0013", want: ClassSerialMismatch, reason: "eq2",
		},
		{
			name: "serial matching ignores case and spaces",
			build: func(d *store.Data) []acs.UnknownONU {
				d.Equipment["eq1"] = ont("eq1", "ZTEG 0015")
				d.ONUs["o1"] = store.ONU{ID: "o1", Serial: "zteg0015", EquipmentID: "eq1", IdentState: store.IdentLinked, LastInform: t0}
				oltSees(d, "ZTEG0015", 1, 5)
				return nil
			},
			serial: "ZTEG 0015", want: ClassLinked,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			d := newData()
			unk := tc.build(d)
			rep := Reconcile(d, unk)
			var got *Row
			for i := range rep.Rows {
				if store.NormSerial(rep.Rows[i].Serial) == store.NormSerial(tc.serial) {
					got = &rep.Rows[i]
				}
			}
			if got == nil {
				t.Fatalf("no row for %s in %+v", tc.serial, rep.Rows)
			}
			if got.Class != tc.want {
				t.Fatalf("class %q, want %q (reasons %v)", got.Class, tc.want, got.Reasons)
			}
			if tc.reason != "" {
				found := false
				for _, r := range got.Reasons {
					found = found || strings.Contains(r, tc.reason)
				}
				if !found {
					t.Fatalf("no reason with %q: %v", tc.reason, got.Reasons)
				}
			}
			if tc.evidence != nil {
				tc.evidence(t, *got)
			}
		})
	}
}

// Retired items are not reconciled, other kinds are ignored, and Reconcile leaves the store untouched.
func TestReconcileReadsOnly(t *testing.T) {
	d := newData()
	gone := ont("eq1", "GONE0001")
	gone.Status = store.EqRetired
	d.Equipment["eq1"] = gone
	d.Equipment["eq2"] = store.Equipment{ID: "eq2", Kind: store.KindRouter, Serial: "RTR00001"}
	d.Equipment["eq3"] = ont("eq3", "LIVE0001")
	before := d.Equipment["eq3"]
	rep := Reconcile(d, nil)
	if len(rep.Rows) != 1 || rep.Rows[0].Serial != "LIVE0001" {
		t.Fatalf("rows: %+v", rep.Rows)
	}
	if !reflect.DeepEqual(d.Equipment["eq3"], before) || len(d.ONUs) != 0 || len(d.Equipment) != 3 {
		t.Fatal("the store changed")
	}
	if c := rep.Counts(); c[ClassAuthorisedNotContacted] != 1 || len(rep.ByClass(ClassLinked)) != 0 {
		t.Fatalf("counts: %v", c)
	}
}
