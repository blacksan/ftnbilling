package olt

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"ispbill/internal/store"
)

const (
	testACSPass = "Pa55word99ZZ"
	testACSUser = "odin-a1b2c3"
)

func (e *env) withACS() {
	e.svc.o.ACS = func() *ACS {
		return &ACS{URL: "http://10.99.0.1:7547/", User: testACSUser, Pass: testACSPass, InformSeconds: 300}
	}
}

func (e *env) noSecretsAnywhere(t *testing.T, texts ...string) {
	t.Helper()
	all := append([]string{e.auditText(), e.alertText()}, texts...)
	for _, s := range all {
		for _, secret := range []string{testACSPass, testACSUser} {
			if strings.Contains(s, secret) {
				t.Fatalf("the ACS login (%q) leaked:\n%s", secret, s)
			}
		}
	}
}

// The ACS URL and the shared login go to the OLT per ONU (tr069_mng), are hidden in every plan, audit text and
// result, and do not change the plan's hash.
func TestPlanTR069PerONUAndLoginHidden(t *testing.T) {
	e := newEnv(t)
	e.withACS()
	e.f.SetRunning("")
	e.f.AutoFind = [][2]string{{"1", "VSOL00000001"}}
	if err := e.svc.Poll(context.Background(), oltID, true); err != nil {
		t.Fatal(err)
	}
	e.enable(t)
	p, h, err := e.svc.Plan(context.Background(), oltID)
	if err != nil {
		t.Fatal(err)
	}
	all := strings.Join(p.Commands(), "\n")
	for _, want := range []string{
		"onu 1 pri wan_adv index 1 route mode internet mtu 1500", "onu 1 pri wan_adv index 1 vlan tag wan_vlan 100 0 qos enable",
		"onu 1 pri wan_adv index 2 route mode tr069", "onu 1 pri wan_adv index 2 route ipv4 dhcp", "onu 1 pri wan_adv index 2 vlan tag wan_vlan 99 0",
		"onu 1 pri tr069_mng enable acs_server url http://10.99.0.1:7547/ username " + testACSUser + " password " + testACSPass +
			" certificate disable inform enable inform_interval 300 reverse_connection username " + testACSUser + " password " + testACSPass,
	} {
		if !strings.Contains(all, want) {
			t.Errorf("plan lacks %q:\n%s", Redact(want), Redact(all))
		}
	}
	if strings.Contains(all, "web UI") || strings.Contains(strings.Join(p.Notes, " "), "web UI") {
		t.Error("the plan still sends the owner to the OLT web UI for TR-069")
	}
	shown := p.Display()
	var b strings.Builder
	for _, st := range shown.Steps {
		b.WriteString(strings.Join(st.Lines, "\n"))
	}
	if strings.Contains(b.String(), testACSPass) || strings.Contains(b.String(), testACSUser) || !strings.Contains(b.String(), "tr069_mng enable acs_server url http://10.99.0.1:7547/") {
		t.Fatalf("display copy not redacted:\n%s", b.String())
	}
	// The hash does not depend on the secret.
	e.svc.o.ACS = func() *ACS {
		return &ACS{URL: "http://10.99.0.1:7547/", User: "odin-other1", Pass: "AnotherPass12", InformSeconds: 300}
	}
	if _, h2, _ := e.svc.Plan(context.Background(), oltID); h2 != h {
		t.Fatalf("the plan hash changed with the secret: %s %s", h, h2)
	}
	e.withACS()
	res, err := e.svc.Apply(context.Background(), oltID, h, "owner")
	if err != nil {
		t.Fatal(err)
	}
	// The OLT got the real login; nothing the server keeps or shows has it.
	if !strings.Contains(strings.Join(e.f.Lines(), "\n"), "password "+testACSPass) {
		t.Fatal("the OLT was not given the login")
	}
	sent := strings.Join(res.Sent, "\n")
	var tr []string
	for _, en := range res.Entries {
		tr = append(tr, en.Cmd, en.Out, en.Err)
	}
	e.noSecretsAnywhere(t, sent, strings.Join(tr, "\n"), strings.Join(res.Remaining, "\n"))
	if !res.Verified {
		t.Fatalf("not verified: %v", res.Remaining)
	}
	if _, err := e.svc.Backup(context.Background(), oltID, "manual", "owner"); err != nil {
		t.Fatal(err)
	}
	st := e.state()
	_, text, err := e.svc.BackupText(oltID, st.Backups[len(st.Backups)-1].ID)
	if err != nil {
		t.Fatal(err)
	}
	e.noSecretsAnywhere(t, text)
	if p2, _, _ := e.svc.Plan(context.Background(), oltID); !p2.Empty() {
		t.Fatalf("second plan not empty: %s", Redact(strings.Join(p2.Commands(), "\n")))
	}
}

