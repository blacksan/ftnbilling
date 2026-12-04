package store

// SerialMACAnchors returns the register item an account's ONU is linked to by serial (ONU.EquipmentID; "" when
// the box is not bound to an item) and the MACs that link records: the item's own MAC and the WAN MACs the box
// reported. They are the anchors of the ONU's MAC set on the data plane. The path is account -> ONU (serial) ->
// equipment, so it is the serial link that selects the MACs; a MAC never selects the ONU. Read-only.
func (d *Data) SerialMACAnchors(accountID string) (equipmentID string, macs []string) {
	o, ok := d.ONUOfAccount(accountID)
	if !ok {
		return "", nil
	}
	seen := map[string]bool{}
	add := func(m string) {
		if c, ok := CanonMAC(m); ok && !seen[c] {
			seen[c] = true
			macs = append(macs, c)
		}
	}
	if e, ok := d.Equipment[o.EquipmentID]; ok && o.EquipmentID != "" {
		equipmentID = e.ID
		add(e.MAC)
	}
	for _, m := range o.MACs {
		add(m)
	}
	return equipmentID, macs
}
