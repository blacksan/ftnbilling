package olt

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"ispbill/internal/store"
)

// Result of an apply.
type Result struct {
	Backup    string // id of the configuration saved before the change
	Sent      []string
	Verified  bool
	Remaining []string // lines the re-read configuration still lacks
	Entries   []Entry
	// Failed are the steps the OLT refused a line of ("title: why"); Skipped the steps not tried because an earlier step
	// failed; Done the steps that went through (only set when a step failed).
	Failed, Skipped, Done []string
	// SavedPartly: a step failed, but steps that do not depend on it went through and the configuration was saved.
	SavedPartly bool
	// Offline are the steps left out because their ONU was not online in time ("PON 1: connections (ONU 2)"). A later pass
	// sends them; they are not counted as missing.
	Offline []string
}

func (s *Service) mayConfigure(st store.OLTState) error {
	if !st.Settings.Provisioning || !st.Settings.DialectChecked {
		return ErrProvisioningOff
	}
	return nil
}

// readyAdds are the found ONUs the plan authorises: verdict ready (their serial is in the inventory, given to a house
// that this OLT and PON serve). The verdict stored by the last poll is not trusted on its own: the inventory may have
// changed since (the ONU retired, given to another house, moved to another OLT), so each one is classified again
// against the data now, and only a serial that is still ready, for the same inventory item, is added.
func readyAdds(d *store.Data, olt store.Equipment, st store.OLTState, retryAfter time.Duration, now time.Time) []DesiredONU {
	var out []DesiredONU
	for _, f := range st.Found {
		if f.Verdict != store.OLTFoundReady || f.PON <= 0 || !serialOK(f.Serial) {
			continue
		}
		if !f.TriedAt.IsZero() && now.Sub(f.TriedAt) < retryAfter {
			continue
		}
		v, label, eid := Classify(d, olt, Found{PON: f.PON, Serial: f.Serial})
		if v != VerdictReady || eid != f.EquipmentID {
			continue
		}
		out = append(out, DesiredONU{PON: f.PON, Serial: f.Serial, EquipmentID: eid, Label: label})
	}
	return out
}

// serialOK: a GPON serial as the auto-find parser reads it (4 letters, 8 hex digits). Nothing else is ever put into
// an "onu add" line.
func serialOK(s string) bool { return gponSerialRE.MatchString(s) }

var gponSerialRE = regexp.MustCompile(`^[A-Z]{4}[0-9A-F]{8}$`)

// computePlan reads the running configuration inside a session and builds the plan.
func (s *Service) computePlan(ctx context.Context, o *opened) (Plan, *Running, error) {
	text, err := s.readRunning(ctx, o.sess)
	if err != nil {
		return Plan{}, nil, err
	}
	run := ParseRunning(text)
	var want Desired
	var notes []string
	var derr error
	s.o.Store.View(func(d *store.Data) {
		e := d.Equipment[o.e.ID]
		st := d.OLTStateOf(o.e.ID)
		want, notes, derr = BuildDesired(d, e, st, run, readyAdds(d, e, st, 0, s.now()), false, s.o.Dialect, s.acsInfo())
	})
	if derr != nil {
		return Plan{}, nil, derr
	}
	p := s.o.Dialect.BuildPlan(want, run)
	p.Notes = append(notes, p.Notes...)
	return p, run, nil
}

// Plan shows what the server would change on the OLT. It only reads, so it works with provisioning off: that is how an
// owner checks the dialect before turning provisioning on.
func (s *Service) Plan(ctx context.Context, id string) (Plan, string, error) {
	var p Plan
	err := s.withSession(ctx, id, true, func(o *opened) error {
		var err error
		p, _, err = s.computePlan(ctx, o)
		return err
	})
	if err == nil {
		// Reading the plan again is the answer to "unfinished": the plan is built from what the OLT has now.
		s.clearStaleMark(id)
	}
	return p, p.Hash(), err
}

// clearStaleMark forgets the mark of an interrupted apply when no job runs.
func (s *Service) clearStaleMark(id string) { s.clearJobMark(id, true) }

// Apply runs the plan the owner reviewed (its hash). It saves the running configuration first, sends the lines, saves,
// re-reads and compares, and writes an audit entry with the (redacted) transcript. The first refused line stops it.
func (s *Service) Apply(ctx context.Context, id, wantHash, by string) (Result, error) {
	return s.apply(ctx, id, wantHash, by, nil)
}

