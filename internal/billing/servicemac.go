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

// serviceMACWindow is how far past the label the MAC of a remembered row may be (label+1, label+2), when no live lease
// says what the ONU uses now (it is switched off, or the router restarted).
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

func pickServiceMAC(label string, live []string, rows []routeros.Row, labels map[string]bool) string {
	base, ok := macValue(label)
	if !ok {
		return ""
	}
	kept := ""
	for _, r := range rows {
		mac, ok := store.CanonMAC(r["mac-address"])
		if !ok || mac == label || labels[mac] {
			continue
		}
		if l := ONULabelMAC(r["host-name"]); l != "" && l != label {
			continue // the row is used by another ONU now
		}
		if v, _ := macValue(mac); v > base && v-base <= serviceMACWindow {
			kept = mac
			break
		}
	}
	best, bestOff := "", uint64(0)
	for _, mac := range live {
		if mac == label {
			return label
		}
		if labels[mac] || !macNear24(mac, label) {
			continue
		}
		if mac == kept {
			return kept // still in use: a row that works is not moved
		}
		v, _ := macValue(mac)
		off := v - base
		if v < base {
			off = base - v
		}
		if best == "" || off < bestOff || (off == bestOff && mac < best) {
			best, bestOff = mac, off
		}
	}
	return firstNonEmpty(best, kept)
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
