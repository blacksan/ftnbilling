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
	LabelMAC           string   // the sticker MAC, from the atadevice<MAC> host-name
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

// atadeviceLabelMAC is the sticker MAC of a V-SOL ONU, from its DHCP host-name "atadevice<MAC>"; "" for any other name.
func atadeviceLabelMAC(host string) string {
	h := strings.TrimSpace(host)
	const prefix = "atadevice"
	if len(h) <= len(prefix) || !strings.EqualFold(h[:len(prefix)], prefix) {
		return ""
	}
	mac, ok := store.CanonMAC(h[len(prefix):])
	if !ok {
		return ""
	}
	return mac
}

// onuLooking: the device is probably an ONU: an atadevice host-name, or a V-SOL OUI.
func onuLooking(dv store.Device) (label string, ok bool) {
	label = atadeviceLabelMAC(dv.HostName)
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
	seen := map[string]acs.UnknownONU{}
	for _, u := range x.unknown {
		if u.LeaseMAC == "" || (u.SiteID != "" && dv.SiteID != "" && u.SiteID != dv.SiteID) {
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
