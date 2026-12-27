package olt

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Desired is what an OLT should look like, computed from server data (see desired.go). Nothing here talks to an OLT.
type Desired struct {
	InternetVLAN     int
	InternetUntagged bool // the router takes the internet VLAN untagged (its customer VLAN is 0)
	TR069VLAN        int  // 0 = the router has no ONU management network yet
	MgmtVLAN         int
	MgmtIP           string
	MgmtMask         string
	MgmtGateway      string
	Uplink           string
	DBA              string
	DBAMax           int
	LineProfile      string // bound to every ONU
	SrvProfile       string // bound to every ONU
	PriProfile       string // bound to ONUs the plan authorises
	ONUProfile       string // the "onu add ... profile" name (an existing OLT profile)
	// ACS is the address and login ONUs are given for TR-069 (nil: no TR-069 lines are planned).
	ACS *ACS
	// Provisioning is on for this OLT: only then does the plan include turning off the OLT's own auto-learn.
	Provisioning bool
	ONUs         []DesiredONU
	// OnlyONUs leaves the base configuration (VLANs, profiles, uplink, management address) out of the plan: the
	// automatic ONU add changes nothing but ONUs.
	OnlyONUs bool
}

// DesiredONU is one ONU the OLT should have services for. Add means it is not on the OLT yet.
type DesiredONU struct {
	PON         int
	ID          int // 0 = the next free id (the plan fills it in)
	Serial      string
	EquipmentID string
	Label       string // house or apartment, for the page
	Add         bool
	// TR069Only: an ONU the server does not own (the TR-069 bootstrap tops it up): only its missing TR-069 lines are
	// planned, never the line/service profile binds.
	TR069Only bool
}

// Step is one titled group of commands in a plan. Each step is sent as its own batch (see Service.applyPlan): a refused
// line stops its step and every later step that is not Independent.
type Step struct {
	Title string
	Lines []string
	// Independent: tried even when an earlier step failed (the per-ONU lines of ONUs already on the OLT need no profile).
	Independent bool
	// NewONUs is the PON of a step that authorises ONUs (0 = none): its adds count only when the step went through.
	NewONUs int
	// WaitPON and WaitONU name the ONU the lines are for when they only stick on an ONU that is online (its WANs and
	// TR-069 login): the step waits for it, and is left out when it stays offline (0 = no wait).
	WaitPON, WaitONU int
	// Unverified says which lines of the step the bench grammar does not show (shown with the plan).
	Unverified string
}

// PlanAdd says which ONU a plan authorises, with the id it picked.
type PlanAdd struct {
	PON         int
	ID          int
	Serial      string
	EquipmentID string
	Label       string
}

// Plan is the exact command list that would bring the OLT to the desired state, with why.
type Plan struct {
	Steps    []Step
	Adds     []PlanAdd
	Notes    []string // things the plan cannot do (the TR-069 login, unknown syntax)
	Warnings []string
}

// Empty reports whether nothing needs doing.
func (p Plan) Empty() bool { return len(p.Commands()) == 0 }

// Commands is every configuration line, in order, as it will be sent.
func (p Plan) Commands() []string {
	var out []string
	for _, s := range p.Steps {
		out = append(out, s.Lines...)
	}
	return out
}

// Hash identifies the command list: an apply names the hash the owner looked at. It is taken over the redacted lines,
// so a secret in a line is not what the hash is made of.
func (p Plan) Hash() string {
	h := sha256.Sum256([]byte(strings.Join(redactAll(p.Commands()), "\n")))
	return hex.EncodeToString(h[:8])
}

// Display is the plan as it may be shown or stored: every secret in a line (the ACS login) is hidden.
func (p Plan) Display() Plan {
	q := p
	q.Steps = make([]Step, len(p.Steps))
	for i, s := range p.Steps {
		q.Steps[i] = s
		q.Steps[i].Lines = redactAll(s.Lines)
	}
	return q
}

func redactAll(l []string) []string {
	out := make([]string, len(l))
	for i, x := range l {
		out[i] = Redact(x)
	}
	return out
}

// MaxONUID is the highest ONU id on a PON port (GPON: 128 per port on the V1600G).
const MaxONUID = 128

// NextFreeID returns the lowest id from 1 that is not in used.
func NextFreeID(used []int) (int, bool) {
	u := map[int]bool{}
	for _, x := range used {
		u[x] = true
	}
	for i := 1; i <= MaxONUID; i++ {
		if !u[i] {
			return i, true
		}
	}
	return 0, false
}

