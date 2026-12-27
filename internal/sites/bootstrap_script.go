package sites

import (
	"bytes"
	_ "embed"
	"errors"
	"fmt"
	"ispbill/internal/objname"
	"net"
	"net/netip"
	"net/url"
	"regexp"
	"strings"
	"text/template"
	"time"

	"ispbill/internal/billing"
	"ispbill/internal/store"
)

//go:embed bootstrap.rsc.tmpl
var bootstrapTmplSrc string

// File names on the router.
const (
	// MgmtWinboxComment and MgmtICMPComment mark the input accepts of the remote-WinBox subnet.
	MgmtWinboxComment = objname.Comment + "mgmt winbox"
	MgmtICMPComment   = objname.Comment + "mgmt icmp"

	SetupFile = objname.Name + "setup.rsc"
	ResetFile = objname.Name + "reset.rsc"
	// The file names of routers set up before the rename: the paste line removes them with the current ones.
	LegacySetupFile = objname.LegacyName + "setup.rsc"
	LegacyResetFile = objname.LegacyName + "reset.rsc"
	// wgNoFwdIn and inputDropRest are the rules the snippets place their own rules above.
	wgNoFwdIn     = objname.Comment + "wg no forward in"
	inputDropRest = objname.Comment + "input drop rest"

	// ResetWindow is how long after the setup script was fetched the reset stub is served.
	ResetWindow = 5 * time.Minute
)

// BootstrapInput is everything the server decides before it renders the
// bootstrap script. The script has no router-side variables to fill in.
type BootstrapInput struct {
	Site       store.Site // with defaults applied
	PPPoEPass  string     // opened from the sealed password; only for pppoe
	PrivateKey string     // the router's WireGuard private key (never stored)
	RESTPass   string
	ServerPub  string // the server's WireGuard public key
	Endpoint   string // host:port the router dials
	WGSubnet   netip.Prefix
	// MgmtSubnet is the remote-WinBox subnet (the server's wg-mgmt interface):
	// the router accepts WinBox from it through the tunnel. Zero means DefaultMgmtRange.
	MgmtSubnet netip.Prefix
	PublicBase string // https://billing.example.co.ke
	PublicIP   string // the server's public address (walled flats are sent here)
	Generated  time.Time
	// NoCheck: the admin used the "no certificate check" command (router with a
	// wrong clock or no CA store): the report POST skips the check too.
	NoCheck bool
	// ROSVersion is the router's RouterOS version from the fetch User-Agent
	// ("7.25.1"); 7.13 and newer get ":onerror" section wrappers with the real
	// error text, anything else the old form. See secwrap.go.
	ROSVersion string
	// Brand names the install in the script's header and its refusal text (cfg.BrandName; "ISP billing" when
	// empty).
	Brand string
	// Token is the token the router fetched with; the script uses it to POST
	// its report to /j/{token}/report.
	Token string
	// NetflowPort is the server's traffic-flow port; 0 leaves traffic-flow alone.
	NetflowPort int
	// ONU management (TR-069): used when the site has a management subnet (Site.ONUMgmtN > 0). ACSPort and ACSURL
	// are the ACS the ONUs are pointed to (zero values mean tcp/7547 on the tunnel address); CRPorts the
	// connection-request ports the server may use towards the ONUs (empty = 7547, 30005 and 58000).
	ACSPort int
	ACSURL  string
	CRPorts []int
	// OLTs are the router's OLTs that are managed on its OLT network (10.7.<n>.0/29, VLAN OLTVLAN): the script builds that
	// network again, so a rebuilt router reaches them with no second paste. None = the network is not made.
	OLTs    []OLTTarget
	OLTVLAN int
}

