package acs

import (
	"context"
	"strings"
	"time"

	"ispbill/internal/store"
)

// Read-back confirmation of a bound box (serial-first identity, step Linked -> Provisioned -> Confirmed).
//
// The comparison only READS. A mismatch is logged and the state is left as it is; when the Wi-Fi names are what differs,
// repair.go queues the house's Wi-Fi again (always-auto-repair, for a fully identified box only). IdentState only moves
// forward and only one step at a time from the state the box is in:
//
//	Linked       -> Provisioned  the box reports a WAN connection that is up (the connection status leaf of the parameter
//	                             tree, read by the metrics sample of this very session)
//	Provisioned  -> Confirmed    a fresh read of the box's Wi-Fi names equals the house's saved choice (Account.HomeWiFi),
//	                             and, when the register item names a firmware, the box reports that firmware
//
// What each step is compared against:
//   - WAN: there is no pushed WAN value to compare with (the OLT's WAN lines are OMCI, not TR-069 parameters), so
//     "consistent with what was provisioned" means the box says its WAN connection is Connected (or Up).
//   - Wi-Fi: Account.HomeWiFi (the SSID, and the 5 GHz SSID unless Same), against the SSID leaves read back now.
//   - Firmware: store.Equipment.Firmware against ONU.SWVersion (DeviceInfo.SoftwareVersion from the Inform). A register
//     item with no firmware has no expectation to fail.
//
// A box with no saved house Wi-Fi has nothing to confirm against and stays Provisioned.

// wanUp says the stored sample of the box, taken in this session (not before since), reports its WAN connection up.
func wanUp(m store.ONUMetrics, since time.Time) bool {
	if m.WAN == nil || m.Updated.IsZero() || m.Updated.Before(since) {
		return false
	}
	c := strings.TrimSpace(m.WAN.Conn)
	return strings.EqualFold(c, "Connected") || strings.EqualFold(c, "Up")
}

// confirmable says whether what the box reports (o, with the Wi-Fi names just read back) is what the house and the
// register item expect. The reason of a "no" is a short sentence for the log; it holds no secret.
func confirmable(o store.ONU, e store.Equipment, want store.WiFiDesired) (bool, string) {
	if o.AccountID == "" || !want.Set {
		return false, "no Wi-Fi choice saved for the house: nothing to compare with"
	}
	w24, ok := primary(o.WiFi, "2.4")
	if !ok || w24.SSID == "" {
		return false, "no 2.4 GHz name was read back"
	}
	if w24.SSID != want.SSID {
		return false, "the 2.4 GHz name differs from the house's choice"
	}
	want5 := want.SSID5
	if want.Same {
		want5 = want.SSID
	}
	if w5, ok := primary(o.WiFi, "5"); ok && w5.SSID != "" && w5.SSID != want5 {
		return false, "the 5 GHz name differs from the house's choice"
	}
	if fw := strings.TrimSpace(e.Firmware); fw != "" && !strings.EqualFold(fw, strings.TrimSpace(o.SWVersion)) {
		return false, "the box reports firmware " + cleanText(o.SWVersion) + ", the register says " + cleanText(fw)
	}
	return true, ""
}

// advanceIdent moves the box from one state to the next: only when it is in `from` right now, only while it is bound
// to a register item. It never moves a state back, and it never skips one. It says whether the state changed.
func (s *Service) advanceIdent(onuID, from, to string) bool {
	if identRank[to] != identRank[from]+1 {
		return false
	}
	changed := false
	_ = s.st.Update(func(d *store.Data) error {
		o, ok := d.ONUs[onuID]
		if !ok || o.EquipmentID == "" || o.IdentState != from {
			return store.ErrNoChange
		}
		o.IdentState = to
		d.ONUs[onuID] = o
		changed = true
		return nil
	})
	return changed
}

// confirmIdent runs at the end of a trusted session, after the metrics sample. It reads back and compares; see above.
// It says whether it queued a repair push, which the caller then runs in this same session.
func (s *Service) confirmIdent(ctx context.Context, ss *session, onuID string) (repaired bool) {
	o, ok := s.loadONU(onuID)
	if !ok || o.EquipmentID == "" || o.Root == "" {
		return
	}
	switch o.IdentState {
	case store.IdentLinked:
		var m store.ONUMetrics
		s.st.View(func(d *store.Data) { m = d.ONUMetricsOf(onuID).Clone() })
		if !wanUp(m, ss.started) {
			return // nothing read back this time (or the WAN is not up): stay Linked
		}
		if !s.advanceIdent(onuID, store.IdentLinked, store.IdentProvisioned) {
			return
		}
		s.log.Info("ACS: read-back shows the WAN up: provisioned", "onu", onuID)
		return s.confirmIdent(ctx, ss, onuID) // the Wi-Fi may be confirmed in the same session
	case store.IdentProvisioned:
		var want store.WiFiDesired
		var e store.Equipment
		var busy bool
		s.st.View(func(d *store.Data) {
			want, e = homeWiFi(d, o), d.Equipment[o.EquipmentID]
			for _, t := range d.ONUTasksOf(onuID) {
				if t.Kind == store.TaskWiFi && t.Active() {
					busy = true // a Wi-Fi change is on its way: the names are not settled
				}
			}
		})
		if busy || !want.Set || len(o.WiFi) == 0 {
			return
		}
		if err := s.refreshSSIDs(ctx, ss, onuID); err != nil { // read-only: GetParameterValues of the SSID and Enable leaves
			return
		}
		cur, ok := s.loadONU(onuID)
		if !ok {
			return
		}
		if good, why := confirmable(cur, e, want); !good {
			s.log.Info("ACS: read-back does not match, state left as it is", "onu", onuID, "state", cur.IdentState, "why", why)
			if !ssidDiffers(cur, want) {
				return false // firmware (or a name not read): there is nothing the ACS pushes for it
			}
			r := s.repairWiFi(onuID)
			s.log.Info("ACS: auto-repair of the house's Wi-Fi", "onu", onuID, "outcome", r.Outcome, "why", r.Reason)
			return r.Outcome == PushQueued
		}
		if s.advanceIdent(onuID, store.IdentProvisioned, store.IdentConfirmed) {
			s.log.Info("ACS: read-back matches the house and the register: confirmed", "onu", onuID)
		}
	}
	return
}