// BuildPlan compares what the OLT has (run) with what it should have (want) and returns the missing lines. Anything the
// running configuration already has is left alone; nothing is ever removed by a plan.
func (d *Dialect) BuildPlan(want Desired, run *Running) Plan {
	var p Plan
	add := func(title string, lines []string) {
		if len(lines) > 0 {
			p.Steps = append(p.Steps, Step{Title: title, Lines: lines})
		}
	}
	if want.OnlyONUs {
		return d.buildONUs(want, run, p)
	}
	// VLANs.
	var vl []string
	seen := map[int]bool{}
	for _, v := range []int{want.InternetVLAN, want.TR069VLAN, want.MgmtVLAN} {
		if v > 1 && !seen[v] && !run.VLANs[v] {
			seen[v] = true
			vl = append(vl, d.VLANLines(v)...)
		}
	}
	add("VLANs", vl)
	// Profiles. Existing ones (the bench OLT has dba_1g, srv_hgu and line_hgu) are used as they are, never edited.
	if want.DBA != "" && !run.HasBlock("profile dba name "+want.DBA) {
		add("DBA profile "+want.DBA, d.DBALines(want.DBA, want.DBAMax))
	}
	if want.LineProfile != "" && !run.HasBlock("profile line name "+want.LineProfile) {
		add("Line profile "+want.LineProfile, d.LineProfileLines(want.LineProfile, want.DBA, want.InternetVLAN, want.TR069VLAN))
	}
	if want.SrvProfile != "" && !run.HasBlock("profile srv name "+want.SrvProfile) {
		add("Service profile "+want.SrvProfile+" (HGU, VEIP)", d.SrvProfileLines(want.SrvProfile))
	}
	// Uplink tagging and PVID.
	if want.Uplink != "" {
		var tagged []int
		untagged := 0
		if want.InternetUntagged {
			untagged = want.InternetVLAN
		} else if want.InternetVLAN > 0 {
			tagged = append(tagged, want.InternetVLAN)
		}
		if want.TR069VLAN > 0 {
			tagged = append(tagged, want.TR069VLAN)
		}
		if want.MgmtVLAN > 0 {
			tagged = append(tagged, want.MgmtVLAN)
		}
		add("Uplink "+want.Uplink, missingBlock(run, d.UplinkLines(want.Uplink, tagged, untagged)))
	}
	// Management address.
	if want.MgmtVLAN > 0 && want.MgmtIP != "" {
		lines := d.MgmtIfaceLines(want.MgmtVLAN, want.MgmtIP, want.MgmtMask, want.MgmtGateway)
		var miss []string
		hdr := lines[0]
		var blk []string
		for _, l := range lines[1:] {
			if Norm(l) == "exit" {
				break
			}
			blk = append(blk, l)
		}
		for _, l := range blk {
			if !run.Has(hdr, l) {
				miss = append(miss, l)
			}
		}
		if len(miss) > 0 {
			add("Management address", append(append([]string{hdr}, miss...), "exit"))
		}
		for _, l := range lines[len(blk)+2:] { // global lines after the block (the default route)
			if run.Has("", l) {
				continue
			}
			// A second default route next to one the OLT already has would split (or take over) the way back to
			// whoever manages it now: it is left to the owner.
			if gw := defaultRouteOf(run); gw != "" && strings.HasPrefix(Norm(l), "ip route 0.0.0.0/0 ") {
				p.Warnings = append(p.Warnings, fmt.Sprintf("The OLT already has a default route (via %s); the plan does not add one via %s. Change it on the OLT console if it is wrong.", gw, want.MgmtGateway))
				continue
			}
			add("Management route", []string{l})
		}
	}
	// The OLT's own auto-learn authorises any ONU that plugs in, which defeats "never add an unknown ONU".
	var learn []int
	for pon := range run.AutoLearn {
		learn = append(learn, pon)
	}
	for pon := range run.PlugPlay {
		if !run.AutoLearn[pon] {
			learn = append(learn, pon)
		}
	}
	sort.Ints(learn)
	for _, pon := range learn {
		if want.Provisioning {
			add(fmt.Sprintf("PON %d: stop the OLT authorising ONUs by itself", pon), d.AutoLearnOffLines(pon))
		} else {
			p.Warnings = append(p.Warnings, fmt.Sprintf("Auto-learn is on: the OLT accepts any ONU by itself (PON %d). With provisioning on, the plan turns it off.", pon))
		}
	}
	p = d.buildONUs(want, run, p)
	switch {
	case want.TR069VLAN > 0 && want.ACS != nil:
		p.Notes = append(p.Notes, fmt.Sprintf("TR-069: new ONUs get an internet WAN and a TR-069 WAN on VLAN %d with the ACS address and login, as per-ONU lines (the login is hidden here). ONUs already on the OLT get the TR-069 lines they lack.", want.TR069VLAN))
	case want.TR069VLAN > 0:
		p.Notes = append(p.Notes, "The ACS is not running or has no login yet, so the plan has no TR-069 lines.")
	default:
		p.Notes = append(p.Notes, "This router has no ONU management network (VLAN 99) yet: the ONUs get no TR-069 service until it is set up on the router's ONUs tab.")
	}
	return p
}

