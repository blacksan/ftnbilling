-- ============================================================================
-- Seed a bench PPPoE building + test subscriber (run against ftnbilling's Postgres).
-- ----------------------------------------------------------------------------
-- There is no admin "set building to PPPoE" action yet (that is the next Go stage), so for the
-- bench we flip a building to pppoe and set a subscriber's PPPoE password directly. FreeRADIUS
-- then serves them live through the radius_authorize / radius_reply / radius_clients views.
--
-- Prerequisite: ftnbilling is migrated to >= 0029 (ispbill migrate), so the columns and views exist.
-- Pick a real site id and a real account on it (SELECT id,name,tunnel_ip FROM sites; SELECT id,code,site_id FROM accounts;).
-- ============================================================================

-- 1) Make the bench building a PPPoE NAS.
--    radius_secret MUST equal $radiusSecret in mikrotik-bench.rsc.
--    tunnel_ip MUST equal the RB's WireGuard address ($nasSrc in the .rsc) -- it is the NAS IP
--    FreeRADIUS sees, and radius_clients.nasname is matched on it for the dynamic-client lookup.
UPDATE sites
   SET access_mode   = 'pppoe',
       radius_secret = 'CHANGE-ME'          -- == $radiusSecret in mikrotik-bench.rsc
 WHERE id = 's111111';                      -- <-- the bench building's site id
-- If tunnel_ip is not already the RB's WireGuard address, set it to match $nasSrc:
-- UPDATE sites SET tunnel_ip = '10.99.0.2' WHERE id = 's111111';

-- 2) Give a test account a PPPoE password. The PPPoE username is the account Code.
--    These two values are what the OLT pushes to the ONU (user=<CODE> pwd=<PPPSECRET>).
UPDATE accounts
   SET ppp_secret = 'testpass123'           -- <-- the ONU's PPPoE password
 WHERE code = 'ABC123';                     -- <-- the test account's code (= PPPoE username)

-- 3) (optional) explicit rate for the package; otherwise radius_reply falls back to speed_mbps.
-- UPDATE packages SET rate_down_kbps = 20000, rate_up_kbps = 20000 WHERE id = '<package id>';

-- ---------------------------------------------------------------------------
-- Verify FreeRADIUS will see everything (run these SELECTs after the UPDATEs):
--   SELECT * FROM radius_clients;                              -- the building, nasname = RB tunnel_ip
--   SELECT * FROM radius_authorize WHERE username = 'ABC123';  -- username + cleartext_password
--   SELECT * FROM radius_reply     WHERE username = 'ABC123';  -- Mikrotik-Rate-Limit + Mikrotik-Group
-- An entitled account (not suspended, package set, expires_at in the future) should show a rate and
-- Mikrotik-Group=default; otherwise Mikrotik-Group=walled. Toggle by extending/suspending the account.
-- ---------------------------------------------------------------------------
