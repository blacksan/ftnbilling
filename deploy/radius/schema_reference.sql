-- FreeRADIUS <-> ftnbilling schema REFERENCE (PostgreSQL)
--
-- Part of the PPPoE + RADIUS rewrite (design: claude/pppoe-radius-auth-design.md).
-- REFERENCE ONLY -- the authoritative DDL ships as store migrations (internal/store/pgstore).
-- Do not load this directly in production.
--
-- Entitlement vs authentication: a subscriber ALWAYS authenticates if they exist and the password
-- matches; entitlement only changes the reply attributes (rate limit vs walled group). See README.md.

-- ---------------------------------------------------------------------------
-- 1. Billing-side objects -- SHIPPED in migration 0027 (authoritative there)
-- ---------------------------------------------------------------------------
-- Access mode is per-BUILDING on sites.access_mode ('ipoe' | 'pppoe'); 0027 relaxes the CHECK to allow
-- 'pppoe'. The per-subscriber credential is a column on accounts (no separate table): the PPPoE username
-- is the immutable account Code, the password is accounts.ppp_secret (readable by FreeRADIUS; see the
-- "Credential storage decision" in README.md). Packages gain rate_down_kbps/rate_up_kbps/burst_* columns.
--
-- Shipped by 0027 (shown here for reference; do not re-create):
--   ALTER TABLE sites    DROP/ADD CONSTRAINT sites_access_mode_check CHECK (access_mode IN ('ipoe','pppoe'));
--   ALTER TABLE accounts ADD COLUMN ppp_secret text NOT NULL DEFAULT '';
--   ALTER TABLE packages ADD COLUMN rate_down_kbps/rate_up_kbps/burst_down_kbps/burst_up_kbps integer NOT NULL DEFAULT 0;
--   CREATE VIEW radius_authorize ...;   -- username + cleartext_password for open pppoe subscribers
--   CREATE VIEW radius_reply ...;       -- (username, prio, attribute, op, value) entitlement-driven reply

-- ---------------------------------------------------------------------------
-- 2. FreeRADIUS-owned tables -- land in a later migration (Stage 2), read/written by rlm_sql.
--    ftnbilling does not model these in its store; they exist only for FreeRADIUS.
-- ---------------------------------------------------------------------------

-- NAS/client list. ftnbilling upserts one row per Site (nasname = the RB's WireGuard address).
CREATE TABLE IF NOT EXISTS nas (
    id          serial PRIMARY KEY,
    nasname     text   NOT NULL,
    shortname   text,
    type        text   DEFAULT 'mikrotik',
    ports       integer,
    secret      text   NOT NULL,
    server      text,
    community   text,
    description text
);
CREATE INDEX IF NOT EXISTS nas_nasname_idx ON nas (nasname);

-- Accounting (FreeRADIUS stock radacct, PostgreSQL). Written by the rlm_sql accounting queries.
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
    framedipaddress     inet
);
CREATE INDEX IF NOT EXISTS radacct_active_session_idx ON radacct (acctuniqueid) WHERE acctstoptime IS NULL;
CREATE INDEX IF NOT EXISTS radacct_start_user_idx     ON radacct (acctstarttime, username);

-- Post-auth log (optional; useful for debugging accepts/rejects).
CREATE TABLE IF NOT EXISTS radpostauth (
    id       bigserial PRIMARY KEY,
    username text NOT NULL,
    pass     text,
    reply    text,
    authdate timestamptz NOT NULL DEFAULT now(),
    class    text
);