// defaultRouteOf is the gateway of a default route in the running configuration ("" when there is none), in either
// form the grammar has: "ip route 0.0.0.0/0 GW" or "ip route 0.0.0.0 0.0.0.0 GW".
func defaultRouteOf(run *Running) string {
	for _, l := range run.Global {
		f := strings.Fields(l)
		switch {
		case len(f) >= 4 && f[0] == "ip" && f[1] == "route" && f[2] == "0.0.0.0/0":
			return f[3]
		case len(f) >= 5 && f[0] == "ip" && f[1] == "route" && f[2] == "0.0.0.0" && f[3] == "0.0.0.0":
			return f[4]
		}
	}
	return ""
}

// missingBlock returns the block (header ... exit) with only the lines the running config lacks, or nil.
func missingBlock(run *Running, block []string) []string {
	if len(block) < 2 {
		return nil
	}
	hdr := block[0]
	var miss []string
	for _, l := range block[1:] {
		if Norm(l) == "exit" {
			continue
		}
		if !run.Has(hdr, l) {
			miss = append(miss, l)
		}
	}
	if len(miss) == 0 {
		return nil
	}
	return append(append([]string{hdr}, miss...), "exit")
}

// buildONUs adds the ONU steps to the plan, two per PON port: the ONUs already on the OLT (what they lack, TR-069 per ONU;
// Independent: they need no profile, so they are tried even when a profile step failed) and the new ONUs (authorised and
// bound to the profiles). New ONUs get their WANs per ONU (the Pri profile is a no-op on V-SOL V1.0.5 and is never used).
func (d *Dialect) buildONUs(want Desired, run *Running, p Plan) Plan {
	// ONUs, grouped per PON port.
	used := map[int][]int{}
	for pon, l := range run.ONUs {
		for _, o := range l {
			used[pon] = append(used[pon], o.ID)
		}
	}
	byPON := map[int][]DesiredONU{}
	for _, o := range want.ONUs {
		byPON[o.PON] = append(byPON[o.PON], o)
	}
	var pons []int
	for k := range byPON {
		pons = append(pons, k)
	}
	sort.Ints(pons)
	// The connections of the new ONUs come after every PON port's adds: they boot at the same time.
	var conns []Step
	for _, pon := range pons {
		hdr := d.PONEnter(pon)[0]
		var lines, have []string  // new ONUs, ONUs already on the OLT
		var conn, haveConn []Step // their connections (WANs, TR-069 login), one step per ONU
		connStep := func(id int, l []string, independent bool) Step {
			return Step{Title: fmt.Sprintf("PON %d: connections (ONU %d)", pon, id), Lines: append(append(d.PONEnter(pon), l...), d.PONExit()...),
				Independent: independent, WaitPON: pon, WaitONU: id}
		}
		for _, o := range byPON[pon] {
			id := o.ID
			if _, ro, ok := run.ONUBySerial(o.Serial); ok && !o.Add {
				id = ro.ID
			}
			if o.Add {
				if _, _, on := run.ONUBySerial(o.Serial); on {
					continue // already authorised (somebody else added it meanwhile)
				}
				if id == 0 {
					n, ok := NextFreeID(used[pon])
					if !ok {
						p.Warnings = append(p.Warnings, fmt.Sprintf("PON %d has no free ONU id for %s", pon, o.Serial))
						continue
					}
					id = n
				}
				used[pon] = append(used[pon], id)
				lines = append(lines, d.ONUAddLine(id, want.ONUProfile, o.Serial))
				p.Adds = append(p.Adds, PlanAdd{PON: pon, ID: id, Serial: o.Serial, EquipmentID: o.EquipmentID, Label: o.Label})
				// New ONUs get the line and service profiles, then their WANs per ONU: the Pri profile body does not
				// stick on V-SOL V1.0.5, so it is never used. The WAN lines are the bench's known-good ONU.
				if want.LineProfile != "" {
					lines = append(lines, d.ONUBindLine(id, "line", want.LineProfile))
				}
				if want.SrvProfile != "" {
					lines = append(lines, d.ONUBindLine(id, "srv", want.SrvProfile))
				}
				if want.InternetVLAN > 0 {
					conn = append(conn, connStep(id, d.ONUFullWANLines(id, want.InternetVLAN, want.TR069VLAN, want.ACS), false))
				}
				if descWord(o.Label) != "" {
					lines = append(lines, d.ONUDescLine(id, o.Label))
				}
				continue
			} else if id == 0 {
				continue
			}
			// An ONU that is on the OLT already keeps what it has; only what is missing is added. It is not given the
			// Pri profile (its own WAN lines would be doubled): the TR-069 WAN is added to it line by line.
			if want.LineProfile != "" && !o.TR069Only {
				if l := d.ONUBindLine(id, "line", want.LineProfile); !run.Has(hdr, l) {
					have = append(have, l)
				}
			}
			if want.SrvProfile != "" && !o.TR069Only {
				if l := d.ONUBindLine(id, "srv", want.SrvProfile); !run.Has(hdr, l) {
					have = append(have, l)
				}
			}
			_, ro, on := run.ONUBySerial(o.Serial)
			var l []string
			if on && !o.TR069Only && (ownProfiles(ro, want) || !hasOwnWAN(ro)) && d.plainWANs(ro, want) {
				if !hasOwnWAN(ro) {
					p.Warnings = append(p.Warnings, fmt.Sprintf("ONU %d on PON %d (%s) has no connection on the OLT. The plan gives it the internet and TR-069 connections, which replace any that were set on the box itself.", id, pon, o.Serial))
				}
				l = d.missingWANs(ro, want)
			} else if want.ACS != nil && want.TR069VLAN > 0 {
				l = d.existingONUTR069(id, run, pon, want)
			}
			if len(l) > 0 {
				haveConn = append(haveConn, connStep(id, l, true))
			}
		}
		if len(have) > 0 {
			p.Steps = append(p.Steps, Step{Title: fmt.Sprintf("PON %d: ONUs already on the OLT", pon),
				Lines: append(append(d.PONEnter(pon), have...), d.PONExit()...), Independent: true})
		}
		conns = append(conns, haveConn...)
		if len(lines) > 0 {
			p.Steps = append(p.Steps, Step{Title: fmt.Sprintf("PON %d: new ONUs", pon),
				Lines: append(append(d.PONEnter(pon), lines...), d.PONExit()...), NewONUs: pon})
		}
		conns = append(conns, conn...)
	}
	p.Steps = append(p.Steps, conns...)
	return p
}

