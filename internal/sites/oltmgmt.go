package sites

import (
	"errors"
	"fmt"
	"ispbill/internal/objname"
	"net"
	"net/netip"
	"strconv"
	"strings"

	"ispbill/internal/store"
)

// OLT management network.
//
// The server logs in to an OLT's command line (SSH or Telnet) over the tunnel, through its router:
//
//	server 10.99.0.1 -> wg0 -> router tunnel address :22000+h -> dst-nat -> vlan98-olt 10.7.<n>.<h>:22 (the OLT)
//
// The OLT sits on its own management VLAN (default 98) of the router's OLT-role port, in the small subnet
// 10.7.<n>.0/29 (n is the router's ONU-management number, so the numbering is the same as the 10.6.<n>.0/24 TR-069
// network): the router is .1, the OLTs are .2 to .6. Only the server may start a connection to an OLT, and only to
// its SSH or Telnet port: the VLAN is cut off from VLAN 99, the customers, the admin port and the unregistered pool
// (forward drops both ways, input drop), and an OLT can answer only the connections the server opened.
//
// Why a dst-nat and not a route (as the 10.6.<n>.0/24 network has): a route would need the subnet in the router's
// AllowedIPs on the server, a second entry that the root wg-sync script does not accept, and a new supernet to
// route. The tunnel address of the router is already allowed, so the forwarded port reaches the OLT with no change
// on the server side at all.
//
// Router-side the owner pastes the script once (the same way as the ONU management snippet): the server never writes
// /ip/address, /interface/vlan or the firewall of the router over REST for this.
const (
	// OLTMgmtSupernet is where the per-router OLT subnets come from.
	OLTMgmtSupernet = "10.7.0.0/16"

	oltPrefix = objname.Comment + "olt "
	// OLTMgmtVLANComment and friends are the comments of the router objects.
	OLTMgmtVLANComment    = objname.Comment + "olt mgmt VLAN"
	OLTMgmtGatewayComment = objname.Comment + "olt mgmt gateway"
	OLTDstNatComment      = objname.Comment + "olt mgmt dst-nat"
	OLTServerInComment    = objname.Comment + "olt server to olt"
	OLTReplyComment       = objname.Comment + "olt replies"
	OLTDropInComment      = objname.Comment + "olt mgmt drop in"
	OLTDropOutComment     = objname.Comment + "olt mgmt drop out"
	OLTInputDropComment   = objname.Comment + "olt mgmt input drop"

	oltSSHBase    = 22000
	oltTelnetBase = 23000
)

// OLTTarget is one OLT behind a router: its address on the management VLAN and how the server logs in.
type OLTTarget struct {
	IP    string
	Proto string // ssh or telnet
	Port  int    // the OLT's own port
}

// OLTMgmtPlan is the addressing and naming of one router's OLT management network.
type OLTMgmtPlan struct {
	N, VLAN     int
	Iface       string // vlan98-olt
	Subnet      string // 10.7.<n>.0/29
	Mask        string // 255.255.255.248
	Gateway     string // 10.7.<n>.1
	GatewayCIDR string
	ServerIP    string // the server's tunnel address
	TunnelIP    string // the router's tunnel address: the server connects to it
	Targets     []OLTTarget
}

// OLTMgmtVLANName is the VLAN interface built on the OLT port.
func OLTMgmtVLANName(vlan int) string { return fmt.Sprintf("vlan%d-olt", vlan) }

// ErrNoOLTMgmt: the router has no OLT management subnet because ONU management is not set up on it.
var ErrNoOLTMgmt = errors.New("set up ONU management on this router first: the OLT management network is numbered from it")

