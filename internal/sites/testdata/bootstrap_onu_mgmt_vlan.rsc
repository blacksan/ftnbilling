# ISP billing: bootstrap script for Block A (s1), generated 2026-11-18 09:00 UTC
# Builds this router from nothing: WAN, admin LAN, customer network, DHCP,
# firewall, services, the WireGuard tunnel to the billing server and the API
# user. Single use. It holds this router's WireGuard private key and API
# password, so keep it private. It removes itself from the router when it
# finishes, and also when it stops on an error (the whole body is wrapped).
# Every object it creates has a comment that starts with "odin:". It runs only
# on a blank router: if it finds "odin:" objects (or "ftn:" ones, the names before the rename) of an earlier run, or anything
# that is not ours, it refuses and changes nothing; a rebuild always goes
# through the paste line, which resets the router first. It never prints a secret.
# Ports are off by default: only the uplink and the admin port are up when it finishes; the admin port has no
# internet except the server's own names (tcp 80/443). The router is never open: the firewall hold (section 2) is in place before the
# WAN is up, the WAN client is created switched off and is switched on only
# after the whole rule set is in (section 6).
:local fails 0
:local abort ""
:local report ""
:local ver ""
:local mgmt ""
:local result "fail"
:do {

:put "odin 0/12: waiting for the ports, checking the router"
:onerror e in={
  :set ver [/system/resource/get version]
  :put ("   RouterOS " . $ver)
  :local major [:tonum [:pick $ver 0 [:find $ver "."]]]
  :if ($major < 7) do={ :error "RouterOS 7 or newer is required" }
  :local need {"ether1";"sfp-sfpplus1";"ether2";"ether4";"ether5"}
  :local waited 0
  :local ready false
  :local missing ""
  :while (!$ready && $waited <= 60) do={
    :set ready true
    :set missing ""
    :foreach n in=$need do={
      :if ([:len [/interface/find where name=$n]] = 0) do={ :set ready false; :set missing ($missing . " " . $n) }
    }
    :if (!$ready) do={ :delay 2s; :set waited ($waited + 2) }
  }
  :if (!$ready) do={ :error ("these ports do not exist on the router:" . $missing . ". Fix the port names in the billing admin") }
  # The script runs on a blank router only. It never rebuilds in place: that would tear down the admin LAN under
  # the operator's own session. A rebuild goes through the paste line, which resets the router first.
  :local ours ""
  :if ([:len [/interface/bridge/find where comment~"^(odin|ftn):"]] > 0) do={ :set ours ($ours . " bridge;") }
  :if ([:len [/ip/address/find where comment~"^(odin|ftn):"]] > 0) do={ :set ours ($ours . " address;") }
  :if ([:len [/ip/dhcp-server/find where comment~"^(odin|ftn):"]] > 0) do={ :set ours ($ours . " dhcp-server;") }
  :if ([:len [/ip/dhcp-client/find where comment~"^(odin|ftn):"]] > 0) do={ :set ours ($ours . " dhcp-client;") }
  :if ([:len [/ip/firewall/filter/find where comment~"^(odin|ftn):"]] > 0) do={ :set ours ($ours . " firewall rule;") }
  :if ([:len [/ip/firewall/nat/find where comment~"^(odin|ftn):"]] > 0) do={ :set ours ($ours . " nat rule;") }
  :if ([:len [/interface/wireguard/find where comment~"^(odin|ftn):"]] > 0) do={ :set ours ($ours . " wireguard;") }
  :if ([:len $ours] > 0) do={ :error ("this router has already been set up by the ISP billing set-up script:" . $ours . " Nothing was changed. To rebuild it, run /system/reset-configuration no-defaults=yes keep-users=yes on the router (or press the router reset button), then paste a new line from the billing admin (running this script again on a built router is refused)") }
  # Foreign settings: not ours either, nothing is replaced. (After the reset of the paste line the router is empty.)
  :local foreign ""
  :foreach i in=[/ip/address/find where dynamic=no] do={ :if (!([/ip/address/get $i comment] ~ "^(odin|ftn):")) do={ :set foreign ($foreign . " address " . [/ip/address/get $i address] . ";") } }
  :foreach i in=[/interface/bridge/find] do={ :if (!([/interface/bridge/get $i comment] ~ "^(odin|ftn):")) do={ :set foreign ($foreign . " bridge " . [/interface/bridge/get $i name] . ";") } }
  :foreach i in=[/ip/dhcp-server/find] do={ :if (!([/ip/dhcp-server/get $i comment] ~ "^(odin|ftn):")) do={ :set foreign ($foreign . " dhcp-server " . [/ip/dhcp-server/get $i name] . ";") } }
  :foreach i in=[/ip/firewall/filter/find where dynamic=no] do={ :if (!([/ip/firewall/filter/get $i comment] ~ "^(odin|ftn):")) do={ :set foreign ($foreign . " firewall rule;") } }
  :foreach i in=[/ip/firewall/nat/find where dynamic=no] do={ :if (!([/ip/firewall/nat/get $i comment] ~ "^(odin|ftn):")) do={ :set foreign ($foreign . " nat rule;") } }
  :if ([:len $foreign] > 0) do={ :error ("this router already has settings that are not ours:" . $foreign . " Nothing was changed. To rebuild, run /system/reset-configuration no-defaults=yes keep-users=yes on the router (or press the router reset button), then paste a new line from the billing admin") }
} do={ :set report ($report . "0 wait and guard: " . $e . "\n"); :set abort ("odin: section 0 wait and guard failed: " . $e); :error $abort }
# Routers set up before the rename to Odin names: what that generation made and a reset keeps (the API user,
# the script files), or anything else of it, is removed by exact name or comment. Nothing else is touched.
:do {
  :foreach c in={"ftn: IPoE DHCP";"ftn: LAN DHCP";"ftn: LAN DHCP network";"ftn: LAN gateway";"ftn: LAN list";"ftn: LAN member";"ftn: LAN pool";"ftn: LAN port"} do={
    :do { /interface/bridge/port remove [find where comment=$c] } on-error={}
    :do { /interface/list/member remove [find where comment=$c] } on-error={}
    :do { /interface/list remove [find where comment=$c] } on-error={}
    :do { /interface/pppoe-client remove [find where comment=$c] } on-error={}
    :do { /interface/vlan remove [find where comment=$c] } on-error={}
    :do { /interface/wireguard/peers remove [find where comment=$c] } on-error={}
    :do { /interface/wireguard remove [find where comment=$c] } on-error={}
    :do { /interface/bridge remove [find where comment=$c] } on-error={}
    :do { /ip/address remove [find where comment=$c] } on-error={}
    :do { /ip/dhcp-client remove [find where comment=$c] } on-error={}
    :do { /ip/dhcp-server/network remove [find where comment=$c] } on-error={}
    :do { /ip/dhcp-server/option remove [find where comment=$c] } on-error={}
    :do { /ip/dhcp-server remove [find where comment=$c] } on-error={}
    :do { /ip/firewall/address-list remove [find where comment=$c] } on-error={}
    :do { /ip/firewall/filter remove [find where comment=$c] } on-error={}
    :do { /ip/firewall/nat remove [find where comment=$c] } on-error={}
    :do { /ip/pool remove [find where comment=$c] } on-error={}
    :do { /ip/route remove [find where comment=$c] } on-error={}
    :do { /ipv6/firewall/filter remove [find where comment=$c] } on-error={}
    :do { /user/group remove [find where comment=$c] } on-error={}
    :do { /user remove [find where comment=$c] } on-error={}
  }
  :foreach c in={"ftn: WAN address";"ftn: WAN default route";"ftn: WAN dhcp";"ftn: WAN list";"ftn: WAN member";"ftn: WAN pppoe";"ftn: acs to onu";"ftn: admin LAN bridge"} do={
    :do { /interface/bridge/port remove [find where comment=$c] } on-error={}
    :do { /interface/list/member remove [find where comment=$c] } on-error={}
    :do { /interface/list remove [find where comment=$c] } on-error={}
    :do { /interface/pppoe-client remove [find where comment=$c] } on-error={}
    :do { /interface/vlan remove [find where comment=$c] } on-error={}
    :do { /interface/wireguard/peers remove [find where comment=$c] } on-error={}
    :do { /interface/wireguard remove [find where comment=$c] } on-error={}
    :do { /interface/bridge remove [find where comment=$c] } on-error={}
    :do { /ip/address remove [find where comment=$c] } on-error={}
    :do { /ip/dhcp-client remove [find where comment=$c] } on-error={}
    :do { /ip/dhcp-server/network remove [find where comment=$c] } on-error={}
    :do { /ip/dhcp-server/option remove [find where comment=$c] } on-error={}
    :do { /ip/dhcp-server remove [find where comment=$c] } on-error={}
    :do { /ip/firewall/address-list remove [find where comment=$c] } on-error={}
    :do { /ip/firewall/filter remove [find where comment=$c] } on-error={}
    :do { /ip/firewall/nat remove [find where comment=$c] } on-error={}
    :do { /ip/pool remove [find where comment=$c] } on-error={}
    :do { /ip/route remove [find where comment=$c] } on-error={}
    :do { /ipv6/firewall/filter remove [find where comment=$c] } on-error={}
    :do { /user/group remove [find where comment=$c] } on-error={}
    :do { /user remove [find where comment=$c] } on-error={}
  }
  :foreach c in={"ftn: admin allow billing site";"ftn: admin net no internet";"ftn: admin no internet";"ftn: billing API";"ftn: billing server";"ftn: customer DHCP network";"ftn: customer VLAN";"ftn: customer bridge"} do={
    :do { /interface/bridge/port remove [find where comment=$c] } on-error={}
    :do { /interface/list/member remove [find where comment=$c] } on-error={}
    :do { /interface/list remove [find where comment=$c] } on-error={}
    :do { /interface/pppoe-client remove [find where comment=$c] } on-error={}
    :do { /interface/vlan remove [find where comment=$c] } on-error={}
    :do { /interface/wireguard/peers remove [find where comment=$c] } on-error={}
    :do { /interface/wireguard remove [find where comment=$c] } on-error={}
    :do { /interface/bridge remove [find where comment=$c] } on-error={}
    :do { /ip/address remove [find where comment=$c] } on-error={}
    :do { /ip/dhcp-client remove [find where comment=$c] } on-error={}
    :do { /ip/dhcp-server/network remove [find where comment=$c] } on-error={}
    :do { /ip/dhcp-server/option remove [find where comment=$c] } on-error={}
    :do { /ip/dhcp-server remove [find where comment=$c] } on-error={}
    :do { /ip/firewall/address-list remove [find where comment=$c] } on-error={}
    :do { /ip/firewall/filter remove [find where comment=$c] } on-error={}
    :do { /ip/firewall/nat remove [find where comment=$c] } on-error={}
    :do { /ip/pool remove [find where comment=$c] } on-error={}
    :do { /ip/route remove [find where comment=$c] } on-error={}
    :do { /ipv6/firewall/filter remove [find where comment=$c] } on-error={}
    :do { /user/group remove [find where comment=$c] } on-error={}
    :do { /user remove [find where comment=$c] } on-error={}
  }
  :foreach c in={"ftn: customer dhcp";"ftn: customer dns";"ftn: customer gateway";"ftn: customer icmp";"ftn: customer masquerade";"ftn: customer port";"ftn: customers to wan";"ftn: forward drop invalid"} do={
    :do { /interface/bridge/port remove [find where comment=$c] } on-error={}
    :do { /interface/list/member remove [find where comment=$c] } on-error={}
    :do { /interface/list remove [find where comment=$c] } on-error={}
    :do { /interface/pppoe-client remove [find where comment=$c] } on-error={}
    :do { /interface/vlan remove [find where comment=$c] } on-error={}
    :do { /interface/wireguard/peers remove [find where comment=$c] } on-error={}
    :do { /interface/wireguard remove [find where comment=$c] } on-error={}
    :do { /interface/bridge remove [find where comment=$c] } on-error={}
    :do { /ip/address remove [find where comment=$c] } on-error={}
    :do { /ip/dhcp-client remove [find where comment=$c] } on-error={}
    :do { /ip/dhcp-server/network remove [find where comment=$c] } on-error={}
    :do { /ip/dhcp-server/option remove [find where comment=$c] } on-error={}
    :do { /ip/dhcp-server remove [find where comment=$c] } on-error={}
    :do { /ip/firewall/address-list remove [find where comment=$c] } on-error={}
    :do { /ip/firewall/filter remove [find where comment=$c] } on-error={}
    :do { /ip/firewall/nat remove [find where comment=$c] } on-error={}
    :do { /ip/pool remove [find where comment=$c] } on-error={}
    :do { /ip/route remove [find where comment=$c] } on-error={}
    :do { /ipv6/firewall/filter remove [find where comment=$c] } on-error={}
    :do { /user/group remove [find where comment=$c] } on-error={}
    :do { /user remove [find where comment=$c] } on-error={}
  }
  :foreach c in={"ftn: forward drop rest";"ftn: forward est/rel";"ftn: hold";"ftn: input drop invalid";"ftn: input drop rest";"ftn: input est/rel";"ftn: ipoe block rest";"ftn: ipoe customer est/rel in (above FastTrack, so queues apply)"} do={
    :do { /interface/bridge/port remove [find where comment=$c] } on-error={}
    :do { /interface/list/member remove [find where comment=$c] } on-error={}
    :do { /interface/list remove [find where comment=$c] } on-error={}
    :do { /interface/pppoe-client remove [find where comment=$c] } on-error={}
    :do { /interface/vlan remove [find where comment=$c] } on-error={}
    :do { /interface/wireguard/peers remove [find where comment=$c] } on-error={}
    :do { /interface/wireguard remove [find where comment=$c] } on-error={}
    :do { /interface/bridge remove [find where comment=$c] } on-error={}
    :do { /ip/address remove [find where comment=$c] } on-error={}
    :do { /ip/dhcp-client remove [find where comment=$c] } on-error={}
    :do { /ip/dhcp-server/network remove [find where comment=$c] } on-error={}
    :do { /ip/dhcp-server/option remove [find where comment=$c] } on-error={}
    :do { /ip/dhcp-server remove [find where comment=$c] } on-error={}
    :do { /ip/firewall/address-list remove [find where comment=$c] } on-error={}
    :do { /ip/firewall/filter remove [find where comment=$c] } on-error={}
    :do { /ip/firewall/nat remove [find where comment=$c] } on-error={}
    :do { /ip/pool remove [find where comment=$c] } on-error={}
    :do { /ip/route remove [find where comment=$c] } on-error={}
    :do { /ipv6/firewall/filter remove [find where comment=$c] } on-error={}
    :do { /user/group remove [find where comment=$c] } on-error={}
    :do { /user remove [find where comment=$c] } on-error={}
  }
  :foreach c in={"ftn: ipoe customer est/rel out (above FastTrack, so queues apply)";"ftn: ipoe isolate flats";"ftn: ipoe walled dhcp ftn-suspended";"ftn: ipoe walled dhcp ftn-unreg";"ftn: ipoe walled dns redirect tcp ftn-suspended";"ftn: ipoe walled dns redirect tcp ftn-unreg";"ftn: ipoe walled dns redirect udp ftn-suspended";"ftn: ipoe walled dns redirect udp ftn-unreg"} do={
    :do { /interface/bridge/port remove [find where comment=$c] } on-error={}
    :do { /interface/list/member remove [find where comment=$c] } on-error={}
    :do { /interface/list remove [find where comment=$c] } on-error={}
    :do { /interface/pppoe-client remove [find where comment=$c] } on-error={}
    :do { /interface/vlan remove [find where comment=$c] } on-error={}
    :do { /interface/wireguard/peers remove [find where comment=$c] } on-error={}
    :do { /interface/wireguard remove [find where comment=$c] } on-error={}
    :do { /interface/bridge remove [find where comment=$c] } on-error={}
    :do { /ip/address remove [find where comment=$c] } on-error={}
    :do { /ip/dhcp-client remove [find where comment=$c] } on-error={}
    :do { /ip/dhcp-server/network remove [find where comment=$c] } on-error={}
    :do { /ip/dhcp-server/option remove [find where comment=$c] } on-error={}
    :do { /ip/dhcp-server remove [find where comment=$c] } on-error={}
    :do { /ip/firewall/address-list remove [find where comment=$c] } on-error={}
    :do { /ip/firewall/filter remove [find where comment=$c] } on-error={}
    :do { /ip/firewall/nat remove [find where comment=$c] } on-error={}
    :do { /ip/pool remove [find where comment=$c] } on-error={}
    :do { /ip/route remove [find where comment=$c] } on-error={}
    :do { /ipv6/firewall/filter remove [find where comment=$c] } on-error={}
    :do { /user/group remove [find where comment=$c] } on-error={}
    :do { /user remove [find where comment=$c] } on-error={}
  }
  :foreach c in={"ftn: ipoe walled http to the payment page ftn-suspended";"ftn: ipoe walled http to the payment page ftn-unreg";"ftn: ipoe walled icmp ftn-suspended";"ftn: ipoe walled icmp ftn-unreg";"ftn: ipoe walled input drop ftn-suspended";"ftn: ipoe walled input drop ftn-unreg";"ftn: ipoe walled payment page ftn-suspended";"ftn: ipoe walled payment page ftn-unreg"} do={
    :do { /interface/bridge/port remove [find where comment=$c] } on-error={}
    :do { /interface/list/member remove [find where comment=$c] } on-error={}
    :do { /interface/list remove [find where comment=$c] } on-error={}
    :do { /interface/pppoe-client remove [find where comment=$c] } on-error={}
    :do { /interface/vlan remove [find where comment=$c] } on-error={}
    :do { /interface/wireguard/peers remove [find where comment=$c] } on-error={}
    :do { /interface/wireguard remove [find where comment=$c] } on-error={}
    :do { /interface/bridge remove [find where comment=$c] } on-error={}
    :do { /ip/address remove [find where comment=$c] } on-error={}
    :do { /ip/dhcp-client remove [find where comment=$c] } on-error={}
    :do { /ip/dhcp-server/network remove [find where comment=$c] } on-error={}
    :do { /ip/dhcp-server/option remove [find where comment=$c] } on-error={}
    :do { /ip/dhcp-server remove [find where comment=$c] } on-error={}
    :do { /ip/firewall/address-list remove [find where comment=$c] } on-error={}
    :do { /ip/firewall/filter remove [find where comment=$c] } on-error={}
    :do { /ip/firewall/nat remove [find where comment=$c] } on-error={}
    :do { /ip/pool remove [find where comment=$c] } on-error={}
    :do { /ip/route remove [find where comment=$c] } on-error={}
    :do { /ipv6/firewall/filter remove [find where comment=$c] } on-error={}
    :do { /user/group remove [find where comment=$c] } on-error={}
    :do { /user remove [find where comment=$c] } on-error={}
  }
  :foreach c in={"ftn: ipoe walled reject ftn-suspended";"ftn: ipoe walled reject ftn-unreg";"ftn: ipoe walled reject tcp ftn-suspended";"ftn: ipoe walled reject tcp ftn-unreg";"ftn: ipv6 drop";"ftn: ipv6 input drop non-LAN";"ftn: ipv6 input est/rel";"ftn: ipv6 input icmpv6"} do={
    :do { /interface/bridge/port remove [find where comment=$c] } on-error={}
    :do { /interface/list/member remove [find where comment=$c] } on-error={}
    :do { /interface/list remove [find where comment=$c] } on-error={}
    :do { /interface/pppoe-client remove [find where comment=$c] } on-error={}
    :do { /interface/vlan remove [find where comment=$c] } on-error={}
    :do { /interface/wireguard/peers remove [find where comment=$c] } on-error={}
    :do { /interface/wireguard remove [find where comment=$c] } on-error={}
    :do { /interface/bridge remove [find where comment=$c] } on-error={}
    :do { /ip/address remove [find where comment=$c] } on-error={}
    :do { /ip/dhcp-client remove [find where comment=$c] } on-error={}
    :do { /ip/dhcp-server/network remove [find where comment=$c] } on-error={}
    :do { /ip/dhcp-server/option remove [find where comment=$c] } on-error={}
    :do { /ip/dhcp-server remove [find where comment=$c] } on-error={}
    :do { /ip/firewall/address-list remove [find where comment=$c] } on-error={}
    :do { /ip/firewall/filter remove [find where comment=$c] } on-error={}
    :do { /ip/firewall/nat remove [find where comment=$c] } on-error={}
    :do { /ip/pool remove [find where comment=$c] } on-error={}
    :do { /ip/route remove [find where comment=$c] } on-error={}
    :do { /ipv6/firewall/filter remove [find where comment=$c] } on-error={}
    :do { /user/group remove [find where comment=$c] } on-error={}
    :do { /user remove [find where comment=$c] } on-error={}
  }
  :foreach c in={"ftn: lan input";"ftn: lan masquerade";"ftn: lan to customers";"ftn: mgmt icmp";"ftn: mgmt route";"ftn: mgmt winbox";"ftn: no WAN DNS";"ftn: onu dhcp"} do={
    :do { /interface/bridge/port remove [find where comment=$c] } on-error={}
    :do { /interface/list/member remove [find where comment=$c] } on-error={}
    :do { /interface/list remove [find where comment=$c] } on-error={}
    :do { /interface/pppoe-client remove [find where comment=$c] } on-error={}
    :do { /interface/vlan remove [find where comment=$c] } on-error={}
    :do { /interface/wireguard/peers remove [find where comment=$c] } on-error={}
    :do { /interface/wireguard remove [find where comment=$c] } on-error={}
    :do { /interface/bridge remove [find where comment=$c] } on-error={}
    :do { /ip/address remove [find where comment=$c] } on-error={}
    :do { /ip/dhcp-client remove [find where comment=$c] } on-error={}
    :do { /ip/dhcp-server/network remove [find where comment=$c] } on-error={}
    :do { /ip/dhcp-server/option remove [find where comment=$c] } on-error={}
    :do { /ip/dhcp-server remove [find where comment=$c] } on-error={}
    :do { /ip/firewall/address-list remove [find where comment=$c] } on-error={}
    :do { /ip/firewall/filter remove [find where comment=$c] } on-error={}
    :do { /ip/firewall/nat remove [find where comment=$c] } on-error={}
    :do { /ip/pool remove [find where comment=$c] } on-error={}
    :do { /ip/route remove [find where comment=$c] } on-error={}
    :do { /ipv6/firewall/filter remove [find where comment=$c] } on-error={}
    :do { /user/group remove [find where comment=$c] } on-error={}
    :do { /user remove [find where comment=$c] } on-error={}
  }
  :foreach c in={"ftn: onu mgmt DHCP";"ftn: onu mgmt DHCP network";"ftn: onu mgmt VLAN";"ftn: onu mgmt drop in";"ftn: onu mgmt drop out";"ftn: onu mgmt gateway";"ftn: onu mgmt option 43";"ftn: onu mgmt pool"} do={
    :do { /interface/bridge/port remove [find where comment=$c] } on-error={}
    :do { /interface/list/member remove [find where comment=$c] } on-error={}
    :do { /interface/list remove [find where comment=$c] } on-error={}
    :do { /interface/pppoe-client remove [find where comment=$c] } on-error={}
    :do { /interface/vlan remove [find where comment=$c] } on-error={}
    :do { /interface/wireguard/peers remove [find where comment=$c] } on-error={}
    :do { /interface/wireguard remove [find where comment=$c] } on-error={}
    :do { /interface/bridge remove [find where comment=$c] } on-error={}
    :do { /ip/address remove [find where comment=$c] } on-error={}
    :do { /ip/dhcp-client remove [find where comment=$c] } on-error={}
    :do { /ip/dhcp-server/network remove [find where comment=$c] } on-error={}
    :do { /ip/dhcp-server/option remove [find where comment=$c] } on-error={}
    :do { /ip/dhcp-server remove [find where comment=$c] } on-error={}
    :do { /ip/firewall/address-list remove [find where comment=$c] } on-error={}
    :do { /ip/firewall/filter remove [find where comment=$c] } on-error={}
    :do { /ip/firewall/nat remove [find where comment=$c] } on-error={}
    :do { /ip/pool remove [find where comment=$c] } on-error={}
    :do { /ip/route remove [find where comment=$c] } on-error={}
    :do { /ipv6/firewall/filter remove [find where comment=$c] } on-error={}
    :do { /user/group remove [find where comment=$c] } on-error={}
    :do { /user remove [find where comment=$c] } on-error={}
  }
  :foreach c in={"ftn: onu ntp";"ftn: onu to acs";"ftn: tunnel address";"ftn: tunnel to the billing server";"ftn: unregistered pool";"ftn: unregistered range";"ftn: wg drop other input";"ftn: wg icmp"} do={
    :do { /interface/bridge/port remove [find where comment=$c] } on-error={}
    :do { /interface/list/member remove [find where comment=$c] } on-error={}
    :do { /interface/list remove [find where comment=$c] } on-error={}
    :do { /interface/pppoe-client remove [find where comment=$c] } on-error={}
    :do { /interface/vlan remove [find where comment=$c] } on-error={}
    :do { /interface/wireguard/peers remove [find where comment=$c] } on-error={}
    :do { /interface/wireguard remove [find where comment=$c] } on-error={}
    :do { /interface/bridge remove [find where comment=$c] } on-error={}
    :do { /ip/address remove [find where comment=$c] } on-error={}
    :do { /ip/dhcp-client remove [find where comment=$c] } on-error={}
    :do { /ip/dhcp-server/network remove [find where comment=$c] } on-error={}
    :do { /ip/dhcp-server/option remove [find where comment=$c] } on-error={}
    :do { /ip/dhcp-server remove [find where comment=$c] } on-error={}
    :do { /ip/firewall/address-list remove [find where comment=$c] } on-error={}
    :do { /ip/firewall/filter remove [find where comment=$c] } on-error={}
    :do { /ip/firewall/nat remove [find where comment=$c] } on-error={}
    :do { /ip/pool remove [find where comment=$c] } on-error={}
    :do { /ip/route remove [find where comment=$c] } on-error={}
    :do { /ipv6/firewall/filter remove [find where comment=$c] } on-error={}
    :do { /user/group remove [find where comment=$c] } on-error={}
    :do { /user remove [find where comment=$c] } on-error={}
  }
  :foreach c in={"ftn: wg no forward in";"ftn: wg no forward out";"ftn: wg rest"} do={
    :do { /interface/bridge/port remove [find where comment=$c] } on-error={}
    :do { /interface/list/member remove [find where comment=$c] } on-error={}
    :do { /interface/list remove [find where comment=$c] } on-error={}
    :do { /interface/pppoe-client remove [find where comment=$c] } on-error={}
    :do { /interface/vlan remove [find where comment=$c] } on-error={}
    :do { /interface/wireguard/peers remove [find where comment=$c] } on-error={}
    :do { /interface/wireguard remove [find where comment=$c] } on-error={}
    :do { /interface/bridge remove [find where comment=$c] } on-error={}
    :do { /ip/address remove [find where comment=$c] } on-error={}
    :do { /ip/dhcp-client remove [find where comment=$c] } on-error={}
    :do { /ip/dhcp-server/network remove [find where comment=$c] } on-error={}
    :do { /ip/dhcp-server/option remove [find where comment=$c] } on-error={}
    :do { /ip/dhcp-server remove [find where comment=$c] } on-error={}
    :do { /ip/firewall/address-list remove [find where comment=$c] } on-error={}
    :do { /ip/firewall/filter remove [find where comment=$c] } on-error={}
    :do { /ip/firewall/nat remove [find where comment=$c] } on-error={}
    :do { /ip/pool remove [find where comment=$c] } on-error={}
    :do { /ip/route remove [find where comment=$c] } on-error={}
    :do { /ipv6/firewall/filter remove [find where comment=$c] } on-error={}
    :do { /user/group remove [find where comment=$c] } on-error={}
    :do { /user remove [find where comment=$c] } on-error={}
  }
  :foreach n in={"ftn-admin-allow";"ftn-suspended";"ftn-unreg"} do={ :do { /ip/firewall/address-list remove [find where list=$n] } on-error={} }
  :foreach n in={"ftn-dhcp";"ftn-lan-dhcp";"ftn-onu-dhcp"} do={ :do { /ip/dhcp-server remove [find where name=$n] } on-error={} }
  :foreach n in={"ftn-onu-acs"} do={ :do { /ip/dhcp-server/option remove [find where name=$n] } on-error={} }
  :foreach n in={"ftn-lan-pool";"ftn-onu-pool"} do={ :do { /ip/pool remove [find where name=$n] } on-error={} }
  :foreach n in={"wg-ftn"} do={ :do { /interface/wireguard remove [find where name=$n] } on-error={} }
  :foreach n in={"ftn-api"} do={ :do { /user remove [find where name=$n] } on-error={}; :do { /user/group remove [find where name=$n] } on-error={} }
  :foreach n in={"ftn-setup.rsc";"ftn-reset.rsc"} do={ :do { /file remove [find where name=$n] } on-error={} }
} on-error={}

:put "odin 1/12: name, clock, trust anchors"
:onerror e in={
  /system/identity set name="ODIN-Block-A"
  /system/clock set time-zone-name=Africa/Nairobi
  /system/ntp/client set enabled=yes servers=162.159.200.1,162.159.200.123
  # Upstream DNS now, not in section 7: the failure report must be able to find the server whatever stops.
  /ip/dns set servers=1.1.1.1,8.8.8.8
  :do { /certificate/settings set builtin-trust-anchors=trusted } on-error={ :put "   (this RouterOS has no built-in trust anchors setting)" }
} do={ :set report ($report . "1 system: " . $e . "\n"); :set fails ($fails + 1); :put ("odin: section 1 system failed, continuing: " . $e) }

:put "odin 2/12: firewall hold, then WAN ether1 (dhcp)"
:onerror e in={
  # First of all, before any WAN client exists: a hold that drops new and invalid traffic from the WAN, both to
  # the router (input) and through it (forward). Established and related traffic is not touched, so the
  # router's own outbound flows (the report, NTP) come back. The WAN client below is created switched off and
  # is switched on only after section 6 has put the whole rule set in.
  # IPv6 is switched off before anything faces the WAN, so it is never reachable from there.
  :do { /ipv6/settings set disable-ipv6=yes } on-error={ :put "   (no IPv6 on this router)" }
  :if ([:len [/interface/list/find where name="WAN"]] = 0) do={ /interface/list add name=WAN comment="odin: WAN list" }
  :if ([:len [/interface/list/find where name="LAN"]] = 0) do={ /interface/list add name=LAN comment="odin: LAN list" }
  /interface/list/member remove [find where list="WAN" and interface="ether1"]
  /interface/list/member add list=WAN interface=ether1 comment="odin: WAN member"
  /ip/firewall/filter remove [find where comment="odin: hold"]
  :local fst [/ip/firewall/filter/find]
  :if ([:len $fst] > 0) do={
    /ip/firewall/filter add chain=input action=drop connection-state=new,invalid in-interface-list=WAN place-before=[:pick $fst 0] comment="odin: hold"
    /ip/firewall/filter add chain=forward action=drop connection-state=new,invalid in-interface-list=WAN place-before=[:pick $fst 0] comment="odin: hold"
  } else={
    /ip/firewall/filter add chain=input action=drop connection-state=new,invalid in-interface-list=WAN comment="odin: hold"
    /ip/firewall/filter add chain=forward action=drop connection-state=new,invalid in-interface-list=WAN comment="odin: hold"
  }
  # Ports are off by default: every physical ethernet and SFP port except the uplink and the admin port is switched
  # off here, before the WAN exists, so a cable plugged into a spare port gets nothing. The OLT and customer ports
  # start off too; the owner enables them in the Ports tab. Nothing later in this script needs them to be up
  # (bridge ports, the customer VLAN and addresses are made on disabled ports without trouble, and the report goes
  # out over the WAN). If the script stops early they stay off.
  :local keepUp {"ether1";"ether2"}
  :foreach i in=[/interface/find where type=ether] do={
    :local n [/interface/get $i name]
    :if ([:typeof [:find $keepUp $n]] = "nil") do={ /interface/set $i disabled=yes }
  }
  /ip/dhcp-client remove [find where comment~"^odin:"]
  /ip/dhcp-client remove [find where interface="ether1"]
  /interface/pppoe-client remove [find where comment~"^odin:"]
  /ip/address remove [find where comment="odin: WAN address"]
  /ip/route remove [find where comment="odin: WAN default route"]
  /ip/dhcp-client add interface=ether1 use-peer-dns=no add-default-route=yes disabled=yes comment="odin: WAN dhcp"
} do={ :set report ($report . "2 hold and WAN: " . $e . "\n"); :set abort ("odin: section 2 hold and WAN failed: " . $e); :error $abort }

:put "odin 3/12: admin LAN 192.168.88.0/24 on ether2"
:onerror e in={
  /ip/dhcp-server remove [find where name="odin-lan-dhcp"]
  /ip/dhcp-server/network remove [find where comment="odin: LAN DHCP network"]
  /ip/pool remove [find where name="odin-lan-pool"]
  /ip/address remove [find where comment="odin: LAN gateway"]
  /interface/bridge/port remove [find where comment="odin: LAN port"]
  /interface/list/member remove [find where list="LAN" and interface="br-lan"]
  /interface/bridge add name=br-lan comment="odin: admin LAN bridge"
  /interface/bridge/port remove [find where interface="ether2"]
  /interface/bridge/port add bridge=br-lan interface=ether2 comment="odin: LAN port"
  /ip/address add address=192.168.88.1/24 interface=br-lan comment="odin: LAN gateway"
  /ip/pool add name=odin-lan-pool ranges=192.168.88.10-192.168.88.254 comment="odin: LAN pool"
  /ip/dhcp-server add name=odin-lan-dhcp interface=br-lan address-pool=odin-lan-pool lease-time=1h disabled=no comment="odin: LAN DHCP"
  /ip/dhcp-server/network add address=192.168.88.0/24 gateway=192.168.88.1 dns-server=192.168.88.1 comment="odin: LAN DHCP network"
  /interface/list/member add list=LAN interface=br-lan comment="odin: LAN member"
} do={ :set report ($report . "3 admin LAN: " . $e . "\n"); :set abort ("odin: section 3 admin LAN failed: " . $e); :error $abort }

:put "odin 4/12: customer network 10.5.50.0/24"
:onerror e in={
  /ip/dhcp-server remove [find where name="odin-dhcp"]
  /ip/address remove [find where comment="odin: customer gateway"]
  /interface/bridge/port remove [find where comment~"^odin: (customer|bench) port"]
  /interface/vlan remove [find where name="vlan100-customers"]
  /interface/bridge/port remove [find where interface="sfp-sfpplus1"]
  /interface/vlan add name=vlan100-customers vlan-id=100 interface=sfp-sfpplus1 comment="odin: customer VLAN"
  /interface/bridge add name=br-customers arp=reply-only comment="odin: customer bridge"
  /interface/bridge/port add bridge=br-customers interface=vlan100-customers horizon=1 comment="odin: customer port"
  /interface/bridge/port remove [find where interface="ether4"]
  /interface/bridge/port add bridge=br-customers interface=ether4 horizon=1 comment="odin: customer port"
  /interface/bridge/port remove [find where interface="ether5"]
  /interface/bridge/port add bridge=br-customers interface=ether5 horizon=1 comment="odin: customer port"
  /ip/address add address=10.5.50.1/24 interface=br-customers comment="odin: customer gateway"
} do={ :set report ($report . "4 customer network: " . $e . "\n"); :set abort ("odin: section 4 customer network failed: " . $e); :error $abort }

:put "odin 4b: ONU management network 10.6.3.0/24 on VLAN 99 (TR-069)"
:onerror e in={
  # The ONUs' TR-069 network: its own VLAN on the OLT port, a DHCP server, and a firewall (section 6) that lets
  # it reach the billing server's ACS (10.99.0.1 tcp 7547) and the router's DNS and NTP, nothing else.
  /ip/dhcp-server remove [find where name="odin-onu-dhcp"]
  /ip/dhcp-server/network remove [find where comment="odin: onu mgmt DHCP network"]
  /ip/dhcp-server/option remove [find where name="odin-onu-acs"]
  /ip/pool remove [find where name="odin-onu-pool"]
  /ip/address remove [find where comment="odin: onu mgmt gateway"]
  /interface/vlan remove [find where name="vlan99-onu"]
  /interface/vlan add name=vlan99-onu vlan-id=99 interface=sfp-sfpplus1 arp=reply-only comment="odin: onu mgmt VLAN"
  /ip/address add address=10.6.3.1/24 interface=vlan99-onu comment="odin: onu mgmt gateway"
  /ip/pool add name=odin-onu-pool ranges=10.6.3.10-10.6.3.250 comment="odin: onu mgmt pool"
  /ip/dhcp-server/option add name=odin-onu-acs code=43 value=0x0116687474703a2f2f31302e39392e302e313a373534372f comment="odin: onu mgmt option 43"
  /ip/dhcp-server add name=odin-onu-dhcp interface=vlan99-onu address-pool=odin-onu-pool lease-time=1d add-arp=yes disabled=no comment="odin: onu mgmt DHCP"
  /ip/dhcp-server/network add address=10.6.3.0/24 gateway=10.6.3.1 ntp-server=10.6.3.1 dhcp-option=odin-onu-acs comment="odin: onu mgmt DHCP network"
  :do { /system/ntp/server set enabled=yes } on-error={ :put "   (this RouterOS has no NTP server setting; the ONUs use their own clock)" }
} do={ :set report ($report . "13 ONU management: " . $e . "\n"); :set abort ("odin: section 13 ONU management failed: " . $e); :error $abort }

:put "odin 5/12: DHCP for the customers (unregistered .10-.59, flats get fixed addresses from the server)"
:onerror e in={
  /ip/dhcp-server/network remove [find where comment="odin: customer DHCP network"]
  /ip/pool remove [find where name="odin-unreg"]
  /ip/firewall/address-list remove [find where list="odin-unreg" and comment="odin: unregistered range"]
  /ip/pool add name=odin-unreg ranges=10.5.50.10-10.5.50.59 comment="odin: unregistered pool"
  /ip/dhcp-server add name=odin-dhcp interface=br-customers address-pool=odin-unreg lease-time=1m authoritative=yes add-arp=yes disabled=no comment="odin: IPoE DHCP"
  /ip/dhcp-server/network add address=10.5.50.0/24 gateway=10.5.50.1 dns-server=10.5.50.1 comment="odin: customer DHCP network"
  /ip/firewall/address-list add list=odin-unreg address=10.5.50.10-10.5.50.59 comment="odin: unregistered range"
} do={ :set report ($report . "5 DHCP: " . $e . "\n"); :set abort ("odin: section 5 DHCP failed: " . $e); :error $abort }

:put "odin 6/12: firewall (nothing is opened on the WAN), then the WAN is switched on"
:onerror e in={
  # The hold of section 2 is already at the top of the filter. The full rule set goes in behind it; the WAN
  # client is switched on after the last rule is in; the hold is removed last of all. If anything fails on the
  # way the hold stays, so the router stays closed.
  # The tunnel interface exists before any rule names it (RouterOS refuses a rule for an unknown interface).
  # Its address, peer and route are added in section 9.
  /interface/wireguard remove [find where name="wg-odin"]
  /interface/wireguard add name=wg-odin private-key="PRIVATEKEYPRIVATEKEYPRIVATEKEYPRIVATEKEY0=" mtu=1380 comment="odin: tunnel to the billing server"
  # The admin port reaches the router and the server's own names (tcp 80/443) only. RouterOS resolves the FQDN
  # entries itself and keeps them current. The WAN is not up yet, so an entry that cannot be resolved now is not an
  # error: the list is healed by the server's sweep, and the drop rule below holds either way.
  /ip/firewall/address-list remove [find where list="odin-admin-allow"]
  :do { /ip/firewall/address-list add list=odin-admin-allow address=203.0.113.10 comment="odin: admin allow 203.0.113.10" } on-error={ :put "   (could not add 203.0.113.10 to the admin allow list now; the server adds it later)" }
  :do { /ip/firewall/address-list add list=odin-admin-allow address=billing.example.co.ke comment="odin: admin allow billing.example.co.ke" } on-error={ :put "   (could not add billing.example.co.ke to the admin allow list now; the server adds it later)" }
  /ip/firewall/filter remove [find where comment~"^odin:" and comment!="odin: hold"]
  /ip/firewall/nat remove [find where comment~"^odin:"]
  /ip/firewall/filter add chain=forward action=accept in-interface=br-lan out-interface-list=WAN protocol=tcp dst-port=80,443 dst-address-list=odin-admin-allow connection-state=new,established,related comment="odin: admin allow billing site"
  /ip/firewall/filter add chain=forward action=drop in-interface=br-lan out-interface-list=WAN comment="odin: admin no internet"
  /ip/firewall/filter add chain=forward action=drop src-address=192.168.88.0/24 out-interface-list=WAN comment="odin: admin net no internet"
  /ip/firewall/filter add chain=forward action=accept protocol=tcp dst-port=80,443 dst-address=203.0.113.10 src-address-list=odin-unreg comment="odin: ipoe walled payment page odin-unreg"
  /ip/firewall/filter add chain=forward action=accept protocol=tcp dst-port=80,443 dst-address=203.0.113.10 src-address-list=odin-suspended comment="odin: ipoe walled payment page odin-suspended"
  /ip/firewall/filter add chain=forward action=reject reject-with=tcp-reset protocol=tcp src-address-list=odin-unreg comment="odin: ipoe walled reject tcp odin-unreg"
  /ip/firewall/filter add chain=forward action=reject reject-with=tcp-reset protocol=tcp src-address-list=odin-suspended comment="odin: ipoe walled reject tcp odin-suspended"
  /ip/firewall/filter add chain=forward action=reject reject-with=icmp-admin-prohibited src-address-list=odin-unreg comment="odin: ipoe walled reject odin-unreg"
  /ip/firewall/filter add chain=forward action=reject reject-with=icmp-admin-prohibited src-address-list=odin-suspended comment="odin: ipoe walled reject odin-suspended"
  /ip/firewall/filter add chain=forward action=accept connection-state=established,related src-address=10.5.50.0/24 comment="odin: ipoe customer est/rel out (above FastTrack, so queues apply)"
  /ip/firewall/filter add chain=forward action=accept connection-state=established,related dst-address=10.5.50.0/24 comment="odin: ipoe customer est/rel in (above FastTrack, so queues apply)"
  /ip/firewall/filter add chain=forward action=drop in-interface=br-customers out-interface=br-customers comment="odin: ipoe isolate flats"
  /ip/firewall/filter add chain=forward action=accept connection-state=established,related comment="odin: forward est/rel"
  /ip/firewall/filter add chain=forward action=drop connection-state=invalid comment="odin: forward drop invalid"
  /ip/firewall/filter add chain=forward action=accept protocol=tcp in-interface=vlan99-onu out-interface=wg-odin src-address=10.6.3.0/24 dst-address=10.99.0.1/32 dst-port=7547 comment="odin: onu to acs"
  /ip/firewall/filter add chain=forward action=accept protocol=tcp in-interface=wg-odin out-interface=vlan99-onu src-address=10.99.0.1/32 dst-address=10.6.3.0/24 dst-port=7547,30005,58000 comment="odin: acs to onu"
  /ip/firewall/filter add chain=forward action=drop in-interface=vlan99-onu comment="odin: onu mgmt drop in"
  /ip/firewall/filter add chain=forward action=drop out-interface=vlan99-onu comment="odin: onu mgmt drop out"
  /ip/firewall/filter add chain=forward action=drop in-interface=wg-odin comment="odin: wg no forward in"
  /ip/firewall/filter add chain=forward action=drop out-interface=wg-odin comment="odin: wg no forward out"
  /ip/firewall/filter add chain=forward action=accept in-interface-list=LAN out-interface=br-customers comment="odin: lan to customers"
  /ip/firewall/filter add chain=forward action=accept in-interface=br-customers out-interface-list=WAN comment="odin: customers to wan"
  /ip/firewall/filter add chain=forward action=drop comment="odin: forward drop rest"
  /ip/firewall/filter add chain=input action=accept connection-state=established,related comment="odin: input est/rel"
  /ip/firewall/filter add chain=input action=drop connection-state=invalid comment="odin: input drop invalid"
  /ip/firewall/filter add chain=input action=drop protocol=udp dst-port=53 in-interface-list=WAN comment="odin: no WAN DNS"
  /ip/firewall/filter add chain=input action=drop protocol=tcp dst-port=53 in-interface-list=WAN comment="odin: no WAN DNS"
  /ip/firewall/filter add chain=input action=accept protocol=tcp in-interface=wg-odin src-address=10.99.0.1 dst-port=8729 comment="odin: wg rest"
  /ip/firewall/filter add chain=input action=accept protocol=icmp in-interface=wg-odin src-address=10.99.0.1 comment="odin: wg icmp"
  /ip/firewall/filter add chain=input action=accept protocol=tcp dst-port=8291 src-address=10.98.0.0/24 in-interface=wg-odin comment="odin: mgmt winbox"
  /ip/firewall/filter add chain=input action=accept protocol=icmp src-address=10.98.0.0/24 in-interface=wg-odin comment="odin: mgmt icmp"
  /ip/firewall/filter add chain=input action=drop in-interface=wg-odin comment="odin: wg drop other input"
  /ip/firewall/filter add chain=input action=accept in-interface-list=LAN comment="odin: lan input"
  /ip/firewall/filter add chain=input action=accept protocol=udp dst-port=53 in-interface=br-customers comment="odin: customer dns"
  /ip/firewall/filter add chain=input action=accept protocol=tcp dst-port=53 in-interface=br-customers comment="odin: customer dns"
  /ip/firewall/filter add chain=input action=accept protocol=udp dst-port=67 in-interface=br-customers comment="odin: customer dhcp"
  /ip/firewall/filter add chain=input action=accept protocol=icmp in-interface=br-customers comment="odin: customer icmp"
  /ip/firewall/filter add chain=input action=accept protocol=udp dst-port=67 in-interface=vlan99-onu comment="odin: onu dhcp"
  /ip/firewall/filter add chain=input action=accept protocol=udp dst-port=123 in-interface=vlan99-onu comment="odin: onu ntp"
  /ip/firewall/filter add chain=input action=drop protocol=tcp in-interface=br-customers dst-port=8729 comment="odin: ipoe block rest"
  /ip/firewall/filter add chain=input action=accept protocol=udp dst-port=67 src-address-list=odin-unreg comment="odin: ipoe walled dhcp odin-unreg"
  /ip/firewall/filter add chain=input action=accept protocol=icmp src-address-list=odin-unreg comment="odin: ipoe walled icmp odin-unreg"
  /ip/firewall/filter add chain=input action=drop src-address-list=odin-unreg comment="odin: ipoe walled input drop odin-unreg"
  /ip/firewall/filter add chain=input action=accept protocol=udp dst-port=67 src-address-list=odin-suspended comment="odin: ipoe walled dhcp odin-suspended"
  /ip/firewall/filter add chain=input action=accept protocol=icmp src-address-list=odin-suspended comment="odin: ipoe walled icmp odin-suspended"
  /ip/firewall/filter add chain=input action=drop src-address-list=odin-suspended comment="odin: ipoe walled input drop odin-suspended"
  /ip/firewall/filter add chain=input action=drop comment="odin: input drop rest"
  /ip/firewall/nat add chain=srcnat action=masquerade out-interface-list=WAN src-address=10.5.50.0/24 comment="odin: customer masquerade"
  /ip/firewall/nat add chain=srcnat action=masquerade out-interface-list=WAN src-address=192.168.88.0/24 comment="odin: lan masquerade"
  /ip/firewall/nat add chain=dstnat action=redirect protocol=udp dst-port=53 src-address-list=odin-unreg to-ports=53 comment="odin: ipoe walled dns redirect udp odin-unreg"
  /ip/firewall/nat add chain=dstnat action=redirect protocol=tcp dst-port=53 src-address-list=odin-unreg to-ports=53 comment="odin: ipoe walled dns redirect tcp odin-unreg"
  /ip/firewall/nat add chain=dstnat action=redirect protocol=udp dst-port=53 src-address-list=odin-suspended to-ports=53 comment="odin: ipoe walled dns redirect udp odin-suspended"
  /ip/firewall/nat add chain=dstnat action=redirect protocol=tcp dst-port=53 src-address-list=odin-suspended to-ports=53 comment="odin: ipoe walled dns redirect tcp odin-suspended"
  /ip/firewall/nat add chain=dstnat action=dst-nat protocol=tcp dst-port=80 dst-address=!203.0.113.10 src-address-list=odin-unreg to-addresses=203.0.113.10 to-ports=80 comment="odin: ipoe walled http to the payment page odin-unreg"
  /ip/firewall/nat add chain=dstnat action=dst-nat protocol=tcp dst-port=80 dst-address=!203.0.113.10 src-address-list=odin-suspended to-addresses=203.0.113.10 to-ports=80 comment="odin: ipoe walled http to the payment page odin-suspended"

  /ip/dhcp-client enable [find where comment="odin: WAN dhcp"]
  /ip/firewall/filter remove [find where comment="odin: hold"]
} do={ :set report ($report . "6 firewall: " . $e . "\n"); :set abort ("odin: section 6 firewall failed: " . $e); :error $abort }

:put "odin 7/12: DNS and IPv6"
:onerror e in={
  /ip/dns set servers=1.1.1.1,8.8.8.8 allow-remote-requests=yes
  :do {
    /ipv6/firewall/filter remove [find where comment~"^odin:"]
    /ipv6/firewall/filter add chain=forward action=drop in-interface=br-customers comment="odin: ipv6 drop"
    # Belt and braces (IPv6 is switched off above): if the uplink ever hands out IPv6, nothing but the admin LAN reaches the router over it.
    /ipv6/firewall/filter add chain=input action=accept connection-state=established,related comment="odin: ipv6 input est/rel"
    /ipv6/firewall/filter add chain=input action=accept protocol=icmpv6 comment="odin: ipv6 input icmpv6"
    /ipv6/firewall/filter add chain=input action=drop in-interface-list=!LAN comment="odin: ipv6 input drop non-LAN"
  } on-error={ :put "   (no IPv6 firewall on this router)" }
} do={ :set report ($report . "7 DNS and IPv6: " . $e . "\n"); :set fails ($fails + 1); :put ("odin: section 7 DNS and IPv6 failed, continuing: " . $e) }

:put "odin 8/12: services"
:onerror e in={
  /ip/service set telnet disabled=yes
  /ip/service set ftp disabled=yes
  /ip/service set api disabled=yes
  /ip/service set api-ssl disabled=yes
  # WebFig (www, and www-ssl if it is ever switched on) answers the admin LAN and the billing server's tunnel address only.
  /ip/service set www-ssl address=192.168.88.0/24,10.99.0.1/32 disabled=yes
  /ip/service set www port=8729 address=192.168.88.0/24,10.99.0.1/32 disabled=no
  # max-sessions 40: WebFig loads 15-25 files at once and shares the www session limit (default 20) with the server's REST calls.
  # On its own line: a RouterOS without the setting must still get the port and addresses above and the rest of this section.
  :do { /ip/service set www max-sessions=40 } on-error={ :put "   (this RouterOS has no www max-sessions setting; the default is kept)" }
  /ip/service set ssh address=192.168.88.0/24 disabled=no
  # Remote WinBox: the LAN, plus the admin devices of the server's wg-mgmt interface (through the tunnel).
  # MAC-WinBox below stays LAN-only.
  /ip/service set winbox address=192.168.88.0/24,10.98.0.0/24 disabled=no
  :if ([:len [/interface/list/member/find where list="LAN"]] > 0) do={
    /tool/mac-server set allowed-interface-list=LAN
    /tool/mac-server/mac-winbox set allowed-interface-list=LAN
    /ip/neighbor/discovery-settings set discover-interface-list=LAN
  }
  /tool/bandwidth-server set enabled=no
} do={ :set report ($report . "8 services: " . $e . "\n"); :set fails ($fails + 1); :put ("odin: section 8 services failed, continuing: " . $e) }

:put "odin 9/12: WireGuard tunnel to the billing server"
:onerror e in={
  :if ([:len [/interface/wireguard/find where name="wg-odin"]] = 0) do={ :error "the tunnel interface from section 6 is missing" }
  /ip/address remove [find where comment="odin: tunnel address"]
  /ip/address add address=10.99.0.2 network=10.99.0.1 interface=wg-odin comment="odin: tunnel address"
  /interface/wireguard/peers remove [find where comment="odin: billing server"]
  /interface/wireguard/peers add interface=wg-odin public-key="SERVERPUBKEYSERVERPUBKEYSERVERPUBKEYSERV0=" endpoint-address=203.0.113.10 endpoint-port=51820 allowed-address=10.99.0.1/32,10.98.0.0/24 persistent-keepalive=25s comment="odin: billing server"
  # Replies to the admin devices go back into the tunnel (the tunnel address only has a route to the server).
  /ip/route remove [find where comment="odin: mgmt route"]
  /ip/route add dst-address=10.98.0.0/24 gateway=wg-odin comment="odin: mgmt route"
  # Tells the server (in the report, not a secret) that this router has remote WinBox for this subnet.
  :set mgmt "10.98.0.0/24"
} do={ :set report ($report . "9 WireGuard: " . $e . "\n"); :set abort ("odin: section 9 WireGuard failed: " . $e); :error $abort }

:put "odin 10/12: API user for the billing server"
:onerror e in={
  /user remove [find where name="ispbill"]
  /user remove [find where name="ispbill"]
  /user/group remove [find where name="ispbill"]
  /user/group remove [find where name="ispbill"]
  /user/group add name=ispbill policy=read,write,test,sensitive,api,rest-api,reboot comment="odin: billing API"
  /user add name=ispbill group=ispbill password="RESTPASSWORD0123456789abcdefghij" address=10.99.0.1/32 comment="odin: billing API"
} do={ :set report ($report . "10 REST user: " . $e . "\n"); :set abort ("odin: section 10 REST user failed: " . $e); :error $abort }

:put "odin 11/12: traffic reporting"
:onerror e in={
  # Traffic-flow targets take no comment on RouterOS 7.25; the server's tunnel address marks ours.
  /ip/traffic-flow/target remove [find where dst-address=10.99.0.1]
  /ip/traffic-flow set enabled=yes interfaces=br-customers
  /ip/traffic-flow/target add dst-address=10.99.0.1 port=2055 version=5
} do={ :set report ($report . "11 traffic-flow: " . $e . "\n"); :set fails ($fails + 1); :put ("odin: section 11 traffic-flow failed, continuing: " . $e) }

:put "odin 12/12: checking the internet and the billing server"
:local w 0
:while ([:len [/ip/route/find where dst-address="0.0.0.0/0" and active=yes]] = 0 && $w < 30) do={ :delay 1s; :set w ($w + 1) }
:local nt 0
:do { :while (([/system/ntp/client/get status] != "synchronized") && $nt < 30) do={ :delay 1s; :set nt ($nt + 1) } } on-error={}
:if ([:len [/ip/route/find where dst-address="0.0.0.0/0" and active=yes]] = 0) do={ :set report ($report . "12 internet: the router has no default route (check the WAN settings)\n"); :set fails ($fails + 1); :put "   no default route yet" }

# A WAN address that overlaps the admin LAN or the customer network would break routing. Report it (the router is
# left as it is). BENCH-CHECK: "in" with an ip-prefix on 7.25.1; if it is not understood the check is skipped.
:do {
  :local wi [/ip/address/find where dynamic=yes and interface="ether1"]
  :if ([:len $wi] > 0) do={
    :local wa [/ip/address/get [:pick $wi 0] address]
    :local wn [/ip/address/get [:pick $wi 0] network]
    :if (($wn in 192.168.88.0/24) || (192.168.88.1 in $wa) || ($wn in 10.5.50.0/24) || (10.5.50.1 in $wa)) do={
      :set report ($report . "12 WAN address overlap: the WAN address " . $wa . " overlaps the admin LAN 192.168.88.0/24 or the customer network 10.5.50.0/24. Change that subnet in the billing admin and rebuild the router\n")
      :set fails ($fails + 1)
      :put "   the WAN address overlaps a network of this router"
    }
  }
} on-error={ :put "   (could not check the WAN address against the router networks)" }
:local pr 0
:do { :set pr [/ping 10.99.0.1 count=3] } on-error={}
:if ($pr = 0) do={ :put "   no answer from the billing server yet; the tunnel can take a few seconds to come up" } else={ :put ("   billing server: " . $pr . " of 3 replies") }
:log info "odin: bootstrap finished"
:if ($fails > 0) do={ :put ("odin: finished with " . $fails . " section(s) failed, see the messages above") } else={ :put "odin: all sections done"; :set result "ok" }
:if ([:len $report] > 0) do={ :put "odin: problems:"; :put $report }
:if ([:len $report] > 1500) do={ :set report [:pick $report 0 1500] }; :do { /tool/fetch url="https://billing.example.co.ke/j/TOKEN0123456789TOKEN0123456789TOKEN01234/report" http-method=post http-header-field="Content-Type: text/plain" http-data=("result " . $result . " ros " . $ver . " mgmt " . $mgmt . "\n" . $report) output=none check-certificate=yes } on-error={ :put "   could not send the join report to the server" }
} on-error={
  :put "odin: the bootstrap script stopped early, see below"
  :if ([:len $abort] > 0) do={ :put $abort }
  # The hold is still in the filter (it is removed only at the very end of section 6). Switch the WAN on behind it so
  # the failure report can reach the server: the hold lets the router's own traffic and its answers through.
  :do {
  /ip/dhcp-client enable [find where comment="odin: WAN dhcp"]
  } on-error={ :put "   could not switch the WAN on" }
  :local hw 0
  :while ([:len [/ip/route/find where dst-address="0.0.0.0/0" and active=yes]] = 0 && $hw < 30) do={ :delay 1s; :set hw ($hw + 1) }
  # A reset router's clock can be weeks off, and HTTPS fails until NTP corrects it.
  :local nw 0
  :do { :while (([/system/ntp/client/get status] != "synchronized") && $nw < 30) do={ :delay 1s; :set nw ($nw + 1) } } on-error={}
  :if ([:len $report] > 1500) do={ :set report [:pick $report 0 1500] }; :do { /tool/fetch url="https://billing.example.co.ke/j/TOKEN0123456789TOKEN0123456789TOKEN01234/report" http-method=post http-header-field="Content-Type: text/plain" http-data=("result " . $result . " ros " . $ver . " mgmt " . $mgmt . "\n" . $report) output=none check-certificate=yes } on-error={ :put "   could not send the join report to the server" }
  /file remove [find where name="odin-setup.rsc"]
  /file remove [find where name="odin-reset.rsc"]
  :error "odin: bootstrap stopped; the script files were removed from the router. Fix the cause, then make a new line"
}
/file remove [find where name="odin-setup.rsc"]
/file remove [find where name="odin-reset.rsc"]