var (
	wanIdxRE = regexp.MustCompile(`\bwan_adv index (\d+)\b`)
	wanTRRE  = regexp.MustCompile(`\bwan_adv index \d+ route mode tr069\b`)
)

// ownProfiles: the ONU has the server's line and service profile, so the server (or somebody following it) set it up.
func ownProfiles(ro RunONU, want Desired) bool {
	return want.LineProfile != "" && want.SrvProfile != "" &&
		hasLine(ro, fmt.Sprintf("onu %d profile line name %s", ro.ID, want.LineProfile)) &&
		hasLine(ro, fmt.Sprintf("onu %d profile srv name %s", ro.ID, want.SrvProfile))
}

// fullWANs is ONUFullWANLines for an ONU, without the TR-069 WAN when there is no ACS or management VLAN.
func (d *Dialect) fullWANs(id int, want Desired) []string {
	return d.ONUFullWANLines(id, want.InternetVLAN, want.TR069VLAN, want.ACS)
}

// plainWANs: every WAN line the OLT has for the ONU is one the server would send, so what is there is the whole set, or the
// part of it that was sent before the ONU, the session or a line failed. An ONU with any other WAN line (another mode or VLAN,
// a bridge, a Pri profile) was set up on purpose and its WANs are not rewritten.
func (d *Dialect) plainWANs(ro RunONU, want Desired) bool {
	if want.InternetVLAN <= 0 {
		return false
	}
	ours := map[string]bool{}
	for _, l := range d.fullWANs(ro.ID, want) {
		ours[Norm(l)] = true
	}
	for _, l := range ro.Lines {
		n := Norm(l)
		if strings.HasPrefix(n, fmt.Sprintf("onu %d profile pri ", ro.ID)) {
			return false
		}
		if strings.HasPrefix(n, fmt.Sprintf("onu %d pri wan_adv ", ro.ID)) && !ours[n] {
			return false
		}
	}
	return true
}

