package olt

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"ispbill/internal/store"
)

// TR-069 bootstrap.
//
// On a V-SOL OLT an ONU informs the ACS only once it has the per-ONU `tr069_mng` OMCI line (TR-069 client enable, ACS URL,
// login, inform enable) and a TR-069 WAN. The normal automatic add gives those lines only to an ONU whose serial is already
// in the inventory and given to a house, so an ONU that was just plugged in never reaches the ACS and the operator has no
// serial to enter. The bootstrap closes that gap in two ways, both inside the poll's automatic-provisioning pass:
//
//  1. an ONU the OLT's auto-find list shows that is not a customer yet (not in the inventory, or in it but not given to a
//     house and not placed on an OLT) is authorised with the same full per-ONU config a customer ONU gets (onu add, line and
//     service profile, both WANs, tr069_mng: the plan's own buildONUs path), so it comes online and informs its serial;
//  2. an ONU that is already authorised on the OLT with a WAN but without tr069_mng and that is not a placed inventory ONU
//     gets the TR-069 lines it lacks (existingONUTR069), and nothing else: never a profile bind. An ONU that is given to a
//     house and lacks them (authorised by hand, or before the ACS was set up) gets them the same way (housedTopups).
//
// It creates no inventory item and no house: the ONU stays unknown to the billing side until it informs and an operator
// attaches it to a house. Housing it later needs no OLT write (the ONU is already fully configured); the next poll learns
// its slot from the OLT (see record).
//
// It does nothing unless Options.TR069Bootstrap is on, provisioning is on and the dialect checked for this OLT, a valid ACS
// is configured and the router has an ONU management VLAN. It authorises whatever ONU the OLT finds on a PON port, so it is a
// choice for a PON whose fibre only the operator can plug into.

// bootstrapRetry is how long a bootstrap candidate waits after a failed or held try (the same as the ready ONUs).
const bootstrapRetry = 30 * time.Minute

// bootstrapMax is the most ONUs one pass authorises (ready and bootstrap together) and the most it tops up.
const bootstrapMax = 8

// bootstrapAdds are the found ONUs the bootstrap would authorise: each is classified again against the data now, so an
// ONU that has become a customer meanwhile (or sits on another OLT) is not touched. DesiredONU.EquipmentID stays empty:
// nothing in the inventory is changed by the add.
func bootstrapAdds(d *store.Data, olt store.Equipment, st store.OLTState, retryAfter time.Duration, now time.Time) []DesiredONU {
	var out []DesiredONU
	seen := map[string]bool{}
	for _, f := range st.Found {
		if f.PON <= 0 || !serialOK(f.Serial) || seen[f.Serial] {
			continue
		}
		if !f.TriedAt.IsZero() && now.Sub(f.TriedAt) < retryAfter {
			continue
		}
		v, _, eid := Classify(d, olt, Found{PON: f.PON, Serial: f.Serial})
		switch v {
		case VerdictUnknown:
			// Not in the inventory. A retired item's serial is "unknown" too, but with an item id: a retired ONU is not brought back.
			if eid != "" {
				continue
			}
		case VerdictHeld:
			// Only "in the inventory, not given to a house, not placed on any OLT": the box is stock, not somebody's.
			eq, ok := d.ONTBySerial(f.Serial)
			if !ok || eq.AccountID != "" || eq.OLTID != "" {
				continue
			}
		default:
			continue // ready ONUs are the normal path's
		}
		seen[f.Serial] = true
		out = append(out, DesiredONU{PON: f.PON, Serial: f.Serial, Add: true})
	}
	return out
}

func bootKey(oltID string, pon int, serial string) string {
	return fmt.Sprintf("%s|%d|%s", oltID, pon, NormSerial(serial))
}

// bootstrapTopups are the ONUs already authorised on the OLT that the bootstrap checks for TR-069 lines: not placed
// inventory ONUs (those are in want already), not retired, and with a WAN of their own (an ONU with no WAN at all is not
// guessed at). Whether they lack anything is decided by BuildPlan (existingONUTR069). tried is the retry wait (nil = none).
func bootstrapTopups(d *store.Data, olt store.Equipment, run *Running, want Desired, tried map[string]time.Time, retryAfter time.Duration, now time.Time) []DesiredONU {
	have := map[string]bool{}
	for _, o := range want.ONUs {
		have[NormSerial(o.Serial)] = true
	}
	retired := map[string]bool{}
	for _, e := range d.Equipment {
		if e.Kind == store.KindONT && e.Status == store.EqRetired {
			retired[GPONSerialOf(e)], retired[NormSerial(e.Serial)] = true, true
		}
	}
	var pons []int
	for pon := range run.ONUs {
		pons = append(pons, pon)
	}
	sort.Ints(pons)
	var out []DesiredONU
	for _, pon := range pons {
		for _, ro := range run.ONUs[pon] {
			if ro.Serial == "" || ro.ID <= 0 || have[ro.Serial] || retired[ro.Serial] {
				continue
			}
			if t, ok := tried[bootKey(olt.ID, pon, ro.Serial)]; ok && now.Sub(t) < retryAfter {
				continue
			}
			full := authorisedWithoutWANs(ro, want)
			if !hasOwnWAN(ro) && !full {
				continue
			}
			have[ro.Serial] = true
			out = append(out, DesiredONU{PON: pon, ID: ro.ID, Serial: ro.Serial, TR069Only: !full})
			if len(out) >= bootstrapMax {
				return out
			}
		}
	}
	return out
}

