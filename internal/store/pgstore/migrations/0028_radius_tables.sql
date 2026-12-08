-- PPPoE + RADIUS (Stage 2): the FreeRADIUS-owned accounting tables (design: claude/pppoe-radius-auth-design.md).
-- ftnbilling does NOT model these in its store; FreeRADIUS writes them via rlm_sql (see deploy/radius/).
-- The RADIUS client list is NOT a table -- FreeRADIUS reads it (dynamic clients) from the radius_clients
-- view over sites (migration 0029). These two are classified in pgstore/wipe.go (KeptTables).
-- Forward-only; never edit once released.
SET LOCAL lock_timeout = '10s';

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