// apply is Apply with a stage report (nil = none): the background job tells the page what it is doing.
func (s *Service) apply(ctx context.Context, id, wantHash, by string, stage func(string)) (Result, error) {
	var res Result
	err := s.withSession(ctx, id, true, func(o *opened) error {
		if err := s.mayConfigure(o.st); err != nil {
			return err
		}
		p, _, err := s.computePlan(ctx, o)
		if err != nil {
			return err
		}
		if wantHash == "" || p.Hash() != wantHash {
			return ErrPlanChanged
		}
		res, err = s.applyPlan(ctx, o, p, "before a configuration change", by, s.verifyPlan(id, false), stage)
		return err
	})
	return res, err
}

// applyPlan is the one place the server writes to an OLT: backup, send, save, verify, audit. The caller has checked
// permission.
func (s *Service) applyPlan(ctx context.Context, o *opened, p Plan, why, by string, verify verifier, stage func(string)) (Result, error) {
	var res Result
	cmds := p.Commands()
	if len(cmds) == 0 {
		return res, nil
	}
	if stage == nil {
		stage = func(string) {}
	}
	stage("Saving a copy of the configuration")
	b, _, err := s.backupIn(ctx, o, why, by)
	if err != nil {
		return res, fmt.Errorf("the configuration could not be saved first, nothing was changed: %w", err)
	}
	res.Backup = b.ID
	// From the first configuration line on, the batch runs to its end (or its first refused line) even when the web
	// request that started it is cancelled or times out: stopping half way would leave a half-made ONU or VLAN in the
	// running configuration, unsaved. The OLT's own per-command timeouts still apply.
	wctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), applyWriteBudget)
	defer cancel()
	before := len(o.sess.Transcript)
	// Every line of every step passes the denylist before the first one is sent.
	if err := o.sess.CheckAll(cmds); err != nil {
		return res, err
	}
	stage(fmt.Sprintf("Sending %d lines", len(cmds)))
	// Each step is its own batch. A refused line stops its step and every later step, except the Independent ones (the
	// per-ONU lines of ONUs already on the OLT): ONU 1 gets its TR-069 lines even when a new Pri profile is refused.
	var cerr error
	okAfterFail := false
	donePON := map[int]bool{}
	saved := 0          // steps done at the last save
	var until time.Time // how long new ONUs are waited for, all together: they boot at the same time
	for i, st := range p.Steps {
		if cerr != nil && !st.Independent {
			res.Skipped = append(res.Skipped, st.Title)
			continue
		}
		if st.WaitONU > 0 {
			// What was authorised is saved before the wait: an OLT that restarts, or a budget that runs out, must not lose it.
			if len(res.Done) > saved && until.IsZero() && len(donePON) > 0 {
				stage("Saving on the OLT")
				if err := o.sess.Save(wctx); err != nil {
					if cerr == nil {
						cerr = err
					}
					res.Failed = append(res.Failed, "save: "+errText(err))
					for _, rest := range p.Steps[i:] {
						res.Skipped = append(res.Skipped, rest.Title)
					}
					break
				}
				saved = len(res.Done)
				until = time.Now().Add(s.o.OnlineWait)
			}
			wait := time.Duration(0)
			if donePON[st.WaitPON] {
				wait = max(0, time.Until(until)) // never negative: it would eat into the reserve below
				stage(fmt.Sprintf("Waiting for ONU %d on PON %d to come online", st.WaitONU, st.WaitPON))
			}
			// The last save and the read back need their part of the budget: what does not fit is left to a later pass.
			if end, ok := wctx.Deadline(); ok && time.Until(end) < applySaveReserve+wait {
				res.Offline = append(res.Offline, st.Title)
				continue
			}
			if !s.waitOnline(wctx, o, st.WaitPON, st.WaitONU, wait) {
				res.Offline = append(res.Offline, st.Title)
				continue
			}
		}
		if st.NewONUs > 0 {
			var on []PlanAdd
			for _, x := range p.Adds {
				if x.PON == st.NewONUs {
					on = append(on, x)
				}
			}
			s.notePending(o.e.ID, on)
		}
		n, err := o.sess.ConfigN(wctx, st.Lines)
		res.Sent = append(res.Sent, redactAll(st.Lines[:n])...)
		if err != nil {
			res.Failed = append(res.Failed, st.Title+": "+errText(err))
			if cerr == nil {
				cerr = err
			}
			if ctx.Err() != nil || wctx.Err() != nil || !isRefusal(err) {
				// The session itself failed (not a refused line): nothing more is tried.
				for _, rest := range p.Steps[i+1:] {
					res.Skipped = append(res.Skipped, rest.Title)
				}
				break
			}
			continue
		}
		res.Done = append(res.Done, st.Title)
		if cerr != nil {
			okAfterFail = true
		}
		if st.NewONUs > 0 {
			donePON[st.NewONUs] = true
		}
	}
	if (cerr == nil || okAfterFail) && (saved == 0 || len(res.Done) > saved) {
		stage("Saving on the OLT")
		if serr := o.sess.Save(wctx); serr != nil {
			if cerr == nil {
				cerr = serr
			} else {
				res.Failed = append(res.Failed, "save: "+errText(serr))
			}
		} else if cerr != nil {
			res.SavedPartly = true
		}
	}
	res.Entries = append([]Entry(nil), o.sess.Transcript[before:]...)
	if cerr != nil {
		res.SavedPartly = res.SavedPartly || saved > 0
		err := stepError(cerr, res)
		s.auditApply(o.e, by, p, res, "FAILED: "+errText(err))
		if s.o.Alert != nil {
			s.o.Alert("OLT "+store.OLTLabel(o.e)+": configuration stopped", clip(errText(err), 400)+" The earlier lines may have been applied; the configuration was saved first.")
		}
		// The ONUs a step that went through authorised are still recorded.
		s.afterApply(o, addsOf(p, donePON))
		return res, err
	}
	res.Failed, res.Skipped, res.Done = nil, nil, nil
	// The ONUs it authorised are placed on this OLT before the check, so that the check looks at their services too.
	s.afterApply(o, p)
	// Verify: read it back; nothing the plan wanted may be missing.
	stage("Reading back")
	text, err := s.readRunning(wctx, o.sess)
	if err == nil {
		run := ParseRunning(text)
		s.o.Store.View(func(d *store.Data) { res.Remaining = redactAll(verify(d, run, res.Offline)) })
		res.Verified = len(res.Remaining) == 0
	}
	s.auditApply(o.e, by, p, res, "ok")
	return res, nil
}

