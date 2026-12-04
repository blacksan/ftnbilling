package acs

import (
	"time"

	"ispbill/internal/store"
)

// Always-auto-repair of a trusted, serial-linked box (serial-first identity, step 9).
//
// When the read-back of a box (readback.go) shows its Wi-Fi names differ from the house's saved choice, the house's
// choice is pushed to the box again, with no confirmation by an owner. Three things keep that safe:
//
//   - Who: only a box whose exact TR-069 identity (store.ONTByIdentity) is the register item it is bound to, that has
//     reached Linked or later, and that is not quarantined, held, returned, a second record or unlinked from a house.
//     An unknown or conflicting serial (OUI / class that is not the register's) is never repaired (repairBlocked).
//   - How: the push is the existing Wi-Fi task (store.TaskWiFi, run by runTasks -> doWiFi -> SetParameterValues). It is
//     addressed to the ONU row found by the box's serial and is sent over the CWMP session of that same box; runTasks
//     sends a Wi-Fi task only in a session that was judged trustFull, so a task queued here also waits for that. No MAC
//     is used to find or reach the box, and no new TR-069 client exists.
//   - How often: no new push while a Wi-Fi task is pending or running, none within repairCooldown of the last
//     automatic one, and at most repairDayMax automatic pushes in 24 hours, so a box that keeps a different name (it
//     refuses the change, or its tenant keeps changing it) is not written to at every Inform.
//
// The WAN is not a TR-069 parameter here: the OLT's WAN lines are OMCI (olt.ONUFullWANLines) and the ACS models no WAN
// value to push, so there is nothing to push for it; the read-back of the WAN only advances IdentState.

const (
	repairBy       = "auto-repair" // ONUTask.By of a push made by this file
	repairCooldown = 6 * time.Hour // no second automatic push this soon after the last one
	repairDayMax   = 3             // automatic pushes allowed in any 24 hours
)

// Outcomes of PushBySerial.
const (
	PushQueued  = "queued"       // a Wi-Fi task was queued
	PushInSync  = "in-sync"      // nothing differs (or there is nothing to push): nothing was queued
	PushPending = "pending"      // a Wi-Fi task is already on its way
	PushCooling = "cooling-down" // an automatic push was made recently: not again yet
	PushRefused = "refused"      // the box is not one that may be repaired (see Reason)
)

// PushResult says what PushBySerial did. Reason is a short sentence with no secret.
type PushResult struct {
	Outcome string
	Reason  string
	TaskID  string
}

// repairBlocked says why a box may NOT be repaired automatically ("" = it may). It is the one guard of every automatic
// repair: an unknown, conflicting, held or half-linked box returns a reason here.
func repairBlocked(d *store.Data, o store.ONU) string {
	if o.EquipmentID == "" {
		return "the box is not bound to a register item by its serial"
	}
	e, ok := d.Equipment[o.EquipmentID]
	if !ok || e.Kind != store.KindONT || e.Status == store.EqRetired {
		return "the register item the box is bound to is gone or retired"
	}
	got, ok := d.ONTByIdentity(o.OUI, o.ProductClass, o.Serial)
	if !ok {
		return "the box's serial identity is not in the register (unknown, or its OUI / class conflicts)"
	}
	if got.ID != e.ID {
		return "the box's serial identity is another register item's"
	}
	if _, second := siblingONU(d, o.Serial, o.ID); second {
		return "the register item has a second ONU record"
	}
	if identRank[o.IdentState] < identRank[store.IdentLinked] {
		return "the box is not linked yet"
	}
	switch {
	case o.Sec.Quarantine.Active:
		return "the box is quarantined"
	case o.Sec.MACCheck == store.MACWaiting:
		return "the box is held for the management-MAC check"
	case o.State.Returned:
		return "the box was returned"
	case o.AccountID == "":
		return "the box is not linked to a house"
	}
	return ""
}

// repairWiFi queues the house's Wi-Fi for one box whose read-back names differ from the house's choice. Everything is
// decided and written in one store transaction. It does not talk to the box.
func (s *Service) repairWiFi(onuID string) PushResult {
	res := PushResult{Outcome: PushInSync}
	_ = s.st.Update(func(d *store.Data) error {
		o, ok := d.ONUs[onuID]
		if !ok {
			res = PushResult{Outcome: PushRefused, Reason: "the ONU is gone"}
			return store.ErrNoChange
		}
		if why := repairBlocked(d, o); why != "" {
			res = PushResult{Outcome: PushRefused, Reason: why}
			return store.ErrNoChange
		}
		want := homeWiFi(d, o)
		if !want.Set || want.PassEnc == "" {
			res.Reason = "no Wi-Fi name and password are saved for the house"
			return store.ErrNoChange
		}
		if !ssidDiffers(o, want) {
			res.Reason = "the box's Wi-Fi names match the house's choice"
			return store.ErrNoChange
		}
		now := s.now()
		auto := 0
		for _, t := range d.ONUTasksOf(o.ID) {
			if t.Kind != store.TaskWiFi {
				continue
			}
			if t.Active() {
				res = PushResult{Outcome: PushPending, Reason: "a Wi-Fi change is already on its way", TaskID: t.ID}
				return store.ErrNoChange
			}
			if t.By == repairBy {
				if now.Sub(t.CreatedAt) < repairCooldown {
					res = PushResult{Outcome: PushCooling, Reason: "the house's Wi-Fi was pushed to this box a moment ago"}
					return store.ErrNoChange
				}
				if now.Sub(t.CreatedAt) < 24*time.Hour {
					auto++
				}
			}
		}
		if auto >= repairDayMax {
			res = PushResult{Outcome: PushCooling, Reason: "the daily limit of automatic Wi-Fi pushes is reached"}
			return store.ErrNoChange
		}
		t := queue(d, o, store.TaskWiFi, repairBy, now)
		s.audit(d, o, "system", "", "ONU "+o.Serial+": the Wi-Fi name read back differs from the house's choice; the house's Wi-Fi is being set again")
		res = PushResult{Outcome: PushQueued, TaskID: t.ID}
		return nil
	})
	return res
}

// PushBySerial pushes the expected house Wi-Fi to the box that reported this serial, when its last read-back differs.
// The box is found by its TR-069 serial (never by MAC), refused unless it is a fully identified, linked box
// (repairBlocked), and the change goes out as the ordinary Wi-Fi task over that box's own CWMP session: the task is sent
// only in a session judged trusted (runTasks). It returns at once; the connection request that asks the box to connect
// is made in the background. oui may be "" (the serial alone finds the row; the identity check still uses the row's own
// OUI and product class).
func (s *Service) PushBySerial(oui, serial string) (PushResult, error) {
	id := ""
	s.st.View(func(d *store.Data) {
		if o, ok := d.ONUBySerial(oui, serial); ok {
			id = o.ID
		}
	})
	if id == "" {
		return PushResult{}, ErrNoONU
	}
	r := s.repairWiFi(id)
	if r.Outcome == PushQueued {
		s.kickAsync(id)
	}
	return r, nil
}