// PlanOLTMgmt computes a router's OLT management network. vlan 0 = 98.
func PlanOLTMgmt(s store.Site, vlan int, serverIP string, targets []OLTTarget) (OLTMgmtPlan, error) {
	var p OLTMgmtPlan
	if s.ONUMgmtN <= 0 || s.ONUMgmtN > 255 {
		return p, ErrNoOLTMgmt
	}
	if vlan == 0 {
		vlan = store.DefaultOLTMgmtVLAN
	}
	if vlan < 2 || vlan > 4094 {
		return p, fmt.Errorf("the OLT management VLAN %d must be 2 to 4094", vlan)
	}
	if vlan == s.VLANID || vlan == s.MgmtVLANOrDefault() {
		return p, fmt.Errorf("the OLT management VLAN %d is already the customer or ONU management VLAN of this router", vlan)
	}
	if _, err := netip.ParseAddr(serverIP); err != nil {
		return p, fmt.Errorf("the server tunnel address %q is not an address", serverIP)
	}
	if _, err := netip.ParseAddr(s.TunnelIP); err != nil {
		return p, errors.New("the router has no tunnel address yet")
	}
	sub := netip.MustParsePrefix(fmt.Sprintf("10.7.%d.0/29", s.ONUMgmtN))
	p = OLTMgmtPlan{N: s.ONUMgmtN, VLAN: vlan, Iface: OLTMgmtVLANName(vlan), Subnet: sub.String(), Mask: "255.255.255.248",
		Gateway: fmt.Sprintf("10.7.%d.1", s.ONUMgmtN), GatewayCIDR: fmt.Sprintf("10.7.%d.1/29", s.ONUMgmtN), ServerIP: serverIP, TunnelIP: s.TunnelIP}
	for _, t := range targets {
		a, err := netip.ParseAddr(t.IP)
		if err != nil || !sub.Contains(a) || a == sub.Addr() || a.String() == p.Gateway {
			continue // an OLT outside the subnet (or on the router's own address) gets no forward
		}
		if t.Port <= 0 {
			t.Port = 22
			if t.Proto == store.OLTProtoTelnet {
				t.Port = 23
			}
		}
		p.Targets = append(p.Targets, t)
	}
	return p, nil
}

// scriptOLTs is what a build script makes of the router's OLT network: its OLTs and VLAN, or why it is left out. A wrong OLT
// setting must never stop a router from being built.
func (m *Manager) scriptOLTs(d *store.Data, eff store.Site) (targets []OLTTarget, vlan int, problem error) {
	targets, vlan = oltTargets(d, eff)
	if len(targets) == 0 {
		return nil, 0, nil
	}
	p, err := PlanOLTMgmt(eff, vlan, ServerTunnelIP(m.pfx), targets)
	if err != nil {
		return nil, 0, err
	}
	net := netip.MustParsePrefix(p.Subnet)
	for name, cidr := range map[string]string{"customer network": eff.CustomerSubnet, "admin LAN": eff.LANSubnet, "WAN network": eff.WANAddress,
		"tunnel network": m.pfx.String(), "remote-WinBox network": m.mgmt.String()} {
		if np, err := netip.ParsePrefix(strings.TrimSpace(cidr)); err == nil && np.Masked().Overlaps(net) {
			return nil, 0, fmt.Errorf("the %s %s overlaps the OLT network %s", name, np.Masked(), p.Subnet)
		}
	}
	return targets, vlan, nil
}

// oltTargets are the router's OLTs with an address in its OLT management network, and the VLAN they are managed on. One
// router has one such VLAN: the first OLT's, and an OLT set to another VLAN is left out.
func oltTargets(d *store.Data, s store.Site) ([]OLTTarget, int) {
	if s.ONUMgmtN <= 0 || s.ONUMgmtN > 255 {
		return nil, 0
	}
	sub := netip.MustParsePrefix(fmt.Sprintf("10.7.%d.0/29", s.ONUMgmtN))
	var out []OLTTarget
	vlan := 0
	for _, e := range d.OLTsOfSite(s.ID) {
		a, err := netip.ParseAddr(e.MgmtIP)
		if err != nil || !sub.Contains(a) {
			continue
		}
		set := d.OLTStateOf(e.ID).Settings
		if vlan == 0 {
			vlan = set.MgmtVLANOrDefault()
		}
		if set.MgmtVLANOrDefault() != vlan {
			continue
		}
		out = append(out, OLTTarget{IP: a.String(), Proto: set.ProtoOrDefault(), Port: set.PortOrDefault()})
	}
	return out, vlan
}

// Contains reports whether ip is an OLT address of this network (.2 to .6).
func (p OLTMgmtPlan) Contains(ip string) bool {
	a, err := netip.ParseAddr(ip)
	if err != nil {
		return false
	}
	sub := netip.MustParsePrefix(p.Subnet)
	return sub.Contains(a) && a != sub.Addr() && a.String() != p.Gateway && a.As4()[3] <= 6
}