// bootstrapData is the template view of BootstrapInput.
type bootstrapData struct {
	SiteID, SiteName, Generated string
	Identity                    string
	ROSVersion                  string
	NeedPorts                   string // RouterOS array literal of the ports to wait for

	WGIface                          string
	MTU                              int
	PrivateKey, ServerPublicKey      string
	TunnelIP, ServerIP               string
	MgmtSubnet                       string // remote-WinBox subnet, e.g. 10.98.0.0/24
	EndpointHost                     string
	EndpointPort                     int
	RESTUser, RESTPass               string
	RESTPort                         int
	WANIface, WANMode                string
	WANAddress, WANGateway, WANDNS   string
	PPPoEUser, PPPoEPass             string
	PPPoEIface                       string
	LANPorts                         []string
	LAN                              LANPlan
	LANBridge, CustBridge            string
	OLTInterface, CustIface          string
	VLANID                           int
	VLANName                         string
	CustomerPorts                    []string
	Plan                             SubnetPlan
	DHCPServer, UnregList, UnregPool string
	// AccessMode is the customer data plane: "ipoe" (DHCP, section 5) or "pppoe"
	// (PPPoE server + RADIUS, PPPoELines). PPPoELines and Mangle are set only for pppoe.
	AccessMode  string
	PPPoELines  []string
	Mangle      []string
	DNSServers  string
	ONU         *ONUMgmtPlan
	ONUSetup    []string
	Filter, NAT []string
	AdminAllow  []AdminAllowEntry
	AdminList   string
	KeepUp      string // RouterOS array literal of the ports that stay on: the uplink and the admin ports
	NetflowPort int
	NoCheck     bool
	Token       string
	ReportPost  string
	Brand       string // the install's name, for the header and the refusal text
	// The earlier generation's names, removed before the build (see legacy.go).
	LegacyComments []string
	LegacyMenus    []string
	Legacy         legacyNames
	Files          []string
}

