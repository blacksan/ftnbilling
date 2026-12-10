package sites

import (
	"fmt"

	"ispbill/internal/netplan"
	"ispbill/internal/objname"
)

// PPPoE customer plane (Site.AccessMode == store.AccessPPPoE). The router is a
// PPPoE server and a RADIUS client; FreeRADIUS on the billing server decides
// each session over the tunnel. See claude/pppoe-radius-auth-design.md.
//
// The two RADIUS groups the reply view returns (migration 0027) are the
// RouterOS PPP profile names: "default" (entitled; the built-in profile, full
// access, rate from Mikrotik-Rate-Limit) and "walled" (unentitled; DNS + the
// payment page only). The walled profile puts its clients in the odin-walled
// address list, which the walled-garden firewall rules key on.
const (
	pppProfileWalled = "walled"
	pppPoolName      = objname.Name + "ppp"    // odin-ppp
	pppWalledList    = objname.Name + "walled" // odin-walled
	pppServerName    = objname.Tag             // odin (PPPoE service-name)
	pppRadiusComment = objname.Comment + "FreeRADIUS"
	pppMSSComment    = objname.Comment + "pppoe clamp MSS"
)

// pppoeCustomerLines is section 5 for a pppoe building: the PPP address pool,
// the entitled (default) and walled profiles, the PPPoE server on the customer
// bridge, and the RADIUS client to FreeRADIUS. gw is the customer gateway (the
// PPPoE local address); serverIP is the billing server's tunnel address (the
// RADIUS server) and nasSrc the router's tunnel address, which FreeRADIUS
// matches to this building in radius_clients (so the source secret is found).
func pppoeCustomerLines(plan netplan.Plan, cust, serverIP, nasSrc, radiusSecret string) []string {
	gw := plan.Gateway
	return []string{
		`  /ip/pool remove [find where name="` + pppPoolName + `"]`,
		`  /ip/pool add name=` + pppPoolName + ` ranges=` + plan.PoolFrom + `-` + plan.PoolTo + ` comment="` + objname.Comment + `PPPoE pool"`,
		`  # Entitled sessions (Mikrotik-Group=default) use the built-in profile; the per-session rate comes from RADIUS (Mikrotik-Rate-Limit).`,
		`  /ppp/profile set default local-address=` + gw + ` remote-address=` + pppPoolName + ` dns-server=` + gw,
		`  # Unentitled sessions (Mikrotik-Group=walled): the address-list puts the client in ` + pppWalledList + ` for the walled-garden rules below.`,
		`  /ppp/profile remove [find where name="` + pppProfileWalled + `" and comment~"^` + objname.Tag + `:"]`,
		`  /ppp/profile add name=` + pppProfileWalled + ` local-address=` + gw + ` remote-address=` + pppPoolName + ` dns-server=` + gw +
			` address-list=` + pppWalledList + ` comment="` + objname.Comment + `walled garden"`,
		`  # default-profile=walled is fail-safe: a session with no RADIUS reply gets the walled profile, not full access.`,
		`  /interface/pppoe-server/server remove [find where comment~"^` + objname.Tag + `:"]`,
		`  /interface/pppoe-server/server add service-name=` + pppServerName + ` interface=` + cust +
			` disabled=no default-profile=` + pppProfileWalled + ` one-session-per-host=yes authentication=pap,chap,mschap2 comment="` + objname.Comment + `PPPoE server"`,
		`  /radius remove [find where comment="` + pppRadiusComment + `"]`,
		`  /radius add service=ppp address=` + serverIP + ` secret="` + rq(radiusSecret) + `" src-address=` + nasSrc + ` timeout=3s comment="` + pppRadiusComment + `"`,
		`  /radius/incoming set accept=yes port=3799`,
		`  /ppp/aaa set use-radius=yes accounting=yes interim-update=5m`,
	}
}

// pppoeFirewall is the customer-specific firewall for a pppoe building: the
// walled garden (keyed on the odin-walled address list the walled profile
// fills) and the entitled customers' forward accept, by source address (PPPoE
// sessions are dynamic interfaces, not on the customer bridge). The shared
// scaffolding (admin, est/rel, tunnel drops, masquerade) is added by
// bootstrapFirewall. publicIP is the billing server (the payment page).
func pppoeFirewall(plan netplan.Plan, publicIP string, restPort int) (forward, input, nat []ipoeRule) {
	f := func(args, comment string) ipoeRule { return newIpoeRule("filter", args, comment) }
	n := func(args, comment string) ipoeRule { return newIpoeRule("nat", args, comment) }
	forward = []ipoeRule{
		// Walled clients first: only the payment page, then reject everything else.
		f("chain=forward action=accept protocol=tcp dst-port=80,443 dst-address="+publicIP+" src-address-list="+pppWalledList, objname.Comment+"pppoe walled payment page"),
		f("chain=forward action=reject reject-with=tcp-reset protocol=tcp src-address-list="+pppWalledList, objname.Comment+"pppoe walled reject tcp"),
		f("chain=forward action=reject reject-with=icmp-admin-prohibited src-address-list="+pppWalledList, objname.Comment+"pppoe walled reject"),
		// Entitled customers reach the internet. est/rel (added by bootstrapFirewall) carries the return traffic.
		f("chain=forward action=accept src-address="+plan.Network+" out-interface-list=WAN", objname.Comment+"pppoe customers to wan"),
	}
	input = []ipoeRule{
		// Block the REST/www port from the customers: by the customer bridge (any L2 device on it) and by the
		// customer source network (PPPoE sessions). The www service already answers only the admin LAN and the
		// server's tunnel address, so this is belt-and-braces.
		f(fmt.Sprintf("chain=input action=drop protocol=tcp in-interface=%s dst-port=%d", CustomerBridge, restPort), objname.Comment+"pppoe block rest bridge"),
		f(fmt.Sprintf("chain=input action=drop protocol=tcp src-address=%s dst-port=%d", plan.Network, restPort), objname.Comment+"pppoe block rest"),
		// Customers (entitled and walled) use the router as their resolver (profile dns-server = gateway).
		f("chain=input action=accept protocol=udp dst-port=53 src-address="+plan.Network, objname.Comment+"pppoe customer dns udp"),
		f("chain=input action=accept protocol=tcp dst-port=53 src-address="+plan.Network, objname.Comment+"pppoe customer dns tcp"),
		f("chain=input action=accept protocol=icmp src-address="+plan.Network, objname.Comment+"pppoe customer icmp"),
	}
	nat = []ipoeRule{
		// Walled HTTP to the payment page (captive).
		n("chain=dstnat action=dst-nat protocol=tcp dst-port=80 dst-address=!"+publicIP+" src-address-list="+pppWalledList+" to-addresses="+publicIP+" to-ports=80", objname.Comment+"pppoe walled http to the payment page"),
	}
	return forward, input, nat
}

// pppoeMangle is the MSS clamp for the PPPoE path (header overhead pulls the
// effective MTU to ~1492): clamp forward TCP SYN both ways across the customer
// network so sessions do not blackhole large packets.
func pppoeMangle(plan netplan.Plan) []string {
	base := `/ip/firewall/mangle add chain=forward action=change-mss new-mss=clamp-to-pmtu passthrough=yes protocol=tcp tcp-flags=syn`
	return []string{
		`  ` + base + ` src-address=` + plan.Network + ` comment="` + pppMSSComment + `"`,
		`  ` + base + ` dst-address=` + plan.Network + ` comment="` + pppMSSComment + `"`,
	}
}
