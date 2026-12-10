# FreeRADIUS integration for ftnbilling (PPPoE subscriber auth)

> Part of the PPPoE + RADIUS rewrite. Design: `claude/pppoe-radius-auth-design.md` in the project.
> **Status: Stage 0 — reference artifacts.** The authoritative schema lands as store migration `0027`
> (Go pgstore). This directory holds the FreeRADIUS config and a schema *reference* so the two stay aligned.

## Role in the system

```
ftnbilling (brain + Postgres)          MikroTik RB (BNG, per building)         V-SOL OLT / ONU
  │  owns accounts, packages,            │  PPPoE server on VLAN 100              │ HGU dials PPPoE
  │  accounts, packages, sites           │  RADIUS client -> FreeRADIUS          │ creds pushed by OLT
  │                                      │                                        │
  ▼  rlm_sql (read live state)           ▼  auth/acct UDP 1812/1813               ▼
FreeRADIUS (VPS) ───────────────────────  over WireGuard  ─────────────────────────
  ▲  CoA/Disconnect UDP 3799 originated by ftnbilling directly to the RB on payment/suspend
```

- **FreeRADIUS runs on the VPS** and authenticates PPPoE sessions for every building's RB.
- It reads subscriber state **live from ftnbilling's Postgres** via `rlm_sql` — there is **no separate
  RADIUS account store and no sync job**. The billing DB is the single source of truth.
- Each building (`Site`) is a NAS. FreeRADIUS recognises them via **dynamic clients**: on the first
  packet from an unknown source IP it looks the building up in the `radius_clients` view (over `sites`,
  keyed by the RB's WireGuard address) and caches its secret. So adding a building needs **no `nas` row,
  no sync and no reload** — just a `sites` row with `access_mode='pppoe'` and a `radius_secret`.
- **CoA/Disconnect** (plan/suspend/package-change) is sent by **ftnbilling itself** straight to the RB's
  CoA port (UDP 3799) — CoA is NAS-directed, so it does not need to originate from FreeRADIUS.

## Auth & walled-garden model (important)

Authentication and **entitlement are separated**:

1. **Authentication** proves the subscriber exists and the password matches. An **unpaid / expired /
   suspended** subscriber still **authenticates** — they are **never `Access-Reject`ed**, because a
   rejected session cannot reach the payment page.
2. **Authorization (reply attributes)** encodes entitlement:
   - **Entitled** (not suspended, `expires_at > now`, package set) → `Mikrotik-Rate-Limit` from the
     package and the normal group/pool.
   - **Not entitled** → `Mikrotik-Group = "walled"` (a PPP profile on the RB whose firewall/address-list
     allows only DNS + the billing server `/pay`), optionally a low rate.

This mirrors the current IPoE walled garden (`odin-suspended` + captive redirect) but expressed as a
RADIUS reply instead of per-IP address-list membership.

## Credential storage decision

MikroTik PPPoE auth is PAP/CHAP/MS-CHAP; FreeRADIUS must see the password (or an NT-hash) to verify it.
ftnbilling **generates** each subscriber's PPPoE secret and pushes it to the ONU via the OLT, so the same
value must be readable by FreeRADIUS. The secret is therefore stored in `accounts.ppp_secret` (the PPPoE username is the account `code`) in a
form `rlm_sql` can return as `Cleartext-Password` (bench) — **not** app-level secretbox-sealed, which
FreeRADIUS could not decrypt. Threat model: the secret is machine-generated, per-subscriber, carried only
over the WireGuard tunnel between the RB and the VPS, and grants a single PPPoE line. Harden later with
pgcrypto column encryption + a shared key, or MS-CHAP NT-hashes, if required. **Flagged for review.**

## Files

- `schema_reference.sql` — the Postgres objects FreeRADIUS depends on. The billing-side objects
  (`sites.access_mode='pppoe'`, `accounts.ppp_secret`, package rate columns, and the `radius_authorize`
  / `radius_reply` views) ship in migration `0027`; the accounting tables (`radacct`, `radpostauth`) in
  `0028`; and `sites.radius_secret` + the `radius_clients` view in `0029` (there is no `nas` table).
  Reference only — keep it in lockstep with the migrations.
- `freeradius/mods-available/sql` — the `rlm_sql` module: Postgres connection, custom authorize/reply
  queries against the billing schema and standard `radacct` accounting (dynamic-client lookup lives in
  the PPPoE virtual server, not here).
- `freeradius/sites-available/pppoe` — the virtual server: `authorize` / `authenticate` / `accounting` /
  `post-auth` sections for the PPPoE service.

## Deploy (outline — wired into the installer in a later stage)

1. `apt-get install freeradius freeradius-postgresql`.
2. Create the DB objects (store migration `0027`, run by ftnbilling).
3. Install these configs; `ln -s mods-available/sql mods-enabled/` and `sites-available/pppoe sites-enabled/`.
4. Set the SQL connection (DB host/name/user/pass) and the module-level RADIUS secret policy.
5. Open UDP 1812/1813 (and 3799 for CoA from ftnbilling) on the WireGuard interface only.
6. `freeradius -XC` to check config, then enable the service.
