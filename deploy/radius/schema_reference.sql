-- FreeRADIUS <-> ftnbilling schema REFERENCE (PostgreSQL)
--
-- Part of the PPPoE + RADIUS rewrite (design: claude/pppoe-radius-auth-design.md).
-- REFERENCE ONLY. The authoritative DDL ships as store migration 0027 (internal/store/pgstore).
-- This file documents the exact objects FreeRADIUS's rlm_sql queries depend on, so migration 0027
-- and the FreeRADIUS config in ./freeradius/ stay aligned. Do not load this directly in production.
--
-- Entitlement vs authentication: a subscriber ALWAYS authenticates if they exist and the password
-- matches; entitlement only changes the reply attributes (rate limit vs walled group). See README.md.

-- ---------------------------------------------------------------------------
-- 1. Billing-side additions (owned by ftnbilling, written by the app)
-- ---------------------------------------------------------------------------

-- Access method per account; 'ipoe' is the legacy path, 'pppoe' the new one.
-- Clean-replacement cutover keeps this only as a short-lived rollback switch.
ALTER TABLE accounts ADD COLUMN IF NOT EXISTS access_method text NOT NULL DEFAULT 'ipoe'
    CHECK (access_method IN ('ipoe','pppoe'));

-- Per-subscriber PPPoE credential. username defaults to the account Code (immutable, = Paybill acct).
-- secret is readable by FreeRADIUS (see README "Credential storage decision").
CREATE TABLE IF NOT EXISTS ppp_subscribers (
    account_id   text        PRIMARY KEY REFERENCES accounts(id) ON DELETE CASCADE,
    username     text        NOT NULL UNIQUE,
    secret       text        NOT NULL,
    disabled     boolean     NOT NULL DEFAULT false,
    created_at   timestamptz NOT NULL DEFAULT now(),
    rotated_at   timestamptz
);

-- Package rate attributes (today only a symmetric RateLimit() string exists).
-- kbps; burst columns optional (0 = none). RadiusReply() builds Mikrotik-Rate-Limit from these.
ALTER TABLE packages ADD COLUMN IF NOT EXISTS rate_down_kbps  integer NOT NULL DEFAULT 0;
ALTER TABLE packages ADD COLUMN IF NOT EXISTS rate_up_kbps    integer NOT NULL DEFAULT 0;
ALTER TABLE packages ADD COLUMN IF NOT EXISTS burst_down_kbps integer NOT NULL DEFAULT 0;
ALTER TABLE packages ADD COLUMN IF NOT EXISTS burst_up_kbps   integer NOT NULL DEFAULT 0;

-- Per-site (NAS) RADIUS shared secret (sealed in the Go store; mirrored into nas for FreeRADIUS).
ALTER TABLE sites ADD COLUMN IF NOT EXISTS radius_secret text;

-- ---------------------------------------------------------------------------
-- 2. FreeRADIUS-facing tables (created by 0027, read/written by rlm_sql)
-- ---------------------------------------------------------------------------

-- NAS/client list. ftnbilling upserts one row per Site (nasname = Site WireGuard/tunnel IP).
CREATE TABLE IF NOT EXISTS nas (
    id          serial PRIMARY KEY,
    nasname     text   NOT NULL,          -- the RB's address as seen by FreeRADIUS (WireGuard IP)
    shortname   text,
    type        text   DEFAULT 'mikrotik',
    ports       integer,
    secret      text   NOT NULL,
    server      text,
    community   text,
    description text
);
CREATE INDEX IF NOT EXISTS nas_nasname_idx ON nas (nasname);

-- Accounting (FreeRADIUS stock radacct, PostgreSQL). Append/updated by rlm_sql accounting queries.
CREATE TABLE IF NOT EXISTS radacct (
    radacctid           bigserial PRIMARY KEY,
    acctsessionid       text NOT NULL,
    acctuniqueid        text NOT NULL UNIQUE,
    username            text,
    realm               text,
    nasipaddress        inet NOT NULL,
    nasportid           text,
    nasporttype         text,
    acctstarttime       timestamptz,
    acctupdatetime      timestamptz,
    acctstoptime        timestamptz,
    acctinterval        bigint,
    acctsessiontime     bigint,
    acctauthentic       text,
    connectinfo_start   text,
    connectinfo_stop    text,
    acctinputoctets     bigint,
    acctoutputoctets    bigint,
    calledstationid     text,
    callingstationid    text,
    acctterminatecause  text,
    servicetype         text,
    framedprotocol      text,
    framedipaddress     inet,
    framedipv6address   inet,
    framedipv6prefix    inet,
    framedinterfaceid   text,
    delegatedipv6prefix inet
);
CREATE INDEX IF NOT EXISTS radacct_active_session_idx ON radacct (acctuniqueid) WHERE acctstoptime IS NULL;
CREATE INDEX IF NOT EXISTS radacct_start_user_idx     ON radacct (acctstarttime, username);

-- Post-auth log (optional but useful for debugging rejects/accepts).
CREATE TABLE IF NOT EXISTS radpostauth (
    id       bigserial PRIMARY KEY,
    username text NOT NULL,
    pass     text,
    reply    text,
    authdate timestamptz NOT NULL DEFAULT now(),
    class    text
);

-- ---------------------------------------------------------------------------
-- 3. Views rlm_sql authorizes against (live entitlement — no sync)
-- ---------------------------------------------------------------------------

-- Authentication: return the cleartext password for any enabled pppoe subscriber. Entitlement is NOT
-- checked here (unpaid users must still authenticate to reach the walled profile).
CREATE OR REPLACE VIEW radius_authorize AS
SELECT s.username,
       s.secret AS cleartext_password
FROM   ppp_subscribers s
JOIN   accounts a ON a.id = s.account_id
WHERE  s.disabled = false
  AND  a.access_method = 'pppoe';

-- Authorization reply attributes, computed from live entitlement.
-- Entitled  -> normal rate (Mikrotik-Rate-Limit) + default group.
-- Otherwise -> walled group (RB profile that only reaches DNS + /pay).
-- Emitted as (username, attribute, op, value) rows, the rlm_sql reply shape; ordered by prio.
CREATE OR REPLACE VIEW radius_reply AS
WITH ent AS (
    SELECT s.username,
           (a.suspended = false
            AND a.package_id IS NOT NULL AND a.package_id <> ''
            AND a.expires_at > now())            AS entitled,
           p.rate_down_kbps, p.rate_up_kbps,
           p.burst_down_kbps, p.burst_up_kbps,
           a.expires_at
    FROM   ppp_subscribers s
    JOIN   accounts a  ON a.id = s.account_id
    LEFT   JOIN packages p ON p.id = a.package_id
    WHERE  a.access_method = 'pppoe'
)
-- Mikrotik-Rate-Limit "rx/tx" in kbps (append 'k'); burst form "rx/tx rx-burst/tx-burst ..." when set.
SELECT username, 1 AS prio, 'Mikrotik-Rate-Limit' AS attribute, ':=' AS op,
       (CASE WHEN burst_up_kbps > 0 AND burst_down_kbps > 0
             THEN format('%sk/%sk %sk/%sk', rate_up_kbps, rate_down_kbps, burst_up_kbps, burst_down_kbps)
             ELSE format('%sk/%sk', rate_up_kbps, rate_down_kbps) END) AS value
FROM ent WHERE entitled AND rate_down_kbps > 0
UNION ALL
-- Group selects the RB PPP profile: 'default' when entitled, 'walled' otherwise.
SELECT username, 2, 'Mikrotik-Group', ':=',
       CASE WHEN entitled THEN 'default' ELSE 'walled' END
FROM ent;