// authorisedWithoutWANs: the ONU has the server's own line and service profile but no WAN: it went offline (or never came
// online) before its connections could be sent. It gets the full set. An ONU with no WAN and other profiles was set up by
// somebody else and is not guessed at.
func authorisedWithoutWANs(ro RunONU, want Desired) bool {
	return want.InternetVLAN > 0 && want.LineProfile != "" && want.SrvProfile != "" && lacksWANs(ro) &&
		hasLine(ro, fmt.Sprintf("onu %d profile line name %s", ro.ID, want.LineProfile)) &&
		hasLine(ro, fmt.Sprintf("onu %d profile srv name %s", ro.ID, want.SrvProfile))
}

// hasOwnWAN: the OLT's configuration holds a WAN of this ONU (an ONU with none is not guessed at).
func hasOwnWAN(ro RunONU) bool {
	for _, l := range ro.Lines {
		if strings.HasPrefix(l, fmt.Sprintf("onu %d pri wan_adv index ", ro.ID)) {
			return true
		}
	}
	return false
}

// housedTopups are the ONUs given to a house (they are in want already) that are on the OLT without their TR-069 lines: an
// ONU authorised before the ACS was set up, or by hand. They get those lines only, like the ONUs of bootstrapTopups.
func (d *Dialect) housedTopups(oltID string, run *Running, want Desired, tried map[string]time.Time, retryAfter time.Duration, now time.Time) []DesiredONU {
	var out []DesiredONU
	for _, o := range want.ONUs {
		if o.Add || o.TR069Only || o.ID <= 0 {
			continue
		}
		if t, ok := tried[bootKey(oltID, o.PON, o.Serial)]; ok && now.Sub(t) < retryAfter {
			continue
		}
		_, ro, ok := run.ONUBySerial(o.Serial)
		full := ok && authorisedWithoutWANs(ro, want)
		if !ok || !hasOwnWAN(ro) && !full {
			continue
		}
		o.TR069Only = !full
		w := want
		w.ONUs = []DesiredONU{o}
		if d.BuildPlan(w, run).Empty() {
			continue
		}
		if out = append(out, o); len(out) >= bootstrapMax {
			break
		}
	}
	return out
}

// bootstrapPossible: the bootstrap has what it needs in this desired state: a usable ACS (BuildDesired drops an invalid one)
// and the router's ONU management VLAN. Without either an ONU would be authorised with no TR-069 lines at all.
func bootstrapPossible(want Desired) bool { return want.ACS != nil && want.TR069VLAN > 0 }

// verifyAuto is the verifier of an automatic pass: the plan rebuilt from the re-read configuration (ONUs only), with the
// bootstrap's top-ups when it is on, must have nothing left to send.
func (s *Service) verifyAuto(id string) verifier {
	return func(d *store.Data, run *Running) []string {
		e := d.Equipment[id]
		want, _, err := BuildDesired(d, e, d.OLTStateOf(id), run, nil, true, s.o.Dialect, s.acsInfo())
		if err != nil {
			return []string{err.Error()}
		}
		if s.o.TR069Bootstrap && bootstrapPossible(want) {
			want.ONUs = append(want.ONUs, bootstrapTopups(d, e, run, want, nil, 0, s.now())...)
		}
		return s.o.Dialect.BuildPlan(want, run).Commands()
	}
}

func (s *Service) bootTriedSnapshot() map[string]time.Time {
	s.mu.Lock()
	defer s.mu.Unlock()
	m := make(map[string]time.Time, len(s.bootTried))
	for k, v := range s.bootTried {
		m[k] = v
	}
	return m
}

func (s *Service) markBootTried(oltID string, tops []DesiredONU) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, t := range tops {
		s.bootTried[bootKey(oltID, t.PON, t.Serial)] = s.now()
	}
}

// topupBackoffMax bounds how long an ONU whose TR-069 lines keep being refused is left alone.
const topupBackoffMax = 24 * time.Hour

// backOffTopups doubles the wait of ONUs at each failed try in a row (30 min, 1 h, 2 h ... a day): each try writes to the
// OLT, takes a backup and alerts the owner. "Provision now" tries at once.
func (s *Service) backOffTopups(oltID string, tops []DesiredONU) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, t := range tops {
		k := bootKey(oltID, t.PON, t.Serial)
		s.topupFails[k]++
		wait := bootstrapRetry
		for i := 1; i < s.topupFails[k] && wait < topupBackoffMax; i++ {
			wait *= 2
		}
		if wait > topupBackoffMax {
			wait = topupBackoffMax
		}
		s.bootTried[k] = s.now().Add(wait - bootstrapRetry) // the passes wait bootstrapRetry from this time
	}
}

func (s *Service) clearTopupFails(oltID string, tops []DesiredONU) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, t := range tops {
		delete(s.topupFails, bootKey(oltID, t.PON, t.Serial))
	}
}

func (s *Service) clearBootTried(oltID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for k := range s.bootTried {
		if strings.HasPrefix(k, oltID+"|") {
			delete(s.bootTried, k)
		}
	}
}

// bootstrapOn: the bootstrap is switched on and there is an ACS to give the ONUs (the per-OLT conditions, provisioning on and
// the dialect checked, are the poll's own).
func (s *Service) bootstrapOn() bool { return s.o.TR069Bootstrap && s.acsInfo() != nil }