// missingWANs is what an ONU with plainWANs lacks. The commit is not a line of the configuration, so nothing shows whether it
// was given: tr069_mng is always sent after it, and while that is missing the commit is sent (again). With tr069_mng there the
// set went through to its end, and what still differs is left alone (a line this firmware prints otherwise, or a change made
// by hand).
func (d *Dialect) missingWANs(ro RunONU, want Desired) []string {
	id := ro.ID
	addRoute, commit, mng := fmt.Sprintf("onu %d pri wan_adv add route", id), fmt.Sprintf("onu %d pri wan_adv commit", id), fmt.Sprintf("onu %d pri tr069_mng enable", id)
	hasMng, adds, top := false, 0, 0
	for _, l := range ro.Lines {
		if Norm(l) == addRoute {
			adds++
		}
		if m := wanIdxRE.FindStringSubmatch(Norm(l)); m != nil {
			if n, _ := strconv.Atoi(m[1]); n > top {
				top = n
			}
		}
		if strings.HasPrefix(Norm(l), mng) {
			hasMng = true
		}
	}
	if hasMng && top > 0 {
		return nil
	}
	if adds < top {
		adds = top // a WAN with lines is there, whatever shows of its "add"
	}
	var out []string
	var last string
	for _, l := range d.fullWANs(id, want) {
		switch {
		case l == addRoute:
			if adds--; adds < 0 {
				out = append(out, l)
			}
		case l == commit:
		case strings.HasPrefix(l, mng):
			if !hasMng {
				last = l
			}
		case !hasLine(ro, l):
			out = append(out, l)
		}
	}
	if len(out) == 0 && last == "" {
		return nil
	}
	if out = append(out, commit); last != "" {
		out = append(out, last)
	}
	return out
}

func hasLine(ro RunONU, line string) bool {
	for _, l := range ro.Lines {
		if Norm(l) == Norm(line) {
			return true
		}
	}
	return false
}

// hasVLAN: WAN idx of the ONU has a VLAN line.
func hasVLAN(lines []string, id, idx int) bool {
	for _, l := range lines {
		if strings.HasPrefix(l, fmt.Sprintf("onu %d pri wan_adv index %d vlan ", id, idx)) {
			return true
		}
	}
	return false
}

// hasOtherWAN: the ONU has a WAN with a mode besides WAN idx.
func hasOtherWAN(lines []string, id, idx int) bool {
	for _, l := range lines {
		if m := wanIdxRE.FindStringSubmatch(l); m != nil && m[1] != strconv.Itoa(idx) && strings.Contains(l, " route mode ") {
			return true
		}
	}
	return false
}

// existingONUTR069 is what an ONU that is already on the OLT lacks for TR-069: a TR-069 WAN and the OMCI TR-069 login.
func (d *Dialect) existingONUTR069(id int, run *Running, pon int, want Desired) []string {
	var lines []string
	for _, e := range run.ONUs[pon] {
		if e.ID == id {
			lines = e.Lines
		}
	}
	hasWAN, hasMng, top, adds, tr := false, false, 0, 0, 0
	for _, l := range lines {
		if l == fmt.Sprintf("onu %d pri wan_adv add route", id) || l == fmt.Sprintf("onu %d pri wan_adv add bridge", id) {
			adds++
		}
		if strings.HasPrefix(l, fmt.Sprintf("onu %d profile pri ", id)) {
			return nil // bound to a Pri profile: the profile has the TR-069 WAN
		}
		if wanTRRE.MatchString(l) {
			hasWAN = true
			if m := wanIdxRE.FindStringSubmatch(l); m != nil {
				tr, _ = strconv.Atoi(m[1])
			}
		}
		if strings.HasPrefix(l, fmt.Sprintf("onu %d pri tr069_mng enable", id)) {
			hasMng = true
		}
		if m := wanIdxRE.FindStringSubmatch(l); m != nil {
			if n, _ := strconv.Atoi(m[1]); n > top {
				top = n
			}
		}
	}
	all := d.ONUWANLines(id, top+1, want.TR069VLAN, *want.ACS)
	switch {
	case hasWAN && hasMng:
		return nil
	case hasWAN && !hasVLAN(lines, id, tr): // it was cut short: the VLAN is the WAN's last line
		return d.ONUWANLines(id, tr, want.TR069VLAN, *want.ACS)[2:]
	case hasWAN && hasOtherWAN(lines, id, tr):
		return all[len(all)-2:] // the WANs are there, the login is not; nothing shows whether they were committed
	case hasWAN:
		// The OLT shows the TR-069 WAN and no other: the internet WAN may be set on the box itself, and a commit would replace
		// it. The login only.
		return all[len(all)-1:]
	case adds > top:
		// A WAN was added but never given an index line (a batch that stopped right after "wan_adv add"): that WAN is
		// index top+1, so it is configured instead of adding another one.
		return all[1:]
	}
	return all
}
