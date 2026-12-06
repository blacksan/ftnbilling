package web

import (
	"sort"
	"strings"

	"ispbill/internal/acs"
	"ispbill/internal/billing"
	"ispbill/internal/oui"
	"ispbill/internal/store"
)

// New devices, serial-first. An ONU that is not in the register is classified by MAC alone (billing never sees the
// TR-069 serial, and internal/billing does not import internal/acs), so the join with the ACS "unknown" list is done
// here, where the page and the API already hold both services. READ-ONLY: nothing is bound, trusted, pushed or created.

// Reading of a New devices row.
const (
	devIDNone      = ""         // not an ONU (or already identified by the register): shown as before
	devIDKnown     = "known"    // the ONU has done a TR-069 Inform: its serial / DeviceID are known
	devIDAwaiting  = "awaiting" // looks like an ONU, never seen by the ACS: no serial yet
	devIDAmbiguous = "ambiguous"
)

// devIdent is the TR-069 identity found for a New devices row.
type devIdent struct {
	State              string
	Serial, OUI, Class string // Class is the ProductClass / model the box reported
	DeviceID           string
	Candidates         []string // serials, when more than one unknown ONU fits (never guessed between)
	LabelMAC           string   // the sticker MAC, from the ONU's host-name (internal; never displayed as a name)
}

func (i devIdent) Known() bool     { return i.State == devIDKnown }
func (i devIdent) Awaiting() bool  { return i.State == devIDAwaiting }
func (i devIdent) Ambiguous() bool { return i.State == devIDAmbiguous }

// devIdentIndex is the ACS unknown list, read once per page or request.
type devIdentIndex struct{ unknown []acs.UnknownONU }

func (s *Server) newDevIdentIndex() devIdentIndex {
	if s.acs == nil {
		return devIdentIndex{}
	}
	return devIdentIndex{unknown: s.acs.UnknownONUs("")}
}

// hostLabelMAC is the sticker MAC of a V-SOL ONU, parsed from the DHCP host-name it sends (billing.ONULabelMAC); "" for any other name.
func hostLabelMAC(host string) string { return billing.ONULabelMAC(host) }

// onuLooking: the device is probably an ONU: its host-name carries a label MAC, or it has a V-SOL OUI.
func onuLooking(dv store.Device) (label string, ok bool) {
	label = hostLabelMAC(dv.HostName)
	if label != "" {
		return label, true
	}
	v := dv.Vendor
	if v == "" {
		v = oui.Vendor(dv.MAC)
	}
	return "", strings.Contains(strings.ToLower(v), "v-sol")
}

// lookup finds the TR-069 identity of a New devices row. Only an unknown MAC (or an ONU-management MAC that no register
// item explains) that looks like an ONU is joined; every other row, and every MAC-classified ONU of the register, is
// left exactly as it was. The join key is billing.MACNear24 (same OUI, last 24 bits within 8) between the ACS record's
// LeaseMAC and the row's MAC or the host-name's label MAC: V-SOL label = sticker, WAN = +1, TR-069 mgmt = +2.
func (x devIdentIndex) lookup(dv store.Device, cls billing.DeviceClass) devIdent {
	if !(cls.Class == billing.ClassUnknown || (cls.Class == billing.ClassONUMgmt && cls.EquipmentID == "")) {
		return devIdent{}
	}
	label, ok := onuLooking(dv)
	if !ok && cls.Class != billing.ClassONUMgmt {
		return devIdent{}
	}
	keys := []string{dv.MAC}
	if label != "" {
		keys = append(keys, label)
	}
	return x.byKeys(dv.SiteID, keys, label)
}

// byKeys joins the ACS unknown list to an ONU by MAC-near on any of keys (its MACs and label MAC): one record = known,
// none = awaiting TR-069, several = ambiguous (never guessed between).
func (x devIdentIndex) byKeys(siteID string, keys []string, label string) devIdent {
	seen := map[string]acs.UnknownONU{}
	for _, u := range x.unknown {
		if u.LeaseMAC == "" || (u.SiteID != "" && siteID != "" && u.SiteID != siteID) {
			continue
		}
		for _, k := range keys {
			if billing.MACNear24(u.LeaseMAC, k) {
				seen[u.Serial] = u
				break
			}
		}
	}
	switch len(seen) {
	case 0:
		return devIdent{State: devIDAwaiting, LabelMAC: label}
	case 1:
		for _, u := range seen {
			return devIdent{State: devIDKnown, Serial: u.Serial, OUI: u.OUI, Class: u.Model,
				DeviceID: deviceIDText(u.OUI, u.Model, u.Serial), LabelMAC: label}
		}
	}
	c := make([]string, 0, len(seen))
	for sn := range seen {
		c = append(c, sn)
	}
	sort.Strings(c)
	return devIdent{State: devIDAmbiguous, Candidates: c, LabelMAC: label}
}

// serialOf is sites.ClientInput.SerialOf: the TR-069 serial of an ONU row of the Router -> Clients view. A register item
// linked by serial answers first (its TR-069 / GPON / own serial); else the ACS unknown list is joined by MAC-near.
func (s *Server) serialOf(siteID string, idx devIdentIndex) func(equipmentID string, macs []string, label string) (string, string) {
	return func(equipmentID string, macs []string, label string) (string, string) {
		if equipmentID != "" {
			sn := ""
			s.st.View(func(d *store.Data) {
				if e, ok := d.Equipment[equipmentID]; ok {
					sn = primarySerial(e)
				}
			})
			if sn != "" {
				return sn, devIDKnown
			}
		}
		keys := append([]string(nil), macs...)
		if label != "" {
			keys = append(keys, label)
		}
		id := idx.byKeys(siteID, keys, label)
		return id.Serial, id.State
	}
}

// bestONURow picks the row that leads a folded ONU group: online first, then one whose serial is known, then the lowest MAC.
func bestONURow(g []int, f func(i int) (online, known bool, mac string)) int {
	best := g[0]
	for _, k := range g[1:] {
		ko, kk, km := f(k)
		bo, bk, bm := f(best)
		switch {
		case ko != bo:
			if ko {
				best = k
			}
		case kk != bk:
			if kk {
				best = k
			}
		case km < bm:
			best = k
		}
	}
	return best
}
