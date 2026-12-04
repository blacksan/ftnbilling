package store

import (
	"reflect"
	"testing"
)

// The anchors come through the serial link account -> ONU -> equipment; a MAC alone selects nothing.
func TestSerialMACAnchors(t *testing.T) {
	d := &Data{
		Equipment: map[string]Equipment{"e1": {ID: "e1", Kind: KindONT, MAC: "68:22:9f:12:7c:87"}},
		ONUs: map[string]ONU{
			"o1": {ID: "o1", Serial: "SER1", AccountID: "a1", EquipmentID: "e1", MACs: []string{"68:22:9F:12:7C:88", "68:22:9F:12:7C:87"}},
			"o2": {ID: "o2", Serial: "SER2", AccountID: "a2"}, // not bound to an item
		},
	}
	eid, macs := d.SerialMACAnchors("a1")
	if eid != "e1" || !reflect.DeepEqual(macs, []string{"68:22:9F:12:7C:87", "68:22:9F:12:7C:88"}) {
		t.Fatalf("a1: %q %v", eid, macs)
	}
	if eid, macs := d.SerialMACAnchors("a2"); eid != "" || len(macs) != 0 {
		t.Fatalf("a2 (unbound ONU): %q %v", eid, macs)
	}
	if eid, macs := d.SerialMACAnchors("nobody"); eid != "" || macs != nil {
		t.Fatalf("no ONU: %q %v", eid, macs)
	}
}