// waitOnline looks at the PON port's state table until the ONU is online, for at most wait (0 = one look). A table that
// cannot be read says nothing about the ONU: its lines are sent then, and the read back shows whether they stuck.
func (s *Service) waitOnline(ctx context.Context, o *opened, pon, id int, wait time.Duration) bool {
	for end := time.Now().Add(wait); ; {
		outs, err := o.sess.QueryEach(ctx, s.o.Dialect.ONUStateQuery(pon))
		var rows []store.OLTONU
		for _, c := range outs {
			if Norm(c.Cmd) == Norm(s.o.Dialect.CmdState) && c.Err == nil {
				rows, _ = ParseONUState(pon, c.Out)
			}
		}
		if err != nil || len(rows) == 0 {
			return true
		}
		for _, r := range rows {
			if r.PON == pon && r.ID == id && r.Online {
				return true
			}
		}
		if !time.Now().Before(end) {
			return false
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(s.o.OnlineEvery):
		}
	}
}

// offlineONUs are the ONUs the last poll saw offline: lines sent to them are lost, and trying would write to the OLT (and take
// a backup) at every poll for as long as a customer's box is switched off.
func offlineONUs(st store.OLTState) map[string]bool {
	off := map[string]bool{}
	for _, r := range st.Status.ONUs {
		if r.State != "" && !r.Online {
			off[NormSerial(r.Serial)] = true
		}
	}
	return off
}

// isRefusal: the OLT answered the line with an error (the session is fine), as opposed to a broken or timed-out session.
func isRefusal(err error) bool {
	var ce *CmdError
	return errors.As(err, &ce)
}

// stepError is the error of an apply where a step failed: which step, what was still done (and saved), what was skipped.
func stepError(first error, res Result) error {
	if len(res.Failed) == 0 {
		return first
	}
	msg := "the OLT refused a line in step " + res.Failed[0]
	if len(res.Failed) > 1 {
		msg += "; also failed: " + strings.Join(res.Failed[1:], "; ")
	}
	if len(res.Done) > 0 {
		msg += "; went through: " + strings.Join(res.Done, ", ")
		if res.SavedPartly {
			msg += " (saved)"
		} else {
			msg += " (not saved)"
		}
	}
	if len(res.Skipped) > 0 {
		msg += "; skipped: " + strings.Join(res.Skipped, ", ")
	}
	return &stepErr{msg: msg, err: first}
}

