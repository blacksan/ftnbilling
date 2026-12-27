-- PPPoE + RADIUS was dropped before it was used (PR #133, closed). Its migrations 0027-0029 stay because the bench server ran
-- them; this one takes out everything they added, so the schema is the one of 0026 again. Houses are identified by IPoE + MAC.
SET LOCAL lock_timeout = '10s';

-- Never quietly turn a PPPoE router into an IPoE one: no page ever set the mode, so a row here was put in by hand.
DO $$
BEGIN
  IF EXISTS (SELECT 1 FROM sites WHERE access_mode = 'pppoe') THEN
    RAISE EXCEPTION 'a router is set to access_mode pppoe, which this version does not have: set it to ipoe and rebuild the router first';
  END IF;
END $$;

DROP VIEW radius_clients;
DROP VIEW radius_reply;
DROP VIEW radius_authorize;
DROP TABLE radpostauth;
DROP TABLE radacct;

ALTER TABLE sites DROP COLUMN radius_secret;
ALTER TABLE accounts DROP COLUMN ppp_secret;
ALTER TABLE packages DROP COLUMN rate_down_kbps;
ALTER TABLE packages DROP COLUMN rate_up_kbps;
ALTER TABLE packages DROP COLUMN burst_down_kbps;
ALTER TABLE packages DROP COLUMN burst_up_kbps;

ALTER TABLE sites DROP CONSTRAINT sites_access_mode_check;
ALTER TABLE sites ADD CONSTRAINT sites_access_mode_check CHECK (access_mode IN ('hotspot','ipoe_observe','ipoe'));