// rq escapes a value for use inside a RouterOS double-quoted string. A "$"
// is always escaped (a "$" followed by a name is a variable, and at the end of
// a string it is an error).
func rq(s string) string {
	s = strings.NewReplacer("\r", " ", "\n", " ", "\t", " ").Replace(s)
	return strings.NewReplacer(`\`, `\\`, `"`, `\"`, "$", `\$`).Replace(s)
}

// walled is the walled-garden rule set split by chain, as the bootstrap script
// and the walled.rules check/fix use it. The two "odin: ipoe dns" accepts of
// ipoeRuleSet are left out: "odin: customer dns" is the same accept.
type walled struct {
	Forward, Input, NAT []ipoeRule
}

func walledRules(plan SubnetPlan, publicIP string, restPort int) walled {
	f, n := ipoeRuleSet(plan, publicIP, restPort)
	var w walled
	for _, r := range f {
		switch {
		case strings.HasPrefix(r.Comment, objname.Comment+"ipoe dns "):
		case strings.HasPrefix(r.Args(), "chain=input"):
			w.Input = append(w.Input, r)
		default:
			w.Forward = append(w.Forward, r)
		}
	}
	w.NAT = n
	return w
}

// All is every rule of the set (filter first, then NAT).
func (w walled) All() []ipoeRule {
	var out []ipoeRule
	out = append(out, w.Forward...)
	out = append(out, w.Input...)
	return append(out, w.NAT...)
}

func ruleLine(table, args, comment string) string {
	return fmt.Sprintf(`  /ip/firewall/%s add %s comment="%s"`, table, args, rq(comment))
}

func (r ipoeRule) line() string {
	return ruleLine(r.Table, strings.ReplaceAll(r.Args(), "$ifc", CustomerBridge), r.Comment)
}

// bootstrapFirewall is the whole firewall of the router, top to bottom. The
// script owns the tables: nothing is opened on the WAN (the router dials the
// tunnel itself) and there is no FastTrack, so the flats' queues see traffic.
// For a pppoe building the customer-facing rules (walled garden, the customers'
// forward accept, the customer DNS input) are keyed on source address rather
// than the customer bridge, because PPPoE sessions are dynamic interfaces; the
// MSS clamp of the PPPoE path is returned in mangle. The ipoe path is
// unchanged.
func bootstrapFirewall(accessMode string, plan SubnetPlan, lan LANPlan, serverIP, mgmt, publicIP string, restPort int, onu *ONUMgmtPlan, olt *OLTMgmtPlan) (filter, nat, mangle []string) {
	pppoe := accessMode == store.AccessPPPoE
	f := func(args, comment string) { filter = append(filter, ruleLine("filter", args, comment)) }
	// Forward. The admin port rules come first of all: nothing above them can accept the admin LAN's traffic,
	// and the established/related accept below cannot let it out (see adminfw.go).
	for _, r := range adminRuleSet(lan.Network) {
		filter = append(filter, r.line())
	}
	var w walled
	var pppFwd, pppIn, pppNAT []ipoeRule
	if pppoe {
		pppFwd, pppIn, pppNAT = pppoeFirewall(plan, publicIP, restPort)
		for _, r := range pppFwd {
			filter = append(filter, r.line())
		}
	} else {
		w = walledRules(plan, publicIP, restPort)
		for _, r := range w.Forward {
			filter = append(filter, r.line())
		}
	}
	f("chain=forward action=accept connection-state=established,related", objname.Comment+"forward est/rel")
	f("chain=forward action=drop connection-state=invalid", objname.Comment+"forward drop invalid")
	// The ONU management network (TR-069) crosses the tunnel to the ACS and back: these accepts sit above the
	// two tunnel drops below, and the management VLAN may go nowhere else.
	var onuIn, oltIn, oltNAT []ipoeRule
	if olt != nil {
		var fwd []ipoeRule
		fwd, oltIn, oltNAT = olt.Rules()
		for _, r := range fwd {
			filter = append(filter, r.line())
		}
	}
	if onu != nil {
		var fwd []ipoeRule
		fwd, onuIn = onu.Rules()
		for _, r := range fwd {
			filter = append(filter, r.line())
		}
	}
	f("chain=forward action=drop in-interface="+WGInterface, wgNoFwdIn)
	f("chain=forward action=drop out-interface="+WGInterface, objname.Comment+"wg no forward out")
	if pppoe {
		// Admin LAN to customers by destination address (PPPoE sessions are not on the customer bridge).
		f("chain=forward action=accept in-interface-list=LAN dst-address="+plan.Network, objname.Comment+"lan to customers")
		// The customers' own forward accept was added above (pppoe customers to wan).
	} else {
		f("chain=forward action=accept in-interface-list=LAN out-interface="+CustomerBridge, objname.Comment+"lan to customers")
		f("chain=forward action=accept in-interface="+CustomerBridge+" out-interface-list=WAN", objname.Comment+"customers to wan")
	}
	f("chain=forward action=drop", objname.Comment+"forward drop rest")
	// Input.
	f("chain=input action=accept connection-state=established,related", objname.Comment+"input est/rel")
	f("chain=input action=drop connection-state=invalid", objname.Comment+"input drop invalid")
	f("chain=input action=drop protocol=udp dst-port=53 in-interface-list=WAN", objname.Comment+"no WAN DNS")
	f("chain=input action=drop protocol=tcp dst-port=53 in-interface-list=WAN", objname.Comment+"no WAN DNS")
	f(fmt.Sprintf("chain=input action=accept protocol=tcp in-interface=%s src-address=%s dst-port=%d", WGInterface, serverIP, restPort), objname.Comment+"wg rest")
	f(fmt.Sprintf("chain=input action=accept protocol=icmp in-interface=%s src-address=%s", WGInterface, serverIP), objname.Comment+"wg icmp")
	if pppoe {
		// RADIUS CoA/Disconnect from the billing server (udp 3799) over the tunnel; without this it would hit "wg drop other input".
		f(fmt.Sprintf("chain=input action=accept protocol=udp dst-port=3799 in-interface=%s src-address=%s", WGInterface, serverIP), objname.Comment+"pppoe radius coa")
	}
	// Remote WinBox: admin devices of the server's wg-mgmt interface arrive through the tunnel with their own
	// addresses (the server does not NAT them). Only WinBox (and ping) from that subnet; it sits before the drop.
	f(fmt.Sprintf("chain=input action=accept protocol=tcp dst-port=8291 src-address=%s in-interface=%s", mgmt, WGInterface), MgmtWinboxComment)
	f(fmt.Sprintf("chain=input action=accept protocol=icmp src-address=%s in-interface=%s", mgmt, WGInterface), MgmtICMPComment)
	f("chain=input action=drop in-interface="+WGInterface, objname.Comment+"wg drop other input")
	f("chain=input action=accept in-interface-list=LAN", objname.Comment+"lan input")
	if pppoe {
		for _, r := range pppIn {
			filter = append(filter, r.line())
		}
	} else {
		f("chain=input action=accept protocol=udp dst-port=53 in-interface="+CustomerBridge, custDNSComment)
		f("chain=input action=accept protocol=tcp dst-port=53 in-interface="+CustomerBridge, custDNSComment)
		f("chain=input action=accept protocol=udp dst-port=67 in-interface="+CustomerBridge, objname.Comment+"customer dhcp")
		f("chain=input action=accept protocol=icmp in-interface="+CustomerBridge, objname.Comment+"customer icmp")
	}
	for _, r := range append(oltIn, onuIn...) {
		filter = append(filter, r.line())
	}
	for _, r := range w.Input {
		filter = append(filter, r.line())
	}
	f("chain=input action=drop", inputDropRest)
	// NAT.
	n := func(args, comment string) { nat = append(nat, ruleLine("nat", args, comment)) }
	n("chain=srcnat action=masquerade out-interface-list=WAN src-address="+plan.Network, objname.Comment+"customer masquerade")
	// Only what the admin accept lets through (the billing site) ever meets this rule; without it that traffic could not come back.
	n("chain=srcnat action=masquerade out-interface-list=WAN src-address="+lan.Network, objname.Comment+"lan masquerade")
	if pppoe {
		for _, r := range pppNAT {
			nat = append(nat, r.line())
		}
		mangle = pppoeMangle(plan)
	} else {
		for _, r := range w.NAT {
			nat = append(nat, r.line())
		}
	}
	for _, r := range oltNAT {
		nat = append(nat, r.line())
	}
	return filter, nat, mangle
}

var identityBad = regexp.MustCompile(`[^A-Za-z0-9-]+`)

func identityOf(name string) string {
	id := strings.Trim(identityBad.ReplaceAllString(name, "-"), "-")
	if id == "" {
		id = "router"
	}
	return strings.ToUpper(objname.Tag) + "-" + id
}

// RenderBootstrap renders the one script that builds a blank router. It is
// deterministic for fixed input (the golden-file tests rely on that) and holds
// the router's WireGuard private key, REST password and (pppoe) the PPPoE
// password: it is single use and removes itself.
func RenderBootstrap(in BootstrapInput) ([]byte, error) {
	s := in.Site
	if s.TunnelIP == "" || s.RESTPort <= 0 || in.PrivateKey == "" || in.RESTPass == "" {
		return nil, errors.New("bootstrap script: the router is missing its tunnel address, REST port or credentials")
	}
	if ap, err := netip.ParseAddr(s.TunnelIP); err != nil || !in.WGSubnet.Contains(ap) {
		return nil, fmt.Errorf("bootstrap script: tunnel address %s is outside %s", s.TunnelIP, in.WGSubnet)
	}
	mgmt := in.MgmtSubnet
	if !mgmt.IsValid() {
		mgmt = DefaultMgmtRange
	}
	mgmt = mgmt.Masked()
	if err := ValidateNetMgmt(s, in.WGSubnet, mgmt); err != nil {
		return nil, fmt.Errorf("bootstrap script: %w", err)
	}
	host, port, err := splitEndpoint(in.Endpoint)
	if err != nil {
		return nil, err
	}
	if !ValidIface(s.RESTUser) || s.RESTUser == "admin" {
		return nil, fmt.Errorf("bootstrap script: REST user %q is not a safe name", s.RESTUser)
	}
	if ip, err := netip.ParseAddr(in.PublicIP); err != nil || !ip.Is4() {
		return nil, errors.New("bootstrap script: PUBLIC_IP is not set on the server: the walled houses could not reach the payment page")
	}
	plan, err := PlanSubnet(s.CustomerSubnet)
	if err != nil {
		return nil, err
	}
	lan, err := PlanLAN(s.LANSubnet)
	if err != nil {
		return nil, err
	}
	u, err := url.Parse(in.PublicBase)
	if err != nil || u.Host == "" || strings.ContainsAny(in.PublicBase, `"$\ `) {
		return nil, fmt.Errorf("bootstrap script: PUBLIC_BASE_URL %q is not usable", in.PublicBase)
	}
	if s.WANMode == WANPPPoE && in.PPPoEPass == "" {
		return nil, errors.New("bootstrap script: the PPPoE password is not available")
	}
	if HasControl(in.PPPoEPass) || HasControl(s.PPPoEUser) || HasControl(s.Name) {
		return nil, errors.New("bootstrap script: a name or PPPoE value has a control character (line break or tab)")
	}
	accessMode := s.AccessMode
	if accessMode == "" {
		accessMode = store.AccessIPoE
	}
	if accessMode == store.AccessPPPoE && strings.TrimSpace(s.RadiusSecret) == "" {
		return nil, errors.New("bootstrap script: a pppoe building needs a RADIUS secret (sites.radius_secret) before its router can be set up")
	}
	serverIP := ServerTunnelIP(in.WGSubnet)
	d := bootstrapData{
		SiteID: s.ID, SiteName: s.Name, Generated: in.Generated.UTC().Format("2006-01-02 15:04 UTC"), Identity: identityOf(s.Name), ROSVersion: in.ROSVersion,
		WGIface: WGInterface, MTU: TunnelMTU, PrivateKey: in.PrivateKey, ServerPublicKey: in.ServerPub,
		TunnelIP: s.TunnelIP, ServerIP: serverIP, MgmtSubnet: mgmt.String(), EndpointHost: host, EndpointPort: port,
		RESTUser: s.RESTUser, RESTPass: in.RESTPass, RESTPort: s.RESTPort,
		WANIface: s.WANInterface, WANMode: s.WANMode, WANAddress: s.WANAddress, WANGateway: s.WANGateway,
		PPPoEUser: s.PPPoEUser, PPPoEPass: in.PPPoEPass, PPPoEIface: "pppoe-wan",
		LANPorts: SplitPorts(s.LANPorts), LAN: lan, LANBridge: LANBridge, CustBridge: CustomerBridge,
		OLTInterface: s.OLTInterface, CustIface: s.OLTInterface, VLANID: s.VLANID, CustomerPorts: SplitPorts(s.CustomerPorts),
		Plan: plan, DHCPServer: billing.DHCPServerName, UnregList: listUnreg, UnregPool: listUnreg,
		AccessMode:  accessMode,
		NetflowPort: in.NetflowPort, NoCheck: in.NoCheck, Token: in.Token,
		Files:          []string{SetupFile, ResetFile},
		LegacyComments: LegacyComments(), LegacyMenus: legacyCommentMenus, Legacy: legacyObjectNames(), Brand: brandText(in.Brand),
	}
	dns := []string{"1.1.1.1", "8.8.8.8"}
	if s.WANMode == WANStatic {
		var own []string
		for _, x := range SplitPorts(s.WANDNS) {
			if x != "1.1.1.1" && x != "8.8.8.8" {
				own = append(own, x)
			}
		}
		dns = append(own, dns...)
	}
	d.DNSServers = strings.Join(dns, ",")
	if s.VLANID > 0 {
		d.VLANName = customerVLANName(s.VLANID)
		d.CustIface = d.VLANName
	}
	need := []string{s.WANInterface, s.OLTInterface}
	need = append(need, d.LANPorts...)
	need = append(need, d.CustomerPorts...)
	seen := map[string]bool{}
	var q []string
	for _, n := range need {
		if !seen[n] {
			seen[n] = true
			q = append(q, `"`+n+`"`)
		}
	}
	d.NeedPorts = "{" + strings.Join(q, ";") + "}"
	httpsBase := u.Scheme == "https"
	base := strings.TrimRight(in.PublicBase, "/")
	d.ReportPost = reportPostLine(base, in.Token, httpsBase, in.NoCheck)
	d.AdminAllow = AdminAllowFor(in.PublicBase, in.PublicIP)
	d.AdminList = AdminAllowList
	keep := []string{`"` + s.WANInterface + `"`}
	for _, p := range d.LANPorts {
		keep = append(keep, `"`+p+`"`)
	}
	d.KeepUp = "{" + strings.Join(keep, ";") + "}"
	var onu *ONUMgmtPlan
	if s.ONUMgmtN > 0 {
		op, err := PlanONUMgmt(s, serverIP, in.ACSPort, in.ACSURL, in.CRPorts)
		if err != nil {
			return nil, fmt.Errorf("bootstrap script: %w", err)
		}
		if err := checkONUOverlap(op, plan, lan, in.WGSubnet, mgmt, s); err != nil {
			return nil, fmt.Errorf("bootstrap script: %w", err)
		}
		onu = &op
		d.ONU, d.ONUSetup = onu, onu.SetupLines(ONUMgmtParent(s))
	}
	var olt *OLTMgmtPlan
	if s.ONUMgmtN > 0 && len(in.OLTs) > 0 {
		op, err := PlanOLTMgmt(s, in.OLTVLAN, serverIP, in.OLTs)
		if err != nil {
			return nil, fmt.Errorf("bootstrap script: %w", err)
		}
		if len(op.Targets) > 0 {
			olt = &op
			d.ONUSetup = append(d.ONUSetup, "  # The OLT's management network: its own VLAN on the same port, reached by the server only.")
			for _, l := range op.SetupLines(ONUMgmtParent(s)) {
				d.ONUSetup = append(d.ONUSetup, "  "+l)
			}
		}
	}
	if accessMode == store.AccessPPPoE {
		// The PPPoE server binds to the customer bridge (the OLT port / VLAN is a bridge port of it).
		d.PPPoELines = pppoeCustomerLines(plan, CustomerBridge, serverIP, s.TunnelIP, s.RadiusSecret)
	}
	d.Filter, d.NAT, d.Mangle = bootstrapFirewall(accessMode, plan, lan, serverIP, mgmt.String(), in.PublicIP, s.RESTPort, onu, olt)
	out, err := execScript(bootstrapTmpl, in.ROSVersion, d)
	if err != nil {
		return nil, err
	}
	if bytes.Contains(out, []byte("{{")) || bytes.Contains(out, []byte("<no value>")) {
		return nil, errors.New("bootstrap script: unrendered template text left in the output")
	}
	return out, nil
}

func splitEndpoint(ep string) (string, int, error) {
	host, ps, err := net.SplitHostPort(ep)
	if err != nil {
		return "", 0, fmt.Errorf("WG_ENDPOINT %q must be host:port", ep)
	}
	var port int
	if _, err := fmt.Sscanf(ps, "%d", &port); err != nil || port < 1 || port > 65535 {
		return "", 0, fmt.Errorf("WG_ENDPOINT %q has a bad port", ep)
	}
	if strings.ContainsAny(host, "\"$\\ ") || host == "" {
		return "", 0, fmt.Errorf("WG_ENDPOINT %q has a bad host", ep)
	}
	return host, port, nil
}

// parseScript parses a script template; the section wrappers are placeholders
// here and replaced per render, see execScript.
func parseScript(name, src string) *template.Template {
	return template.Must(template.New(name).Funcs(template.FuncMap{"rq": rq, "tag": func() string { return objname.Tag }, "oursRE": func() string { return objname.OursRE }, "arr": rosArray, "chunks": chunks}).Funcs(sectionFuncs("")).Option("missingkey=error").Parse(src))
}

// execScript renders t with the section wrappers for the router's RouterOS version.
func execScript(t *template.Template, rosVersion string, data any) ([]byte, error) {
	c, err := t.Clone()
	if err != nil {
		return nil, err
	}
	var b bytes.Buffer
	if err := c.Funcs(sectionFuncs(rosVersion)).Execute(&b, data); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

var bootstrapTmpl = parseScript("bootstrap", bootstrapTmplSrc)

// ResetStubScript is the fixed text of odin-reset.rsc, the second file of the
// paste line. It runs through /import, so the reset command asks nothing.
// BENCH-CHECK: run-after-reset, keep-users and the non-interactive reset on 7.25.1.
var ResetStubScript = strings.NewReplacer("{T}", objname.Tag, "{SETUP}", SetupFile).Replace(`# {T}: reset stub. It erases the router and runs {SETUP}, which builds it again.
:if ([:len [/file/find where name="{SETUP}"]] = 0) do={ :error "{T}: {SETUP} is missing, nothing was reset" }
:if ([/file/get [/file/find where name="{SETUP}"] size] < 1000) do={ :error "{T}: {SETUP} is empty or cut short, nothing was reset" }
:put "{T}: erasing the router; it restarts and builds itself from {SETUP}. If it asks Reset anyway, type y"
/system/reset-configuration no-defaults=yes skip-backup=yes keep-users=yes run-after-reset={SETUP}
`)

// BootstrapCommand is the one-line paste shown to the operator (Line A). The
// fallback skips certificate checking and is for routers with a wrong clock or
// no CA store; it asks for /j/{token}?nocheck=1 so the script's report skips
// the check too.
//
// A RouterOS in device-mode "home" blocks fetch, and changing that needs a
// button press and a reboot, so it is never done silently: the line checks
// first. If fetch is off it runs ONE /system/device-mode/update and says to
// paste the same line again; nothing else happens. Otherwise it turns the
// trust anchors on, removes stale files, fetches the two files (the second
// fetch needs no new token: the reset stub is served for ResetWindow after the
// setup fetch) and imports the stub. The fetches and the import are wrapped: if
// any of them fails the two files are removed and the router says that nothing
// was changed. A second paste is harmless: the token is single use, the fetch
// fails and nothing is reset. Note that the server has already made new keys for
// the router when the setup file was handed out, so a failure after the first
// fetch leaves the server and the router out of step until a new line is made;
// the Setup view says so (state "stalled").
// BENCH-CHECK: [/system/device-mode/get fetch] returns a bool or "yes"/"no"
// on 7.25.1 (both are accepted); the update command's argument name.
func BootstrapCommand(base, token string, checkCert bool) string {
	base = strings.TrimRight(base, "/")
	q, chk := "", "yes"
	if !checkCert {
		q, chk = NoCheckQuery, "no"
	}
	return fmt.Sprintf(`:local o "^(true|yes)\$"; :local d 0; :local v0 [:tostr [/system/device-mode/get fetch]]; :put ("%[9]s: device-mode fetch=" . $v0); :if ([:len $v0] = 0) do={ :put "%[9]s: cannot read device-mode, nothing was changed" } else={ :if ($v0 ~ $o) do={ :do { /certificate/settings/set builtin-trust-anchors=trusted } on-error={}; :do { :if (([:len [/ip/dns/get servers]] = 0) && ([:len [/ip/dns/get dynamic-servers]] = 0)) do={ /ip/dns/set servers=%[7]s; :set d 1; :put "%[9]s: the router had no DNS servers, set %[7]s"; :delay 1s } } on-error={}; :do { :resolve %[8]s } on-error={ :put "%[9]s: the router cannot look up %[8]s yet: check its internet connection" }; /file/remove [/file/find where name="%[1]s"]; /file/remove [/file/find where name="%[2]s"]; /file/remove [/file/find where name="%[10]s"]; /file/remove [/file/find where name="%[11]s"]; :do { /tool/fetch url="%[3]s/j/%[4]s%[5]s" dst-path=%[1]s check-certificate=%[6]s; /tool/fetch url="%[3]s/j/%[4]s/reset" dst-path=%[2]s check-certificate=%[6]s; :delay 1s; /import %[2]s } on-error={ /file/remove [/file/find where name="%[1]s"]; /file/remove [/file/find where name="%[2]s"]; :put "%[9]s: setup failed, nothing was changed, files removed"; :if ($d = 1) do={ :do { /ip/dns/set servers="" } on-error={}; :put "%[9]s: the DNS servers this line set were put back to empty" } } } else={ :put "%[9]s: press the router button within 5 minutes (it then reboots), then paste this same line again"; /system/device-mode/update fetch=yes } }`,
		SetupFile, ResetFile, base, token, q, chk, PasteLineDNS, hostOf(base), objname.Tag, LegacySetupFile, LegacyResetFile)
}

// PasteLineDNS is what the paste line gives a router that has no DNS servers at all, so it can
// reach the server; the setup script then sets the router's real DNS servers in section 1.
const PasteLineDNS = "1.1.1.1,8.8.8.8"

// hostOf is the host name of the server's base URL, for the paste line's look-up check.
func hostOf(base string) string {
	h := strings.TrimPrefix(strings.TrimPrefix(base, "https://"), "http://")
	if i := strings.IndexAny(h, "/:"); i >= 0 {
		h = h[:i]
	}
	return h
}

// NoCheckQuery is the query string of the no-certificate-check command.
const NoCheckQuery = "?nocheck=1"

// rosArray is a RouterOS array literal of quoted strings: {"a";"b"}.
func rosArray(xs []string) string {
	var b strings.Builder
	b.WriteString("{")
	for i, x := range xs {
		if i > 0 {
			b.WriteString(";")
		}
		b.WriteString(`"` + rq(x) + `"`)
	}
	b.WriteString("}")
	return b.String()
}

// brandText is the install's name for a script comment or message: one line of printable ASCII (RouterOS
// scripts are ASCII), no quotes or RouterOS-special characters;
// "ISP billing" when there is none.
func brandText(b string) string {
	b = strings.Map(func(r rune) rune {
		if r < 0x20 || r >= 0x7f || r == '"' || r == '\\' || r == '$' || r == '[' || r == ']' || r == '{' || r == '}' {
			return -1
		}
		return r
	}, b)
	if b = strings.TrimSpace(b); b == "" {
		return "ISP billing"
	}
	return b
}

// chunks splits xs into slices of at most n (short script lines: RouterOS /import line lengths are not documented).
func chunks(xs []string, n int) [][]string {
	var out [][]string
	for len(xs) > n {
		out = append(out, xs[:n])
		xs = xs[n:]
	}
	if len(xs) > 0 {
		out = append(out, xs)
	}
	return out
}