// ForwardPort is the port of the router's tunnel address that reaches the OLT at ip over proto.
func (p OLTMgmtPlan) ForwardPort(ip, proto string) (int, error) {
	if !p.Contains(ip) {
		return 0, fmt.Errorf("the OLT address %s is not in %s (use .2 to .6)", ip, p.Subnet)
	}
	a, _ := netip.ParseAddr(ip)
	h := int(a.As4()[3])
	if proto == store.OLTProtoTelnet {
		return oltTelnetBase + h, nil
	}
	return oltSSHBase + h, nil
}

// SetupLines are the RouterOS lines that make the VLAN and its address on parent (the OLT port, or the customer
// bridge when the customers have no VLAN, as for the ONU management network). They are idempotent.
func (p OLTMgmtPlan) SetupLines(parent string) []string {
	return []string{
		fmt.Sprintf(`/ip/address remove [find where comment="%s"]`, OLTMgmtGatewayComment),
		fmt.Sprintf(`/interface/vlan remove [find where name="%s"]`, p.Iface),
		// arp=enabled, not reply-only as on the ONU management VLAN: there the DHCP server adds an ARP entry per lease,
		// here the OLTs have static addresses and no lease, so with reply-only the router could never learn an OLT's
		// MAC and the forwarded connection would go nowhere. The VLAN is cut off by the firewall rules instead.
		fmt.Sprintf(`/interface/vlan add name=%s vlan-id=%d interface=%s arp=enabled comment="%s"`, p.Iface, p.VLAN, parent, OLTMgmtVLANComment),
		fmt.Sprintf(`/ip/address add address=%s interface=%s comment="%s"`, p.GatewayCIDR, p.Iface, OLTMgmtGatewayComment),
	}
}

// Rules are the firewall and NAT rules. Forward goes before "odin: wg no forward in", Input at the very top, NAT at the end of
// dstnat.
func (p OLTMgmtPlan) Rules() (forward, input, nat []ipoeRule) {
	f := func(args, comment string) ipoeRule { return newIpoeRule("filter", args, comment) }
	for _, t := range p.Targets {
		fp, err := p.ForwardPort(t.IP, t.Proto)
		if err != nil {
			continue
		}
		nat = append(nat, newIpoeRule("nat", fmt.Sprintf("chain=dstnat action=dst-nat protocol=tcp in-interface=%s src-address=%s dst-address=%s dst-port=%d to-addresses=%s to-ports=%d",
			WGInterface, p.ServerIP, p.TunnelIP, fp, t.IP, t.Port), OLTDstNatComment))
		forward = append(forward, f(fmt.Sprintf("chain=forward action=accept protocol=tcp in-interface=%s out-interface=%s src-address=%s dst-address=%s dst-port=%d",
			WGInterface, p.Iface, p.ServerIP, t.IP, t.Port), OLTServerInComment))
	}
	forward = append(forward,
		f(fmt.Sprintf("chain=forward action=accept connection-state=established,related in-interface=%s out-interface=%s src-address=%s/29 dst-address=%s",
			p.Iface, WGInterface, strings.TrimSuffix(p.Subnet, "/29"), p.ServerIP), OLTReplyComment),
		f("chain=forward action=drop in-interface="+p.Iface, OLTDropInComment),
		f("chain=forward action=drop out-interface="+p.Iface, OLTDropOutComment))
	input = []ipoeRule{f("chain=input action=drop in-interface="+p.Iface, OLTInputDropComment)}
	return forward, input, nat
}

// Snippet is the script the owner pastes once into the router terminal. It removes its own earlier objects (by
// comment) first, so it can be pasted again after an OLT is added.
func (p OLTMgmtPlan) Snippet(parent string) string {
	var b strings.Builder
	b.WriteString("# ISP billing: OLT management network " + p.Subnet + " (VLAN " + fmt.Sprint(p.VLAN) + "). Paste in the router terminal.\n")
	for _, l := range p.SetupLines(parent) {
		b.WriteString(l + "\n")
	}
	// "^odin: olt " with the space: the rows of the OLT management port ("odin: oltm ...", oltadopt.go) are not this
	// snippet's and must survive a paste (without them the port's address would stay and its drop rules would be gone).
	// Its own earlier rows, of either name generation ("odin: olt ...", and "odin: olt ..." of routers set up
	// before the rename).
	fmt.Fprintf(&b, "/ip/firewall/filter remove [find where comment~\"^(%s|%s): olt \"]\n", objname.Tag, objname.LegacyTag)
	fmt.Fprintf(&b, "/ip/firewall/nat remove [find where comment~\"^(%s|%s): olt \"]\n", objname.Tag, objname.LegacyTag)
	fwd, in, nat := p.Rules()
	for _, r := range fwd {
		b.WriteString(fmt.Sprintf(`/ip/firewall/filter add %s place-before=[find where comment="%s"] comment="%s"`+"\n", r.Args(), wgNoFwdIn, rq(r.Comment)))
	}
	for _, r := range in {
		b.WriteString(fmt.Sprintf(`/ip/firewall/filter add %s place-before=0 comment="%s"`+"\n", r.Args(), rq(r.Comment)))
	}
	for _, r := range nat {
		b.WriteString(fmt.Sprintf(`/ip/firewall/nat add %s comment="%s"`+"\n", r.Args(), rq(r.Comment)))
	}
	return b.String()
}