type stepErr struct {
	msg string
	err error
}

func (e *stepErr) Error() string { return e.msg }
func (e *stepErr) Unwrap() error { return e.err }

// addsOf is the plan's adds whose step went through (by PON).
func addsOf(p Plan, done map[int]bool) Plan {
	var q Plan
	for _, a := range p.Adds {
		if done[a.PON] {
			q.Adds = append(q.Adds, a)
		}
	}
	return q
}

// verifier lists what is still missing after an apply, from the re-read configuration, without the steps (titles) that were
// left out.
type verifier func(d *store.Data, run *Running, left []string) []string

// commandsWithout is p.Commands() without the steps of these titles.
func commandsWithout(p Plan, left []string) []string {
	var out []string
	for _, st := range p.Steps {
		if !slices.Contains(left, st.Title) {
			out = append(out, st.Lines...)
		}
	}
	return out
}

// verifyPlan rebuilds the plan from the re-read configuration: an empty result means the OLT is as wanted.
func (s *Service) verifyPlan(id string, onusOnly bool) verifier {
	return func(d *store.Data, run *Running, left []string) []string {
		want, _, err := BuildDesired(d, d.Equipment[id], d.OLTStateOf(id), run, nil, onusOnly, s.o.Dialect, s.acsInfo())
		if err != nil {
			return []string{err.Error()}
		}
		return commandsWithout(s.o.Dialect.BuildPlan(want, run), left)
	}
}

// verifyRemoved checks that a serial is gone from the configuration.
func verifyRemoved(serial string) verifier {
	return func(d *store.Data, run *Running, _ []string) []string {
		if _, _, ok := run.ONUBySerial(serial); ok {
			return []string{"ONU " + NormSerial(serial) + " is still authorised"}
		}
		return nil
	}
}

func (s *Service) auditApply(e store.Equipment, by string, p Plan, res Result, outcome string) {
	var b strings.Builder
	fmt.Fprintf(&b, "OLT %s configured (plan %s, %d lines): %s. ", store.OLTLabel(e), p.Hash(), len(res.Sent), outcome)
	if !res.Verified && outcome == "ok" {
		fmt.Fprintf(&b, "Verify: %d lines still missing. ", len(res.Remaining))
	}
	if len(res.Offline) > 0 {
		fmt.Fprintf(&b, "Not sent, the ONU is offline: %s. ", strings.Join(res.Offline, ", "))
	}
	for _, en := range res.Entries {
		b.WriteString("> " + en.Cmd)
		if en.Err != "" {
			b.WriteString(" [" + en.Err + "] " + clip(en.Out, 200))
		}
		b.WriteString("; ")
	}
	_ = s.upd(e.ID, func(d *store.Data, e store.Equipment, st *store.OLTState) { s.audit(d, e, by, b.String()) })
}

// afterApply records the ONUs a plan authorised: their place in the inventory and their found-list verdict.
func (s *Service) afterApply(o *opened, p Plan) {
	if len(p.Adds) == 0 {
		return
	}
	_ = s.upd(o.e.ID, func(d *store.Data, e store.Equipment, st *store.OLTState) {
		for _, a := range p.Adds {
			if eq, ok := d.Equipment[a.EquipmentID]; ok && eq.Kind == store.KindONT {
				// The placement is kept with the box: the onu-id the plan picked, when it was authorised.
				eq.OLTID, eq.PONPort, eq.UpdatedAt = e.ID, a.PON, s.now()
				eq.OnuID, eq.OnuIDAt = a.ID, s.now()
				d.Equipment[eq.ID] = eq
				// The ONU record bound to this register item has now been authorised (never moved back from a later state).
				for oid, u := range d.ONUs {
					if u.EquipmentID == eq.ID && (u.IdentState == "" || u.IdentState == store.IdentDiscovered) {
						u.IdentState = store.IdentAuthorised
						d.ONUs[oid] = u
					}
				}
			}
			for i := range st.Found {
				if st.Found[i].PON == a.PON && st.Found[i].Serial == a.Serial {
					st.Found[i].Verdict = store.OLTFoundAdded
					st.Found[i].Detail = fmt.Sprintf("authorised as ONU %d", a.ID)
				}
			}
			s.audit(d, e, "system", fmt.Sprintf("ONU %s authorised on PON %d of %s as ONU %d (%s)", a.Serial, a.PON, store.OLTLabel(e), a.ID, a.Label))
		}
	})
}

