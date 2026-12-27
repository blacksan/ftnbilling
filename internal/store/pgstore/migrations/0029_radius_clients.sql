-- PPPoE + RADIUS (Stage 3): per-building RADIUS NAS secret + the client-list view FreeRADIUS reads.
-- Design: claude/pppoe-radius-auth-design.md. FreeRADIUS uses "dynamic clients": on the first packet
-- from an unknown NAS it looks the building up in radius_clients by source IP (no nas table, no sync,
-- no reload when a building is added). Forward-only; never edit once released.
SET LOCAL lock_timeout = '10s';

-- Shared secret between a building's RB (as a RADIUS NAS) and FreeRADIUS. FreeRADIUS reads it via the
-- view below, so it is stored readable (not sealed), like the PPPoE secret. '' = none issued yet.
ALTER TABLE sites ADD COLUMN radius_secret text NOT NULL DEFAULT '';

-- RADIUS client list: one row per live pppoe building, keyed by the RB's WireGuard address (the source
-- IP FreeRADIUS sees). FreeRADIUS's dynamic-client lookup selects secret/shortname by nasname.
CREATE VIEW radius_clients AS
SELECT s.tunnel_ip     AS nasname,
       s.name          AS shortname,
       s.radius_secret AS secret,
       'mikrotik'      AS nastype
FROM   sites s
WHERE  s.access_mode = 'pppoe'
  AND  s.disabled = false
  AND  s.removed = false
  AND  s.tunnel_ip <> ''
  AND  s.radius_secret <> '';
