-- Serial-first ONU identity (PR 1 of the TR-069 DeviceID pivot): the ONT register item learns the ONU id it holds on
-- its PON port, the OUI and ProductClass the box reported, and how and when it was bound by serial (bound_by is only
-- ever '' / 'exact' / 'owner'; a MAC never binds). The ONU row learns the register item it is bound to and how far
-- its lifecycle has got (ident_state: discovered, authorised, contacted, linked, provisioned, confirmed). Additive
-- and defaulted, nothing reads them yet. Forward-only; never edit once released. To undo by hand, drop the columns:
--   ALTER TABLE equipment DROP COLUMN onu_id, DROP COLUMN onu_id_at, DROP COLUMN device_oui, DROP COLUMN device_class,
--     DROP COLUMN bound_by, DROP COLUMN bound_at;
--   ALTER TABLE onus DROP COLUMN equipment_id, DROP COLUMN ident_state;
SET LOCAL lock_timeout = '10s';

ALTER TABLE equipment
  ADD COLUMN onu_id integer NOT NULL DEFAULT 0,
  ADD COLUMN onu_id_at timestamptz,
  ADD COLUMN device_oui text NOT NULL DEFAULT '',
  ADD COLUMN device_class text NOT NULL DEFAULT '',
  ADD COLUMN bound_by text NOT NULL DEFAULT '',
  ADD COLUMN bound_at timestamptz;

ALTER TABLE onus
  ADD COLUMN equipment_id text NOT NULL DEFAULT '',
  ADD COLUMN ident_state text NOT NULL DEFAULT '';
