-- PPPoE + RADIUS (Stage 2): the FreeRADIUS-owned tables (design: claude/pppoe-radius-auth-design.md).
-- ftnbilling does NOT model these in its store; FreeRADIUS reads/writes them via rlm_sql (see
-- deploy/radius/). ftnbilling upserts nas rows (one per pppoe building) in a later stage. They are
-- classified in pgstore/wipe.go (KeptTables). Forward-only; never edit once released.
SET LOCAL lock_timeout = '10s';

-- NAS/client list: one row per building (nasname = the RB's WireGuard address). FreeRADIUS read_clients.
CREATE TABLE nas (
    id          serial PRIMARY KEY,
    nasname     text NOT NULL,
    shortname   text,
    type        text DEFAULT 'mikrotik',
    ports       integer,
    secret      text NOT NULL,
    server      text,
    community   text,
    description text
);
CREATE INDEX nas_nasname_idx ON nas (nasname);

-- Session accounting (FreeRADIUS stock radacct, PostgreSQL). Written by the rlm_sql accounting queries.
CREATE TABLE radacct (
    radacctid          bigserial PRIMARY KEY,
    acctsessionid      text NOT NULL,
    acctuniqueid       text NOT NULL UNIQUE,
    username           text,
    realm              text,
    nasipaddress       inet NOT NULL,
    nasportid          text,
    nasporttype        text,
    acctstarttime      timestamptz,
    acctupdatetime     timestamptz,
    acctstoptime       timestamptz,
    acctinterval       bigint,
    acctsessiontime    bigint,
    acctauthentic      text,
    connectinfo_start  text,
    connectinfo_stop   text,
    acctinputoctets    bigint,
    acctoutputoctets   bigint,
    calledstationid    text,
    callingstationid   text,
    acctterminatecause text,
    servicetype        text,
    framedprotocol     text,
    framedipaddress    inet
);
CREATE INDEX radacct_active_session_idx ON radacct (acctuniqueid) WHERE acctstoptime IS NULL;
CREATE INDEX radacct_start_user_idx     ON radacct (acctstarttime, username);

-- Auth log (FreeRADIUS stock radpostauth): accepts/rejects, for debugging.
CREATE TABLE radpostauth (
    id       bigserial PRIMARY KEY,
    username text NOT NULL,
    pass     text,
    reply    text,
    authdate timestamptz NOT NULL DEFAULT now(),
    class    text
);