// Without an ACS (off, or no login yet) the plan has no TR-069 lines and says so.
func TestPlanWithoutACS(t *testing.T) {
	e := newEnv(t)
	e.f.SetRunning("")
	p, _, err := e.svc.Plan(context.Background(), oltID)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(strings.Join(p.Commands(), "\n"), "tr069") && strings.Contains(strings.Join(p.Commands(), "\n"), "tr069_mng") {
		t.Fatal("tr069_mng planned without an ACS")
	}
	if !strings.Contains(strings.Join(p.Notes, " "), "no TR-069 lines") {
		t.Fatalf("notes: %v", p.Notes)
	}
	// A login the CLI cannot take as one word is not sent.
	e.svc.o.ACS = func() *ACS { return &ACS{URL: "http://10.99.0.1:7547/", User: "a b", Pass: "x", InformSeconds: 300} }
	p, _, _ = e.svc.Plan(context.Background(), oltID)
	if strings.Contains(strings.Join(p.Commands(), "\n"), "tr069_mng") || !strings.Contains(strings.Join(p.Notes, " "), "one word") {
		t.Fatalf("a bad login was planned: %v", p.Notes)
	}
}

// An ONU that is on the OLT already (the bench's ONU 1) gets a second WAN index for TR-069 and the OMCI login, line
// by line; it is not bound to the Pri profile (its internet WAN would be doubled).
func TestPlanExistingONUGetsTR069WAN(t *testing.T) {
	e := newEnv(t)
	e.withACS()
	_ = e.st.Update(func(d *store.Data) error {
		x := d.Equipment["ont1"]
		x.OLTID, x.PONPort = oltID, 1
		d.Equipment["ont1"] = x
		return nil
	})
	e.f.SetRunning(base + `interface gpon 0/1
  onu add 1 profile default sn VSOL00000001
  onu 1 profile line name line_hgu
  onu 1 profile srv name srv_hgu
  onu 1 pri wan_adv add route
  onu 1 pri wan_adv index 1 route mode internet mtu 1500
  onu 1 pri wan_adv index 1 route ipv4 dhcp nat enable
  onu 1 pri wan_adv index 1 vlan tag wan_vlan 100 0 qos enable
  onu 1 pri wan_adv index 1 bind lan lan1 lan2 lan3 lan4
  onu 1 pri wan_adv index 1 bind ssid ssid1
`)
	e.enable(t)
	p, h, err := e.svc.Plan(context.Background(), oltID)
	if err != nil {
		t.Fatal(err)
	}
	got := strings.Join(redactAll(p.Commands()), "\n")
	for _, want := range []string{"interface gpon 0/1", "onu 1 pri wan_adv add route", "onu 1 pri wan_adv index 2 route mode tr069", "onu 1 pri wan_adv index 2 route ipv4 dhcp",
		"onu 1 pri wan_adv index 2 vlan tag wan_vlan 99 0", "onu 1 pri wan_adv commit", "onu 1 pri tr069_mng enable acs_server url http://10.99.0.1:7547/"} {
		if !strings.Contains(got, want) {
			t.Errorf("plan lacks %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "index 1") || strings.Contains(got, "profile pri") || strings.Contains(got, "onu 1 profile") {
		t.Errorf("the plan touches what the ONU already has:\n%s", got)
	}
	if _, err := e.svc.Apply(context.Background(), oltID, h, "owner"); err != nil {
		t.Fatal(err)
	}
	if p2, _, _ := e.svc.Plan(context.Background(), oltID); !p2.Empty() {
		t.Fatalf("not idempotent: %s", Redact(strings.Join(p2.Commands(), "\n")))
	}
	e.noSecretsAnywhere(t)
	// Only the login line is missing when the WANs are there already; the commit goes before it, as nothing shows it was given.
	e.f.SetRunning(base + `interface gpon 0/1
  onu add 1 profile default sn VSOL00000001
  onu 1 profile line name line_hgu
  onu 1 profile srv name srv_hgu
` + wan1a + wan1b + wan2)
	p, _, _ = e.svc.Plan(context.Background(), oltID)
	var c []string
	for _, st := range p.Steps {
		if st.Title == "PON 1: connections (ONU 1)" {
			c = st.Lines
			if !st.Independent {
				t.Error("the step of ONUs already on the OLT is not independent")
			}
		}
	}
	if len(c) != 4 || c[1] != "onu 1 pri wan_adv commit" || !strings.HasPrefix(c[2], "onu 1 pri tr069_mng enable") {
		t.Fatalf("%s", Redact(strings.Join(c, "\n")))
	}
}

// The OLT's own auto-learn is a finding while provisioning is off and an owner-visible plan step once it is on.
func TestAutoLearnFindingAndStep(t *testing.T) {
	e := newEnv(t)
	e.f.SetRunning(base + "interface gpon 0/1\n  onu auto-learn\n  plug_and_play enable vlan 1\n")
	p, _, err := e.svc.Plan(context.Background(), oltID)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(p.Warnings, "\n"), "Auto-learn is on: the OLT accepts any ONU by itself") {
		t.Fatalf("warnings: %v", p.Warnings)
	}
	if strings.Contains(strings.Join(p.Commands(), "\n"), "auto-learn") {
		t.Fatalf("auto-learn is turned off with provisioning off: %v", p.Commands())
	}
	if err := e.svc.Poll(context.Background(), oltID, true); err != nil {
		t.Fatal(err)
	}
	if f := strings.Join(e.state().Status.Findings, "\n"); !strings.Contains(f, "Auto-learn is on: the OLT accepts any ONU by itself") {
		t.Fatalf("the finding is not on the OLT page: %v", e.state().Status.Findings)
	}
	e.enable(t)
	p, h, err := e.svc.Plan(context.Background(), oltID)
	if err != nil {
		t.Fatal(err)
	}
	var step *Step
	for i := range p.Steps {
		if strings.Contains(p.Steps[i].Title, "stop the OLT authorising ONUs by itself") {
			step = &p.Steps[i]
		}
	}
	if step == nil || strings.Join(step.Lines, "|") != "interface gpon 0/1|no onu auto-learn|plug_and_play disable|exit" {
		t.Fatalf("steps: %+v", p.Steps)
	}
	if _, err := e.svc.Apply(context.Background(), oltID, h, "owner"); err != nil {
		t.Fatal(err)
	}
	p, _, _ = e.svc.Plan(context.Background(), oltID)
	if !p.Empty() || len(p.Warnings) != 0 {
		t.Fatalf("after the change: %v %v", p.Commands(), p.Warnings)
	}
}

// The OLT prints the serial in lower-case hex; the inventory has upper case. The line is sent in the OLT's own form
// (vendor letters upper case, hex lower case), and reading it back matches the inventory.
func TestSerialCaseRoundTrip(t *testing.T) {
	e := newEnv(t)
	_ = e.st.Update(func(d *store.Data) error {
		x := d.Equipment["ont1"]
		x.Serial = "VSOL00127E0F"
		d.Equipment["ont1"] = x
		return nil
	})
	e.f.SetRunning(base)
	e.f.AutoFind = [][2]string{{"1", "vsol00127e0f"}}
	if err := e.svc.Poll(context.Background(), oltID, true); err != nil {
		t.Fatal(err)
	}
	e.enable(t)
	p, h, err := e.svc.Plan(context.Background(), oltID)
	if err != nil || len(p.Adds) != 1 || p.Adds[0].Serial != "VSOL00127E0F" {
		t.Fatalf("%+v %v", p.Adds, err)
	}
	res, err := e.svc.Apply(context.Background(), oltID, h, "owner")
	if err != nil || !res.Verified {
		t.Fatalf("%v %v", err, res.Remaining)
	}
	joined := strings.Join(e.f.Lines(), "\n")
	if !strings.Contains(joined, "onu add 1 profile default sn VSOL00127e0f") {
		t.Fatalf("not sent in the OLT's form:\n%s", joined)
	}
	if !strings.Contains(e.f.Running(), "sn VSOL00127e0f") {
		t.Fatalf("the fake does not print the serial like the bench OLT:\n%s", e.f.Running())
	}
	if err := e.svc.Poll(context.Background(), oltID, true); err != nil {
		t.Fatal(err)
	}
	if on := e.state().Status.ONUs; len(on) != 1 || on[0].Serial != "VSOL00127E0F" {
		t.Fatalf("%+v", on)
	}
}

// show version only works in configuration mode and the ONU tables only inside the PON interface: the poll uses them
// that way and no command is refused.
func TestPollUsesBenchModes(t *testing.T) {
	e := newEnv(t)
	e.f.SetRunning(base)
	if err := e.svc.Poll(context.Background(), oltID, true); err != nil {
		t.Fatal(err)
	}
	st := e.state()
	if !st.Status.OK || st.Status.Raw != "" || st.Status.Model != "V1600GS-R" {
		t.Fatalf("%+v", st.Status)
	}
	lines := e.f.Lines()
	for i, l := range lines {
		if strings.HasPrefix(l, "show onu ") {
			ok := false
			for j := i - 1; j >= 0; j-- {
				if strings.HasPrefix(lines[j], "interface gpon") {
					ok = true
					break
				}
				if lines[j] == "exit" || lines[j] == "end" {
					break
				}
			}
			if !ok {
				t.Fatalf("%q was sent outside a PON interface: %v", l, lines)
			}
		}
	}
}

// A default route the OLT already has is never doubled or replaced by the plan; it is a warning instead.
func TestPlanKeepsAnExistingDefaultRoute(t *testing.T) {
	d := VSOL()
	want := Desired{InternetVLAN: 100, MgmtVLAN: 98, MgmtIP: "10.7.3.2", MgmtMask: "255.255.255.248", MgmtGateway: "10.7.3.1"}
	for _, tc := range []struct {
		run   string
		route bool
	}{
		{"vlan 1\nexit\n", true},
		{"ip route 0.0.0.0/0 10.7.3.1\n", false},
		{"ip route 0.0.0.0/0 192.168.8.1\n", false},
		{"ip route 0.0.0.0 0.0.0.0 192.168.8.1\n", false},
	} {
		p := d.BuildPlan(want, ParseRunning(tc.run))
		got := strings.Contains(strings.Join(p.Commands(), "\n"), "ip route 0.0.0.0/0 10.7.3.1")
		if got != tc.route {
			t.Errorf("%q: default route planned %v, want %v", tc.run, got, tc.route)
		}
		if strings.Contains(tc.run, "192.168.8.1") && !strings.Contains(strings.Join(p.Warnings, " "), "already has a default route (via 192.168.8.1)") {
			t.Errorf("%q: no warning: %v", tc.run, p.Warnings)
		}
	}
}

// A batch that stopped right after "onu 1 pri wan_adv add route" leaves a WAN with no index lines: the next plan
// configures that WAN (index 2) instead of adding a third one.
func TestPlanReusesAHalfMadeWAN(t *testing.T) {
	d := VSOL()
	acs := &ACS{URL: "http://10.99.0.1:7547/", User: testACSUser, Pass: testACSPass, InformSeconds: 300}
	want := Desired{InternetVLAN: 100, TR069VLAN: 99, ACS: acs, ONUs: []DesiredONU{{PON: 1, ID: 1, Serial: "VSOL00127E0F"}}, OnlyONUs: true}
	base := "interface gpon 0/1\nonu add 1 profile default sn VSOL00127e0f\nonu 1 pri wan_adv add route\nonu 1 pri wan_adv index 1 route mode internet mtu 1500\n"
	for _, tc := range []struct {
		extra string
		add   bool
	}{{"", true}, {"onu 1 pri wan_adv add route\n", false}} {
		cmds := strings.Join(d.BuildPlan(want, ParseRunning(base+tc.extra+"exit\n")).Commands(), "\n")
		if strings.Contains(cmds, "onu 1 pri wan_adv add route") != tc.add || !strings.Contains(cmds, "onu 1 pri wan_adv index 2 route mode tr069") {
			t.Errorf("%q:\n%s", tc.extra, Redact(cmds))
		}
	}
}

func TestPlanSkipsVLAN98WhenManagedThroughTheOLTMgmtPort(t *testing.T) {
	for _, via := range []bool{false, true} {
		st := newEnv(t)
		st.st.Update(func(d *store.Data) error {
			s := d.Sites[siteID]
			if via {
				s.OLTMgmtPort = "ether7"
				o := d.Equipment[oltID] // a factory OLT: an address in 10.7.<n>.0/29 is managed on VLAN 98 even with the port
				o.MgmtIP = "192.168.8.200"
				d.Equipment[oltID] = o
			} else {
				s.OLTMgmtPort = ""
			}
			d.Sites[siteID] = s
			return nil
		})
		var w Desired
		st.st.View(func(d *store.Data) {
			var err error
			w, _, err = BuildDesired(d, d.Equipment[oltID], st.state(), nil, nil, false, VSOL(), nil)
			if err != nil {
				t.Fatal(err)
			}
		})
		txt := strings.Join(VSOL().BuildPlan(w, &Running{VLANs: map[int]bool{}}).Commands(), "\n")
		has := strings.Contains(txt, "vlan 98") // "vlan 98" and "switchport hybrid vlan 98 tagged"
		if via && has {
			t.Errorf("management port: the plan still has VLAN 98 lines:\n%s", txt)
		}
		if !via && !has {
			t.Errorf("manual path: the plan lost VLAN 98 lines:\n%s", txt)
		}
	}
}

// withoutPri is base with its Pri profile block left out (rest unchanged).
func withoutPri(t *testing.T, extra string) string {
	t.Helper()
	i := strings.Index(base, "profile pri id 1 name odin_pri\n")
	j := strings.Index(base[i:], "  commit\n")
	if i < 0 || j < 0 {
		t.Fatal("base changed")
	}
	return base[:i] + base[i+j+len("  commit\n"):] + extra
}

const onu1 = `interface gpon 0/1
  onu add 1 profile default sn VSOL00000001
  onu 1 profile line name line_hgu
  onu 1 profile srv name srv_hgu
`

// The Pri profile is a no-op on V-SOL V1.0.5 (its body never sticks), so the plan neither makes it nor binds ONUs to it, and
// an empty one on the OLT changes nothing: a new ONU gets both WANs per ONU (internet index 1, TR-069 index 2), committed, in
// a step of its own that waits for the ONU. An ONU already on the OLT without any WAN gets the same, independently.
func TestPlanNewONUGetsPerONUWANs(t *testing.T) {
	d := VSOL()
	acs := &ACS{URL: "http://10.99.0.1:7547/", User: testACSUser, Pass: testACSPass, InformSeconds: 300}
	want := Desired{InternetVLAN: 100, TR069VLAN: 99, LineProfile: d.DefaultLine, SrvProfile: d.DefaultSrv, PriProfile: d.DefaultPri, ONUProfile: "default", ACS: acs,
		ONUs: []DesiredONU{{PON: 1, Serial: "VSOL00000001"}, {PON: 1, Serial: "VSOL00000009", Add: true, Label: "B2"}}}
	for name, text := range map[string]string{
		"empty pri profile": withoutPri(t, "profile pri id 1 name odin_pri\nexit\n"+onu1),
		"no pri profile":    withoutPri(t, onu1),
	} {
		p := d.BuildPlan(want, ParseRunning(text))
		var have, added, conn *Step
		for i := range p.Steps {
			st := &p.Steps[i]
			switch st.Title {
			case "PON 1: connections (ONU 1)":
				have = st
			case "PON 1: new ONUs":
				added = st
			case "PON 1: connections (ONU 2)":
				conn = st
			}
			if strings.HasPrefix(st.Title, "Pri profile") {
				t.Fatalf("%s: the plan makes a Pri profile: %v", name, st.Lines)
			}
		}
		if len(p.Warnings) != 1 || !strings.Contains(p.Warnings[0], "ONU 1 on PON 1 (VSOL00000001) has no connection on the OLT") {
			t.Errorf("%s: warnings: %v", name, p.Warnings)
		}
		if have == nil || !have.Independent || have.WaitONU != 1 || !strings.Contains(strings.Join(have.Lines, "\n"), "onu 1 pri tr069_mng enable") ||
			!strings.Contains(strings.Join(have.Lines, "\n"), "onu 1 pri wan_adv index 1 route mode internet") {
			t.Fatalf("%s: existing ONU step: %+v", name, have)
		}
		if added == nil || added.Independent || added.NewONUs != 1 || strings.Contains(strings.Join(added.Lines, "\n"), " pri ") {
			t.Fatalf("%s: new ONU step: %+v", name, added)
		}
		if conn == nil || conn.Independent || conn.WaitONU != 2 || conn.WaitPON != 1 {
			t.Fatalf("%s: new ONU's connections: %+v", name, conn)
		}
		nl := strings.Join(conn.Lines, "\n")
		for _, w := range []string{
			"onu 2 pri wan_adv add route",
			"onu 2 pri wan_adv index 1 route mode internet mtu 1500", "onu 2 pri wan_adv index 1 route ipv4 dhcp nat enable",
			"onu 2 pri wan_adv index 1 vlan tag wan_vlan 100 0 qos enable", "onu 2 pri wan_adv index 1 bind lan lan1 lan2 lan3 lan4",
			"onu 2 pri wan_adv index 1 bind ssid ssid1", "onu 2 pri wan_adv index 2 route mode tr069", "onu 2 pri wan_adv index 2 route ipv4 dhcp",
			"onu 2 pri wan_adv index 2 vlan tag wan_vlan 99 0", "onu 2 pri wan_adv commit", "onu 2 pri tr069_mng enable",
		} {
			if !strings.Contains(nl, w) {
				t.Errorf("%s: new ONU lines lack %q:\n%s", name, w, Redact(nl))
			}
		}
		if strings.Contains(nl, "profile pri") {
			t.Fatalf("%s: new ONU lines have a Pri bind:\n%s", name, Redact(nl))
		}
	}
}

// The bench: after `profile line name line_hgu` the driver did not recognise the OLT's prompt and timed out. Any prompt of the
// OLT's host name (learned at the login) is a prompt, whatever its mode text, also when redrawn after an erase.
func TestUnusualProfilePromptsAreRecognised(t *testing.T) {
	for _, pp := range []string{"config-{kind}-profile:{name}", "profile-{kind}[1]", "{kind}-profile-1", "config-profile-{kind}-{name} id 1"} {
		t.Run(pp, func(t *testing.T) {
			e := newEnv(t)
			e.withACS()
			e.f.SetRunning("")
			e.f.ProfilePrompt, e.f.PromptRedraw = pp, true
			e.enable(t)
			_, h, err := e.svc.Plan(context.Background(), oltID)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := e.svc.Apply(context.Background(), oltID, h, "owner"); err != nil {
				t.Fatalf("apply: %v", err)
			}
			if !strings.Contains(strings.Join(e.f.Lines(), "\n"), "profile line name line_hgu") {
				t.Fatal("the profile was not sent")
			}
		})
	}
}

// A prompt that is not recognised ends in a timeout that shows what the OLT printed last (redacted).
func TestCommandTimeoutShowsTheLastOutput(t *testing.T) {
	e := newEnv(t)
	e.withACS()
	e.f.SetRunning("")
	e.f.ProfilePrompt = "x)\n(odd-prompt" // the last line is "(odd-prompt)# ": no host name in front
	e.svc.o.Timeout = time.Second
	e.enable(t)
	_, h, err := e.svc.Plan(context.Background(), oltID)
	if err != nil {
		t.Fatal(err)
	}
	_, err = e.svc.Apply(context.Background(), oltID, h, "owner")
	if err == nil || !errors.Is(err, ErrTimeout) || !strings.Contains(err.Error(), `the OLT showed last: "`) || !strings.Contains(err.Error(), "(odd-prompt)#") {
		t.Fatalf("%v", err)
	}
	if !strings.Contains(e.auditText(), "(odd-prompt)#") {
		t.Fatalf("audit: %s", e.auditText())
	}
	e.noSecretsAnywhere(t, err.Error())
}