// autoProvision authorises the found ONUs that are ready, inside the poll's session. It changes nothing but ONUs: the
// base configuration (VLANs, profiles) must already be there, else the ONUs wait.
func (s *Service) autoProvision(ctx context.Context, o *opened) {
	var ready, boot []DesiredONU
	pending := false
	s.o.Store.View(func(d *store.Data) {
		olt, st := d.Equipment[o.e.ID], d.OLTStateOf(o.e.ID)
		ready = readyAdds(d, olt, st, 30*time.Minute, s.now())
		pending = len(st.Settings.Pending) > 0
		if s.bootstrapOn() {
			boot = bootstrapAdds(d, olt, st, bootstrapRetry, s.now())
		}
	})
	if len(ready) > bootstrapMax {
		ready = ready[:bootstrapMax]
	}
	if room := bootstrapMax - len(ready); len(boot) > room {
		boot = boot[:room]
	}
	// With the bootstrap on, ONUs already on the OLT are checked for TR-069 lines every pass, so the running configuration is
	// read even when no ONU is waiting to be added. With it off nothing changes: no ready ONU, no read.
	bootOn := s.bootstrapOn()
	if len(ready) == 0 && len(boot) == 0 && !bootOn && !pending {
		return
	}
	text, err := s.readRunning(ctx, o.sess)
	if err != nil {
		return
	}
	run := ParseRunning(text)
	dl := s.o.Dialect
	if len(ready)+len(boot) > 0 && (!run.HasBlock("profile line name "+dl.DefaultLine) || !run.HasBlock("profile srv name "+dl.DefaultSrv)) {
		s.markFound(o.e.ID, append(append([]DesiredONU(nil), ready...), boot...), store.OLTFoundHeld, "the base configuration (profiles) is not on the OLT yet: open Plan and apply it first")
		return
	}
	var want Desired
	var topups []DesiredONU
	s.o.Store.View(func(d *store.Data) {
		olt := d.Equipment[o.e.ID]
		want, _, _ = BuildDesired(d, olt, d.OLTStateOf(o.e.ID), run, ready, true, s.o.Dialect, s.acsInfo())
		// The bootstrap needs the ACS (valid) and the router's ONU management VLAN: else an ONU would be authorised with no
		// TR-069 lines, and nothing is added for it.
		tried := s.bootTriedSnapshot()
		topups = dl.pendingTopups(d.OLTStateOf(olt.ID), run, want, tried, bootstrapRetry, s.now())
		if bootOn && bootstrapPossible(want) {
			topups = append(topups, dl.bootstrapTopups(d, olt, run, want, tried, bootstrapRetry, s.now())...)
			topups = append(topups, dl.housedTopups(d.OLTStateOf(olt.ID), olt.ID, run, want, tried, bootstrapRetry, s.now())...)
		} else {
			boot = nil
		}
	})
	if want.InternetVLAN > 0 { // (a desired state that could not be built says nothing about them)
		s.settlePending(o.e.ID, run, want)
	}
	// One ONU is topped up once, whichever list it is on.
	seen := map[string]bool{}
	topups = slices.DeleteFunc(topups, func(t DesiredONU) bool {
		k := NormSerial(t.Serial)
		was := seen[k]
		seen[k] = true
		return was
	})
	// The pass holds the ONUs it adds and the top-ups, and no other: an ONU in service that somebody set up by hand is never
	// changed because its neighbour was plugged in.
	var adds []DesiredONU
	for _, x := range want.ONUs {
		if x.Add {
			adds = append(adds, x)
		}
	}
	adds = append(adds, boot...)
	for i := range adds {
		adds[i].Add = true
	}
	want.ONUs = adds
	p := dl.BuildPlan(want, run)
	// One step per ONU: an ONU the OLT refuses must not keep the others on its PON port from getting theirs.
	var conns, pre []Step
	for _, t := range topups {
		one := want
		one.ONUs = []DesiredONU{t}
		conns = append(conns, dl.BuildPlan(one, run).Steps...)
	}
	for _, st := range p.Steps {
		if st.WaitONU == 0 {
			pre = append(pre, st)
		} else {
			conns = append(conns, st)
		}
	}
	p.Steps = append(pre, conns...)
	if p.Empty() {
		return
	}
	verify := func(_ *store.Data, now *Running, left []string) []string {
		tw := want
		tw.ONUs = append([]DesiredONU(nil), topups...)
		for _, a := range adds {
			if _, _, on := now.ONUBySerial(a.Serial); on {
				a.Add = false // on the OLT now: looked at as such, or its connections would not be checked
			}
			tw.ONUs = append(tw.ONUs, a)
		}
		return commandsWithout(dl.BuildPlan(tw, now), left)
	}
	// One try per retry wait, whatever comes of it: an OLT that accepts the line but does not show it is not written to at
	// every poll.
	s.markBootTried(o.e.ID, topups)
	res, err := s.applyPlan(ctx, o, p, "before automatic ONU add", "system", verify, nil)
	if err != nil {
		var failed []DesiredONU // not the ones that were authorised before a later step failed
		for _, a := range append(append([]DesiredONU(nil), ready...), boot...) {
			if !slices.Contains(res.Done, fmt.Sprintf("PON %d: new ONUs", a.PON)) {
				failed = append(failed, a)
			}
		}
		s.markFound(o.e.ID, failed, store.OLTFoundFailed, errText(err))
		if isRefusal(err) { // a session or save fault says nothing about an ONU
			var refused []DesiredONU
			for _, t := range topups {
				for _, f := range res.Failed {
					if strings.HasPrefix(f, fmt.Sprintf("PON %d:", t.PON)) && strings.Contains(f, fmt.Sprintf("(ONU %d): ", t.ID)) {
						refused = append(refused, t)
					}
				}
			}
			s.backOffTopups(o.e.ID, refused)
		}
		return
	}
	if len(res.Remaining) > 0 {
		s.backOffTopups(o.e.ID, topups) // taken but not kept: not again at every poll
	} else {
		s.clearTopupFails(o.e.ID, topups)
	}
	if !res.Verified && s.o.Alert != nil {
		s.o.Alert("OLT "+store.OLTLabel(o.e)+": check the ONUs", fmt.Sprintf("%d ONU(s) were authorised or topped up, but the OLT's configuration does not show every line.", len(p.Adds)+len(topups)))
	}
	if s.o.Alert != nil && len(p.Adds) > 0 {
		var l []string
		for _, a := range p.Adds {
			label := a.Label
			if a.EquipmentID == "" {
				label = "TR-069 bootstrap: not a customer yet"
			}
			l = append(l, fmt.Sprintf("%s on PON %d as ONU %d (%s)", a.Serial, a.PON, a.ID, label))
		}
		s.o.Alert("OLT "+store.OLTLabel(o.e)+": ONU authorised", strings.Join(l, "; "))
	}
}

