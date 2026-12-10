# PPPoE + RADIUS — fresh bench install (router + OLT + FreeRADIUS)

Everything to stand up the PPPoE + RADIUS data plane on the bench, end to end. **Bench only — no live
customers**, so this is a clean install, not a migration. Design: `claude/pppoe-radius-auth-design.md`.

```
 ONU (HGU)  --PPPoE over VLAN 100 (untagged on the OLT uplink)-->  MikroTik RB (PPPoE server + RADIUS client)
   user = account Code                                               |  RADIUS auth/acct over WireGuard
   pwd  = account ppp_secret                                         v
                                                          FreeRADIUS (VPS)  --rlm_sql, live views-->  ftnbilling Postgres
   OLT pushes the PPPoE WAN                               dynamic clients                              radius_authorize / radius_reply / radius_clients
```

Three identities must line up (everything else follows):
- **PPPoE user/pwd**: the OLT pushes `user=<accounts.code>` / `pwd=<accounts.ppp_secret>`; FreeRADIUS checks them via `radius_authorize`.
- **RADIUS secret**: the RB's `/radius secret` == `sites.radius_secret` for this building.
- **NAS IP**: the RB's RADIUS source IP (`/radius src-address`) == `sites.tunnel_ip` == `radius_clients.nasname` (dynamic-client lookup).

## Files here
- `mikrotik-bench.rsc` — paste onto a reset RouterOS v7 router (edit the vars at the top).
- `olt-onu-pppoe.txt` — the V-SOL OLT command sequence to give one ONU a PPPoE WAN.
- `seed-test-subscriber.sql` — flip a bench building to `pppoe` and set a test subscriber's password.
- FreeRADIUS config lives one level up in `../radius/` (module, virtual server, schema reference).

## Order of operations

### 1. ftnbilling schema
Migrate the billing DB so the columns and views exist:
```
ispbill migrate          # applies 0027–0029: pppoe columns, radius_authorize/reply/clients views, radacct/radpostauth
```

### 2. FreeRADIUS (on the VPS)
```
apt-get install -y freeradius freeradius-postgresql
# install the ftnbilling config:
cp ../radius/freeradius/mods-available/sql        /etc/freeradius/3.0/mods-available/sql
cp ../radius/freeradius/sites-available/pppoe     /etc/freeradius/3.0/sites-available/pppoe
ln -sf ../mods-available/sql   /etc/freeradius/3.0/mods-enabled/sql
ln -sf ../sites-available/pppoe /etc/freeradius/3.0/sites-enabled/pppoe
```
Then edit:
- `mods-available/sql` → set `server/port/login/password/radius_db` to the ftnbilling Postgres.
- `sites-available/pppoe` → set each `listen { ipaddr = ... }` to the VPS WireGuard address, and in
  `clients pppoe_nas { client wireguard { ipaddr = ... } }` set the **WireGuard subnet** the RBs live on
  (e.g. `10.99.0.0/24`), so only tunnelled routers can be dynamic clients.

Open UDP 1812/1813 (auth/acct) and 3799 (CoA from ftnbilling) **on the WireGuard interface only**. Check and start:
```
freeradius -XC          # config check: must print "Configuration appears to be OK"
freeradius -X           # run in the foreground for the first ONU test (verbose); then: systemctl enable --now freeradius
```

### 3. Seed a bench subscriber
Edit and run `seed-test-subscriber.sql` (pick a real site + account): set `sites.access_mode='pppoe'`,
`sites.radius_secret`, `sites.tunnel_ip` (= the RB's WG IP), and one `accounts.ppp_secret`. Verify with the
`SELECT ... FROM radius_clients/radius_authorize/radius_reply` lines at the bottom of that file.

### 4. MikroTik RB
Reset the router (`/system/reset-configuration no-defaults=yes keep-users=yes`), then **build the WireGuard
tunnel to the VPS first** — the bench script does NOT create it, and without it RADIUS to `10.99.0.1` just
times out (there is no route to the tunnel address). Onboard the RB the normal way: in the billing admin go to
**Admin → Routers**, add (or re-open) this bench router, and apply the setup command / `odin-setup.rsc` it
gives you. That builds the `wg0` interface with this router's keys + the VPS endpoint, and registers the VPS
peer, so `/interface/wireguard print` shows `wg0` and `/ping 10.99.0.1` succeeds. The tunnel IP that onboarding
assigns is this router's `sites.tunnel_ip` → it must equal `$nasSrc` in the bench script and step 3's seed.

Then edit the vars in `mikrotik-bench.rsc` (`$radiusSecret`, `$nasSrc`, `$radiusIP`, `$ifOLT`, pool, `$payIP`)
and paste the whole script. `$radiusSecret` and `$nasSrc` must match step 3. (The masquerade rule keys on the
PPPoE client subnet, so it needs no `WAN` interface-list.)

### 5. OLT
Provision the test ONU with `olt-onu-pppoe.txt`, using `user=<the account code>` and `pwd=<its ppp_secret>`
from step 3. Reboot the ONU if it was authorised before its WAN was set.

## Test (end to end)
1. **ONU dials in**: on the RB, `/ppp/active print` shows the session (name = the account code).
2. **RADIUS flowed**: in `freeradius -X` you see Access-Request → Access-Accept; `/radius/monitor 0` on the RB
   shows a request/accept. `SELECT * FROM radpostauth ORDER BY authdate DESC LIMIT 5;` logs the accept.
3. **Entitled vs walled**: with the account paid (not suspended, package set, `expires_at` in the future) the
   session gets `Mikrotik-Rate-Limit` and full access. Suspend it (or let it expire) and reconnect → it lands
   in the `walled` profile (address-list `odin-walled`), reaching only DNS + the `/pay` page.
4. **Accounting**: `SELECT username, acctstarttime, acctinputoctets, acctoutputoctets FROM radacct ORDER BY acctstarttime DESC;`
   fills while the session is up (Interim-Update every 5 min) and closes on disconnect.
5. **CoA**: once ftnbilling sends CoA/Disconnect (next Go stage), a payment/suspend takes effect mid-session;
   until then, reconnect the session to pick up a changed entitlement.

## Bench-verify checklist (the unknowns to confirm on real hardware)
- **OLT**: `route ipv4 pppoe` on a fresh ONU index 1 applies with only `write` (no `wan_adv commit`); the PPPoE
  WAN survives an **OLT reboot**; MTU 1492 negotiates; long user/pwd reach the RB intact. (See `olt-onu-pppoe.txt`.)
- **RB**: the untagged VLAN-100 customer frames reach `br-customers` (matches the OLT uplink `pvid 100, 100 untagged`);
  the PPPoE server answers on `br-customers`; `/radius src-address` makes requests egress the WireGuard IP.
- **FreeRADIUS**: dynamic-client lookup finds the building by source IP (`radius_clients`); PAP/CHAP/MS-CHAP all
  authenticate against the cleartext `radius_authorize`.

## Not yet built (next Go stages, not needed for this bench test)
- The admin action to flip a building to PPPoE + mint `radius_secret`/`ppp_secret` (step 3 is done by SQL here).
- ftnbilling sending CoA/Disconnect on payment/suspend (step 5 — for now, reconnect to re-read entitlement).
- Retiring the IPoE reconciler rows for pppoe buildings.
