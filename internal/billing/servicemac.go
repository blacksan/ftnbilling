package billing

import (
	"strconv"
	"strings"

	"ispbill/internal/routeros"
	"ispbill/internal/store"
)

// The MAC a house's router rows are written for.
//
// The register and the account hold an ONU's label (sticker) MAC, but a routed ONU asks for its internet address with
// another MAC: a V-SOL V2804N-Z uses label+1 on the customer network (label+2 on the management one). A static lease on
// the label MAC is then never used: the ONU gets a dynamic lease in the unregistered range and a paid house stays walled.
// So the lease and the ARP row follow the MAC the ONU really presents, and the account and the register keep the label.
//
// Only the ONU's own words move a row: a bound lease of the customer DHCP server whose host-name carries exactly this
// house's label MAC (ONULabelMAC), from a MAC next to that label. A MAC that is merely near a label says nothing, because
// the labels of two ONUs can be close to each other.

// serviceMACWindow is how far past the label an ONU's WAN MACs go: label+1 and label+2, one per WAN.
const serviceMACWindow = 2

// macValue is the 48-bit value of a MAC; ok is false for a bad one.
func macValue(mac string) (v uint64, ok bool) {
	c, ok := store.CanonMAC(mac)
	if !ok {
		return 0, false
	}
	v, err := strconv.ParseUint(strings.ReplaceAll(c, ":", ""), 16, 64)
	return v, err == nil
}

// labelMACs are the label MACs in use: every open account's and every ONT's in the register that is not retired. A MAC
// that is one of them belongs to that ONU, never to a neighbour.
func labelMACs(d *store.Data) map[string]bool {
	out := map[string]bool{}
	add := func(mac string) {
		if c, ok := store.CanonMAC(mac); ok {
			out[c] = true
		}
	}
	for _, a := range d.Accounts {
		add(a.MAC)
	}
	for _, e := range d.Equipment {
		if e.Kind == store.KindONT && e.Status != store.EqRetired {
			add(e.MAC)
		}
	}
	return out
}

// resolveServiceMACs sets serviceMAC of each want from the router's lease rows. It stays empty when the label MAC is the
// one to use: the ONU presents it itself, or nothing on the router says otherwise.
func resolveServiceMACs(wants []wantAcct, leases []routeros.Row, labels map[string]bool) {
	live := map[string][]string{} // label MAC -> the MACs with a bound customer lease under it
	rows := map[string][]routeros.Row{}
	for _, r := range leases {
		if isOurs(r) {
			code := codeOfComment(r["comment"])
			rows[code] = append(rows[code], r)
		}
		if r["server"] != DHCPServerName || r["status"] != "bound" {
			continue
		}
		label := ONULabelMAC(r["host-name"])
		mac, ok := store.CanonMAC(firstNonEmpty(r["active-mac-address"], r["mac-address"]))
		if label != "" && ok {
			live[label] = append(live[label], mac)
		}
	}
	taken := map[string]bool{}
	for i := range wants {
		w := &wants[i]
		w.serviceMAC = ""
		label, ok := store.CanonMAC(w.a.MAC)
		if !ok {
			continue
		}
		mac := pickServiceMAC(label, live[label], rows[w.a.Code], labels)
		if mac == "" || mac == label || taken[mac] {
			continue
		}
		taken[mac] = true
		w.serviceMAC = mac
	}
}

// pickServiceMAC chooses by a fixed order, never by the order of the router's rows or by what was written before: the MAC
// after the label (the internet WAN of a V-SOL ONU), then the one after that, then the label itself. So a device that
// borrowed a MAC while the ONU was off loses the house as soon as the ONU is back, and a clone of the label MAC cannot take
// a house whose ONU is online. With nothing live the row stays on the MAC it has.
func pickServiceMAC(label string, live []string, rows []routeros.Row, labels map[string]bool) string {
	base, ok := macValue(label)
	if !ok {
		return ""
	}
	// offset is how far past the label mac is; ok is false for one that cannot be this ONU's.
	offset := func(mac string) (uint64, bool) {
		if mac == label {
			return 0, true
		}
		v, ok := macValue(mac)
		return v - base, ok && !labels[mac] && v > base && v-base <= serviceMACWindow
	}
	seen := map[uint64]string{}
	for _, mac := range live {
		if off, ok := offset(mac); ok {
			seen[off] = mac
		}
	}
	for off := uint64(1); off <= serviceMACWindow; off++ {
		if seen[off] != "" {
			return seen[off]
		}
	}
	if seen[0] != "" {
		return label
	}
	for _, r := range rows {
		mac, ok := store.CanonMAC(r["mac-address"])
		if !ok || mac == label {
			continue
		}
		if l := ONULabelMAC(r["host-name"]); l != "" && l != label {
			continue // the row was last used by another ONU
		}
		if _, ok := offset(mac); ok {
			return mac
		}
	}
	return ""
}

// onRouter are the wants as the router's rows are written: with the MAC each ONU presents.
func onRouter(wants []wantAcct) []wantAcct {
	out := make([]wantAcct, len(wants))
	copy(out, wants)
	for i := range out {
		if out[i].serviceMAC != "" {
			out[i].a.MAC = out[i].serviceMAC
		}
	}
	return out
}
