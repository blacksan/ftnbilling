-- PPPoE + RADIUS foundation (Stage 1 of the rewrite; design: claude/pppoe-radius-auth-design.md).
-- Makes 'pppoe' a valid building access mode, adds the per-account PPPoE secret and the package rate
-- attributes, and creates the two views FreeRADIUS authorizes against (rlm_sql; see deploy/radius/).
-- Inert until data-plane stages flip a building to access_mode='pppoe'. Forward-only; never edit once released.
SET LOCAL lock_timeout = '10s';

-- 'pppoe' becomes a valid Site.access_mode. The legacy 'hotspot'/'ipoe_observe' values are gone
-- (migration 0006 set every row to 'ipoe'), so the new check allows only 'ipoe' and 'pppoe'.
ALTER TABLE sites DROP CONSTRAINT sites_access_mode_check;
ALTER TABLE sites ADD CONSTRAINT sites_access_mode_check CHECK (access_mode IN ('ipoe', 'pppoe'));

-- Per-account PPPoE secret. The PPPoE username is the account Code. FreeRADIUS reads this value to
-- authenticate the session, so it is stored readable (not sealed). '' = no credential issued yet.
ALTER TABLE accounts ADD COLUMN ppp_secret text NOT NULL DEFAULT '';

-- Package rate attributes for the RADIUS reply (kbps; 0 = fall back to speed_mbps). Mikrotik-Rate-Limit.
ALTER TABLE packages ADD COLUMN rate_down_kbps  integer NOT NULL DEFAULT 0;
ALTER TABLE packages ADD COLUMN rate_up_kbps    integer NOT NULL DEFAULT 0;
ALTER TABLE packages ADD COLUMN burst_down_kbps integer NOT NULL DEFAULT 0;
ALTER TABLE packages ADD COLUMN burst_up_kbps   integer NOT NULL DEFAULT 0;

-- Authentication view: the cleartext password for every open PPPoE subscriber. Entitlement is NOT
-- checked here -- an unpaid/expired/suspended subscriber must still authenticate to reach the walled
-- reply (see deploy/radius/README.md). FreeRADIUS authorize_check_query reads this.
CREATE VIEW radius_authorize AS
SELECT a.code         AS username,
       a.ppp_secret   AS cleartext_password
FROM   accounts a
JOIN   sites s ON s.id = a.site_id
WHERE  s.access_mode = 'pppoe'
  AND  a.closed_at IS NULL
  AND  a.ppp_secret <> '';

-- Authorization reply view: live entitlement -> reply attributes, as (username, prio, attribute, op,
-- value) rows (the rlm_sql reply shape). Entitled -> Mikrotik-Rate-Limit + 'default' group; otherwise
-- -> 'walled' group only (the RB profile that reaches just DNS + /pay). FreeRADIUS authorize_reply_query.
CREATE VIEW radius_reply AS
WITH ent AS (
    SELECT a.code AS username,
           (a.suspended = false
            AND a.package_id IS NOT NULL AND a.package_id <> ''
            AND a.expires_at IS NOT NULL AND a.expires_at > now())              AS entitled,
           COALESCE(NULLIF(p.rate_down_kbps, 0), NULLIF(p.speed_mbps, 0) * 1000, 2000) AS down_kbps,
           COALESCE(NULLIF(p.rate_up_kbps, 0),   NULLIF(p.speed_mbps, 0) * 1000, 2000) AS up_kbps,
           COALESCE(p.burst_down_kbps, 0)                                      AS burst_down_kbps,
           COALESCE(p.burst_up_kbps, 0)                                        AS burst_up_kbps
    FROM   accounts a
    JOIN   sites s ON s.id = a.site_id
    LEFT   JOIN packages p ON p.id = a.package_id
    WHERE  s.access_mode = 'pppoe' AND a.closed_at IS NULL AND a.ppp_secret <> ''
)
SELECT username, 1 AS prio, 'Mikrotik-Rate-Limit' AS attribute, ':=' AS op,
       CASE WHEN burst_up_kbps > 0 AND burst_down_kbps > 0
            THEN format('%sk/%sk %sk/%sk', up_kbps, down_kbps, burst_up_kbps, burst_down_kbps)
            ELSE format('%sk/%sk', up_kbps, down_kbps) END AS value
FROM ent WHERE entitled
UNION ALL
SELECT username, 2, 'Mikrotik-Group', ':=',
       CASE WHEN entitled THEN 'default' ELSE 'walled' END
FROM ent;
