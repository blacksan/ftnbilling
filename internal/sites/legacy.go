package sites

import "ispbill/internal/objname"

// Names of the generation before the rename to Odin (objname.Legacy*). A router set up then still carries
// them until its setup is run again: the setup script removes every one of them, by exact name or comment,
// before it builds the router (legacyBlock), and the checks call such a router "needs setup re-run".
//
// The lists are what the earlier generator wrote, taken from its output for every golden layout
// (testdata/legacy/*.rsc, TestLegacyListIsWhatTheOldGeneratorWrote). The admin allow rows carried the
// server's own name or address in their comment; they are removed with their list instead.

// legacyCommentTails are the comments, after "ftn: ".
var legacyCommentTails = []string{
	"IPoE DHCP",
	"LAN DHCP",
	"LAN DHCP network",
	"LAN gateway",
	"LAN list",
	"LAN member",
	"LAN pool",
	"LAN port",
	"WAN address",
	"WAN default route",
	"WAN dhcp",
	"WAN list",
	"WAN member",
	"WAN pppoe",
	"acs to onu",
	"admin LAN bridge",
	"admin allow billing site",
	"admin net no internet",
	"admin no internet",
	"billing API",
	"billing server",
	"customer DHCP network",
	"customer VLAN",
	"customer bridge",
	"customer dhcp",
	"customer dns",
	"customer gateway",
	"customer icmp",
	"customer masquerade",
	"customer port",
	"customers to wan",
	"forward drop invalid",
	"forward drop rest",
	"forward est/rel",
	"hold",
	"input drop invalid",
	"input drop rest",
	"input est/rel",
	"ipoe block rest",
	"ipoe customer est/rel in (above FastTrack, so queues apply)",
	"ipoe customer est/rel out (above FastTrack, so queues apply)",
	"ipoe isolate flats",
	"ipoe walled dhcp " + objname.LegacyName + "suspended",
	"ipoe walled dhcp " + objname.LegacyName + "unreg",
	"ipoe walled dns redirect tcp " + objname.LegacyName + "suspended",
	"ipoe walled dns redirect tcp " + objname.LegacyName + "unreg",
	"ipoe walled dns redirect udp " + objname.LegacyName + "suspended",
	"ipoe walled dns redirect udp " + objname.LegacyName + "unreg",
	"ipoe walled http to the payment page " + objname.LegacyName + "suspended",
	"ipoe walled http to the payment page " + objname.LegacyName + "unreg",
	"ipoe walled icmp " + objname.LegacyName + "suspended",
	"ipoe walled icmp " + objname.LegacyName + "unreg",
	"ipoe walled input drop " + objname.LegacyName + "suspended",
	"ipoe walled input drop " + objname.LegacyName + "unreg",
	"ipoe walled payment page " + objname.LegacyName + "suspended",
	"ipoe walled payment page " + objname.LegacyName + "unreg",
	"ipoe walled reject " + objname.LegacyName + "suspended",
	"ipoe walled reject " + objname.LegacyName + "unreg",
	"ipoe walled reject tcp " + objname.LegacyName + "suspended",
	"ipoe walled reject tcp " + objname.LegacyName + "unreg",
	"ipv6 drop",
	"ipv6 input drop non-LAN",
	"ipv6 input est/rel",
	"ipv6 input icmpv6",
	"lan input",
	"lan masquerade",
	"lan to customers",
	"mgmt icmp",
	"mgmt route",
	"mgmt winbox",
	"no WAN DNS",
	"onu dhcp",
	"onu mgmt DHCP",
	"onu mgmt DHCP network",
	"onu mgmt VLAN",
	"onu mgmt drop in",
	"onu mgmt drop out",
	"onu mgmt gateway",
	"onu mgmt option 43",
	"onu mgmt pool",
	"onu ntp",
	"onu to acs",
	"tunnel address",
	"tunnel to the billing server",
	"unregistered pool",
	"unregistered range",
	"wg drop other input",
	"wg icmp",
	"wg no forward in",
	"wg no forward out",
	"wg rest",
}

// LegacyComments are the full comments ("ftn: hold", ...).
func LegacyComments() []string {
	out := make([]string, len(legacyCommentTails))
	for i, t := range legacyCommentTails {
		out[i] = objname.LegacyComment + t
	}
	return out
}

// legacyNames are the objects of the earlier generation that are found by name, per RouterOS menu.
type legacyNames struct {
	Pools, DHCPServers, DHCPOptions, AddressLists, WireGuard, Users, Files []string
}

func legacyObjectNames() legacyNames {
	n := objname.LegacyName
	return legacyNames{
		Pools:        []string{n + "lan-pool", n + "onu-pool"},
		DHCPServers:  []string{n + "dhcp", n + "lan-dhcp", n + "onu-dhcp"},
		DHCPOptions:  []string{n + "onu-acs"},
		AddressLists: []string{n + "admin-allow", n + "suspended", n + "unreg"},
		WireGuard:    []string{"wg-" + objname.LegacyTag},
		Users:        []string{n + "api"}, // the API user and its group (the reset keeps users)
		Files:        []string{LegacySetupFile, LegacyResetFile},
	}
}

// legacyCommentMenus are the menus the earlier generator wrote commented rows in.
var legacyCommentMenus = []string{
	"/interface/bridge/port", "/interface/list/member", "/interface/list", "/interface/pppoe-client", "/interface/vlan",
	"/interface/wireguard/peers", "/interface/wireguard", "/interface/bridge", "/ip/address", "/ip/dhcp-client",
	"/ip/dhcp-server/network", "/ip/dhcp-server/option", "/ip/dhcp-server", "/ip/firewall/address-list",
	"/ip/firewall/filter", "/ip/firewall/nat", "/ip/pool", "/ip/route", "/ipv6/firewall/filter", "/user/group", "/user",
}
