# ============================================================================
# PPPoE + RADIUS BNG -- fresh bench install for a MikroTik router (RouterOS v7)
# ----------------------------------------------------------------------------
# Part of the PPPoE + RADIUS rewrite. Design: claude/pppoe-radius-auth-design.md.
# Stands up a RESET router as the PPPoE server / RADIUS client for the bench.
# No live customers: safe to paste whole onto a blank router.
#
# Prerequisites:
#   * The router already reaches FreeRADIUS (on the VPS) -- normally over the
#     existing WireGuard tunnel to the billing server. This script does NOT build
#     WireGuard (per-router keys come from the billing server); bring that up first,
#     or point $radiusIP at a directly-reachable FreeRADIUS on the bench LAN.
#   * The OLT uplink delivers the customer service VLAN (100) UNTAGGED on $ifOLT
#     (V-SOL gi0/1 = hybrid, pvid 100, 100 untagged), so PPPoE rides br-customers.
#
# The three values that MUST agree for RADIUS to work:
#   $radiusSecret  == sites.radius_secret for this building (seed-test-subscriber.sql)
#   $nasSrc        == sites.tunnel_ip for this building (the source IP FreeRADIUS sees;
#                     radius_clients.nasname -- that is how dynamic clients find the secret)
# ============================================================================

# ========================= EDIT THESE =========================
:global ifOLT       "sfp-sfpplus1"        ;# port cabled to the OLT uplink (untagged customer VLAN 100)
:global gwIP        "10.50.0.1"           ;# PPPoE server local gateway address
:global poolFrom    "10.50.0.10"
:global poolTo      "10.50.0.254"
:global radiusIP    "10.99.0.1"           ;# FreeRADIUS address (VPS, over WireGuard -- or bench LAN IP)
:global radiusSecret "CHANGE-ME"          ;# MUST equal this building's sites.radius_secret
:global nasSrc      "10.99.0.2"           ;# this router's WireGuard address (= sites.tunnel_ip)
:global payIP       "10.99.0.1"           ;# billing server address for the /pay walled-garden redirect
:global upDNS       "1.1.1.1,8.8.8.8"
# ==============================================================

:put "odin bench: DNS + customer bridge on $ifOLT"
/ip/dns set servers=$upDNS allow-remote-requests=yes
/interface/bridge add name=br-customers comment="odin: customer bridge"
/interface/bridge/port add bridge=br-customers interface=$ifOLT comment="odin: OLT port"
/ip/address add address=($gwIP . "/24") interface=br-customers comment="odin: PPPoE gateway"
/ip/pool add name=odin-ppp ranges=($poolFrom . "-" . $poolTo) comment="odin: PPPoE client pool"

:put "odin bench: PPP profiles (default = full; walled = unpaid, firewalled to /pay)"
# Entitled sessions land here. Rate limit comes per-session from RADIUS (Mikrotik-Rate-Limit).
/ppp/profile set default local-address=$gwIP remote-address=odin-ppp dns-server=$gwIP
# Unpaid/expired/suspended sessions: RADIUS returns Mikrotik-Group=walled, selecting this profile.
# address-list puts the client IP in odin-walled for the firewall rules below.
/ppp/profile add name=walled local-address=$gwIP remote-address=odin-ppp dns-server=$gwIP \
    address-list=odin-walled comment="odin: walled garden"

:put "odin bench: PPPoE server on br-customers"
/interface/pppoe-server/server add service-name=odin interface=br-customers disabled=no \
    default-profile=walled one-session-per-host=yes authentication=pap,chap,mschap2 \
    comment="odin: PPPoE server"
# default-profile=walled is fail-safe: a session with no RADIUS reply gets the walled profile, not full access.

:put "odin bench: RADIUS client + AAA + CoA"
/radius remove [find where comment="odin: FreeRADIUS"]
/radius add service=ppp address=$radiusIP secret=$radiusSecret src-address=$nasSrc timeout=3s \
    comment="odin: FreeRADIUS"
/radius/incoming set accept=yes port=3799
/ppp/aaa set use-radius=yes accounting=yes interim-update=5m

:put "odin bench: firewall -- walled garden + NAT + MSS clamp"
# Masquerade PPPoE clients out of the WAN. Keyed on the PPPoE client subnet so it
# does not depend on a WAN interface-list (a fresh router has none).
/ip/firewall/nat add chain=srcnat src-address=($poolFrom . "-" . $poolTo) action=masquerade comment="odin: PPPoE out"
# Clamp TCP MSS for the PPPoE path (header overhead -> MTU 1492).
/ip/firewall/mangle add chain=forward protocol=tcp tcp-flags=syn action=change-mss \
    new-mss=clamp-to-pmtu passthrough=yes comment="odin: clamp MSS"

# Walled garden: clients in odin-walled reach only DNS (to the router) + the billing /pay page.
/ip/firewall/filter add chain=forward src-address-list=odin-walled dst-address=$payIP \
    protocol=tcp dst-port=80,443 action=accept comment="odin: walled -> /pay"
/ip/firewall/filter add chain=input src-address-list=odin-walled protocol=udp dst-port=53 \
    action=accept comment="odin: walled DNS udp"
/ip/firewall/filter add chain=input src-address-list=odin-walled protocol=tcp dst-port=53 \
    action=accept comment="odin: walled DNS tcp"
/ip/firewall/filter add chain=forward src-address-list=odin-walled action=reject \
    reject-with=icmp-admin-prohibited comment="odin: walled drop rest"
# Redirect walled HTTP to the payment page (captive).
/ip/firewall/nat add chain=dstnat src-address-list=odin-walled protocol=tcp dst-port=80 \
    action=dst-nat to-addresses=$payIP to-ports=80 comment="odin: walled HTTP -> /pay"

:put "odin bench: done. Check /ppp/active once an ONU dials in; /radius/monitor 0 for RADIUS traffic."
