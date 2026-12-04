package sites

import (
	"sort"

	"ispbill/internal/store"
)

// A MACSet is the set of MACs one ONU presents on the data plane: its label (sticker) MAC, its service/WAN MAC
// (label+1, VLAN 100), its mgmt MAC (label+2, VLAN 99) and any later per-VLAN MAC (label+n). All of them carry
// the same DHCP host-name "atadevice<label-MAC>".
//
// The set is DERIVED, not stored: it is recomputed on every merge from the router's lease table, so a MAC that
// appears under the ONU's host-name joins with no migration, and nothing can go stale. It is keyed by the
// equipment item the ONU is linked to by serial (store.ONU.EquipmentID). Membership answers one question, "which
// subscriber owns this lease"; it never sets or changes logical identity, which stays the TR-069 serial.
type MACSet struct {
	EquipmentID string   // the serial-linked register item ("" when the account has no serial link yet)
	MACs        []string // canonical, sorted, de-duplicated
}

// Has reports whether mac (any spelling) is one of the set's MACs.
func (s MACSet) Has(mac string) bool {
	c, ok := store.CanonMAC(mac)
	if !ok {
		return false
	}
	i := sort.SearchStrings(s.MACs, c)
	return i < len(s.MACs) && s.MACs[i] == c
}

// NewMACSet builds the set from the anchor MACs (from the account / serial-linked equipment) and the leases of
// the host-name group they resolved to.
func NewMACSet(equipmentID string, anchors []string, group []LiveLease) MACSet {
	seen := map[string]bool{}
	var out []string
	add := func(m string) {
		if c, ok := store.CanonMAC(m); ok && !seen[c] {
			seen[c] = true
			out = append(out, c)
		}
	}
	for _, a := range anchors {
		add(a)
	}
	for _, l := range group {
		add(l.MAC)
	}
	sort.Strings(out)
	return MACSet{EquipmentID: equipmentID, MACs: out}
}

// leaseGroups indexes the leases by the label MAC of their "atadevice<MAC>" host-name.
type leaseGroups struct {
	byLabel    map[string][]LiveLease
	labelOfMAC map[string]string // lease MAC -> label MAC
}

func groupLeases(leases []LiveLease) leaseGroups {
	g := leaseGroups{byLabel: map[string][]LiveLease{}, labelOfMAC: map[string]string{}}
	for _, l := range leases {
		if hm := hostNameMAC(l.Host); hm != "" {
			g.byLabel[hm] = append(g.byLabel[hm], l)
			if l.MAC != "" {
				if _, ok := g.labelOfMAC[l.MAC]; !ok {
					g.labelOfMAC[l.MAC] = hm
				}
			}
		}
	}
	return g
}

// of returns the leases of every host-name group any anchor MAC resolves to (the anchor is the label MAC or the
// MAC of one of the group's leases). A MAC that is in no group resolves to nothing: a MAC alone never binds.
func (g leaseGroups) of(anchors []string) []LiveLease {
	var out []LiveLease
	done := map[string]bool{}
	for _, a := range anchors {
		label := ""
		if _, ok := g.byLabel[a]; ok {
			label = a
		} else if k, ok := g.labelOfMAC[a]; ok {
			label = k
		}
		if label == "" || done[label] {
			continue
		}
		done[label] = true
		out = append(out, g.byLabel[label]...)
	}
	return out
}

// anchorMACs is the account's own MAC followed by the serial-linked equipment's MACs, canonical and distinct.
func anchorMACs(own string, linked []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, m := range append([]string{own}, linked...) {
		if c, ok := store.CanonMAC(m); ok && !seen[c] {
			seen[c] = true
			out = append(out, c)
		}
	}
	return out
}

// MACPlus returns mac advanced by n (label+1 is the service MAC, label+2 the mgmt MAC, label+n a later VLAN's),
// canonical; ok is false for a bad MAC or an overflow past the 48-bit space.
func MACPlus(mac string, n uint64) (string, bool) {
	c, ok := store.CanonMAC(mac)
	if !ok {
		return "", false
	}
	var v uint64
	for _, r := range c {
		switch {
		case r >= '0' && r <= '9':
			v = v<<4 | uint64(r-'0')
		case r >= 'A' && r <= 'F':
			v = v<<4 | uint64(r-'A'+10)
		}
	}
	v += n
	if v >= 1<<48 {
		return "", false
	}
	const hex = "0123456789ABCDEF"
	b := make([]byte, 0, 17)
	for i := 5; i >= 0; i-- {
		o := byte(v >> (8 * uint(i)))
		if len(b) > 0 {
			b = append(b, ':')
		}
		b = append(b, hex[o>>4], hex[o&15])
	}
	return string(b), true
}