func (s *Service) markFound(id string, ons []DesiredONU, verdict, detail string) {
	_ = s.upd(id, func(d *store.Data, e store.Equipment, st *store.OLTState) {
		for _, a := range ons {
			for i := range st.Found {
				if st.Found[i].PON == a.PON && st.Found[i].Serial == a.Serial {
					st.Found[i].Verdict, st.Found[i].Detail, st.Found[i].TriedAt = verdict, clip(detail, 200), s.now()
				}
			}
		}
	})
}

// ---- removal: only on an explicit owner action ---------------------------------------------------------------------------

// PlanRemove shows the command that would remove an ONU (by its GPON serial) from the OLT. It never runs by itself.
func (s *Service) PlanRemove(ctx context.Context, id, serial string) (Plan, string, error) {
	var p Plan
	err := s.withSession(ctx, id, true, func(o *opened) error {
		var err error
		p, err = s.removePlan(ctx, o, serial)
		return err
	})
	return p, p.Hash(), err
}

func (s *Service) removePlan(ctx context.Context, o *opened, serial string) (Plan, error) {
	text, err := s.readRunning(ctx, o.sess)
	if err != nil {
		return Plan{}, err
	}
	run := ParseRunning(text)
	pon, ro, ok := run.ONUBySerial(serial)
	if !ok {
		return Plan{}, fmt.Errorf("ONU %s is not authorised on this OLT", NormSerial(serial))
	}
	d := s.o.Dialect
	return Plan{
		Steps: []Step{{Title: fmt.Sprintf("Remove ONU %d (%s) from PON %d", ro.ID, NormSerial(serial), pon),
			Lines: append(append(d.PONEnter(pon), d.ONURemoveLine(ro.ID)), d.PONExit()...)}},
		Notes: []string{"The ONU stops working at once. This is never done automatically."},
	}, nil
}