// OLTForward is where the server dials to reach an OLT: the router's tunnel address and the forwarded port.
func OLTForward(s store.Site, vlan int, serverIP string, t OLTTarget) (host string, port int, err error) {
	p, err := PlanOLTMgmt(s, vlan, serverIP, nil)
	if err != nil {
		return "", 0, err
	}
	port, err = p.ForwardPort(t.IP, t.Proto)
	return s.TunnelIP, port, err
}

// OLTPlan is the OLT management plan of a router with the server's tunnel address applied.
func (m *Manager) OLTPlan(s store.Site, vlan int, targets []OLTTarget) (OLTMgmtPlan, error) {
	return PlanOLTMgmt(s, vlan, ServerTunnelIP(m.pfx), targets)
}

// OLTForward is where the server dials to reach the OLT t behind router s.
func (m *Manager) OLTForward(s store.Site, vlan int, t OLTTarget) (string, int, error) {
	return OLTForward(s, vlan, ServerTunnelIP(m.pfx), t)
}

// OLTReach is the address the server dials to log in to the OLT e (host:port): its router's tunnel address and the port
// that the router forwards to the OLT. It is the Reach function of the OLT service.
func (m *Manager) OLTReach(d *store.Data, e store.Equipment, s store.OLTSettings) (string, error) {
	site, ok := d.Sites[e.SiteID]
	if !ok || site.Removed {
		return "", errors.New("the OLT is not on a router")
	}
	// A router with an OLT management port reaches an OLT inside that port's subnet (or one with no address yet, which is
	// a factory OLT) through the port; the console-snippet route (VLAN 98) is the fallback and the manual option.
	if !s.Adopt.Manual && m.onAdoptNet(site, e.MgmtIP) {
		addr, _, err := m.OLTAdoptReach(site, e.MgmtIP)
		return addr, err
	}
	host, port, err := OLTForward(site, s.MgmtVLAN, ServerTunnelIP(m.pfx), OLTTarget{IP: e.MgmtIP, Proto: s.ProtoOrDefault(), Port: s.PortOrDefault()})
	if err != nil {
		return "", err
	}
	return net.JoinHostPort(host, strconv.Itoa(port)), nil
}

// OLTSSHSource is the address the OLT sees the server's SSH sessions come from, for the login access list. Through the OLT
// management port the router masquerades the sessions, so it is the router's own address on that port. On the older VLAN 98
// path (the manual option) there is no masquerade rule: the session arrives with the server's tunnel address.
func (m *Manager) OLTSSHSource(d *store.Data, e store.Equipment, s store.OLTSettings) (string, error) {
	site, ok := d.Sites[e.SiteID]
	if !ok || site.Removed {
		return "", errors.New("the OLT is not on a router")
	}
	if !s.Adopt.Manual && m.onAdoptNet(site, e.MgmtIP) {
		p, err := PlanOLTAdopt(m.Effective(site), e.MgmtIP, ServerTunnelIP(m.pfx))
		if err != nil {
			return "", err
		}
		return p.RouterIP, nil
	}
	return ServerTunnelIP(m.pfx), nil
}

// onAdoptNet: the site has an OLT management port and the address is empty or inside that port's subnet.
func (m *Manager) onAdoptNet(site store.Site, mgmtIP string) bool {
	if site.OLTMgmtPort == "" {
		return false
	}
	if strings.TrimSpace(mgmtIP) == "" {
		return true
	}
	pfx, err := netip.ParsePrefix(OLTMgmtNetOf(site))
	if err != nil {
		return false
	}
	a, err := netip.ParseAddr(strings.TrimSpace(mgmtIP))
	return err == nil && pfx.Contains(a)
}