// ApplyRemove runs a reviewed removal plan.
func (s *Service) ApplyRemove(ctx context.Context, id, serial, wantHash, by string) (Result, error) {
	return s.applyRemove(ctx, id, serial, wantHash, by, nil)
}

// applyRemove is ApplyRemove with a stage report (nil = none).
func (s *Service) applyRemove(ctx context.Context, id, serial, wantHash, by string, stage func(string)) (Result, error) {
	var res Result
	err := s.withSession(ctx, id, true, func(o *opened) error {
		if err := s.mayConfigure(o.st); err != nil {
			return err
		}
		p, err := s.removePlan(ctx, o, serial)
		if err != nil {
			return err
		}
		if wantHash == "" || p.Hash() != wantHash {
			return ErrPlanChanged
		}
		res, err = s.applyPlan(ctx, o, p, "before removing an ONU", by, verifyRemoved(serial), stage)
		return err
	})
	return res, err
}

// readRunning reads the running configuration in the mode the dialect needs.
func (s *Service) readRunning(ctx context.Context, sess *Session) (string, error) {
	return sess.ShowAt(ctx, s.o.Dialect.RunningMode, s.o.Dialect.RunningCmd)
}

// acsInfo is the ACS address and the shared first-contact login the ONUs are given (nil when there is no ACS or it has
// no login yet).
func (s *Service) acsInfo() *ACS {
	if s.o.ACS == nil {
		return nil
	}
	return s.o.ACS()
}

// ProvisionNow runs one automatic-provisioning pass on the OLT at once, without waiting out the retry interval (the 30
// minutes a found ONU waits after a failed or held try). It is for bench testing: an ONU deleted and added again is
// picked up now. Only the time backoff is lifted: the pass is a normal poll, so provisioning must be on and the dialect
// confirmed, and every ONU still has to pass the real checks (in the inventory, given to a house, placed on this OLT and
// PON, base profiles on the OLT). It returns a short summary for the page.
func (s *Service) ProvisionNow(ctx context.Context, id, by string) (string, error) {
	e, st, ok := s.Load(id)
	if !ok {
		return "", errors.New("OLT not found")
	}
	if err := s.mayConfigure(st); err != nil {
		return "", err
	}
	before := map[string]bool{}
	for _, f := range st.Found {
		if f.Verdict == store.OLTFoundAdded {
			before[fmt.Sprint(f.PON)+"|"+f.Serial] = true
		}
	}
	// Forget when each found ONU was last tried: record() and readyAdds() then see no backoff to wait out.
	s.clearBootTried(id)
	if err := s.upd(id, func(d *store.Data, e store.Equipment, st *store.OLTState) {
		for i := range st.Found {
			st.Found[i].TriedAt = time.Time{}
		}
		s.audit(d, e, by, "provision now run by "+by+" on "+store.OLTLabel(e)+" (retry wait skipped)")
	}); err != nil {
		return "", err
	}
	if err := s.Poll(ctx, id, true); err != nil {
		return "", err
	}
	_, st, _ = s.Load(id)
	var added, held, failed int
	var notes []string
	for _, f := range st.Found {
		switch f.Verdict {
		case store.OLTFoundAdded:
			if !before[fmt.Sprint(f.PON)+"|"+f.Serial] {
				added++
			}
		case store.OLTFoundHeld:
			held++
			notes = append(notes, fmt.Sprintf("%s: %s", f.Serial, f.Detail))
		case store.OLTFoundFailed:
			failed++
			notes = append(notes, fmt.Sprintf("%s: %s", f.Serial, f.Detail))
		}
	}
	msg := fmt.Sprintf("Provision now on %s: %d ONU(s) provisioned, %d held, %d failed", store.OLTLabel(e), added, held, failed)
	if len(notes) > 0 {
		msg += " (" + strings.Join(notes, "; ") + ")"
	}
	return clip(msg, 400), nil
}
