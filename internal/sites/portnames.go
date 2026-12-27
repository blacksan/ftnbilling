package sites

import (
	"context"
	"sort"
	"strings"
	"time"

	"ispbill/internal/billing"
	"ispbill/internal/objname"
	"ispbill/internal/routeros"
	"ispbill/internal/store"
)

// Names of the router ports that OLTs are plugged into.
//
// A router can carry several OLTs. Each port with an OLT gets that OLT's name as the port's comment on the router, so WinBox
// (the line above the port) and the Ports tab both show "MgoneOLT1". The comment is used, not the port's RouterOS name: the
// customer VLAN, the bridges, the firewall and every stored role of this server find a port by its name (ether3), and
// RouterOS changes that name everywhere at once, so a renamed port would look like a missing one.
//
// The server marks its own names with oltPortMark. A comment without the mark was written by a person and is left alone.
const (
	oltPortMark    = " [" + objname.Tag + "]"
	oltPortNameMax = 60
)

// oltPortNames is the wanted name of each port (lower case) of a router with an OLT on it. An OLT with no port set is on the OLT uplink
// when it is the only such OLT; two of them say nothing.
func oltPortNames(d *store.Data, eff store.Site) map[string]string {
	on := map[string][]string{}
	var unset []string
	for _, e := range d.OLTsOfSite(eff.ID) {
		name := cleanPortName(store.OLTLabel(e))
		if name == "" {
			continue
		}
		if p := strings.ToLower(strings.TrimSpace(e.RouterPort)); p != "" {
			on[p] = append(on[p], name)
		} else {
			unset = append(unset, name)
		}
	}
	if up := strings.ToLower(eff.OLTInterface); len(unset) == 1 && up != "" && len(on[up]) == 0 {
		on[up] = unset
	}
	out := map[string]string{}
	for p, names := range on {
		sort.Strings(names)
		n := strings.Join(names, ", ")
		if len(n) > oltPortNameMax {
			n = strings.TrimSpace(n[:oltPortNameMax])
		}
		out[p] = n + oltPortMark
	}
	return out
}

// cleanPortName keeps printable ASCII, the only text RouterOS shows the same everywhere.
func cleanPortName(s string) string {
	s = strings.Map(func(r rune) rune {
		if r < 0x20 || r > 0x7e || strings.ContainsRune(`"\$`, r) {
			return -1
		}
		return r
	}, s)
	return strings.Join(strings.Fields(s), " ")
}

// nameOLTPorts writes the names that differ and clears the server's own name from a port whose OLT has left. A name is
// a convenience: a failed write is logged and tried again at the next pass, and never stops the port pass.
//
// Of the ports that may carry the uplink (w.uplink, nil = not known) only those with an OLT or customer role are named: the
// OLT port counts as one there, because the management VLANs on it hold addresses.
func (m *Manager) nameOLTPorts(ctx context.Context, w *fixWriter, ifaces []routeros.Row, eff store.Site) {
	var want map[string]string
	m.st.View(func(d *store.Data) { want = oltPortNames(d, eff) })
	w.portNames = map[string]string{}
	for _, r := range ifaces {
		port, cur := r["name"], r["comment"]
		if port == "" || !physicalType(r["type"]) || port == eff.WANInterface {
			continue
		}
		role := roleOf(eff, port)
		if role != PortRoleOLT && role != PortRoleOLTMgmt && role != PortRoleCustomer && (w.uplink == nil || w.uplink[port]) {
			continue
		}
		name := want[strings.ToLower(port)]
		if cur == name || (cur != "" && !strings.HasSuffix(cur, oltPortMark)) {
			continue
		}
		w.portNames[port] = name
		if err := w.setRow(ctx, "/interface", r, map[string]string{"comment": name}); err != nil {
			m.log.Warn("could not name the OLT's port on the router", "site", eff.ID, "port", port, "err", err)
			return
		}
		if name == "" {
			w.note("cleared the OLT name of %s", port)
		} else {
			w.note("named %s %s", port, strings.TrimSuffix(name, oltPortMark))
		}
	}
}

// NameOLTPorts names the ports of a router in the background, right after an OLT was saved. It writes names and nothing
// else (no port pass runs), and leaves a router with paused automatic fixes alone; the sweep does whatever is left.
func (m *Manager) NameOLTPorts(siteID string) {
	var site store.Site
	m.st.View(func(d *store.Data) { site = d.Sites[siteID] })
	if site.ID == "" || !site.Runnable() || m.AutoFixPause(siteID).Paused {
		return
	}
	m.cport.wg.Add(1)
	go func() {
		defer m.cport.wg.Done()
		m.mu.RLock()
		parent := m.ctx
		m.mu.RUnlock()
		if parent == nil {
			parent = context.Background()
		}
		ctx, cancel := context.WithTimeout(parent, 30*time.Second)
		defer cancel()
		e := m.cport.entry(siteID)
		if e.run.LockCtx(ctx) != nil {
			return
		}
		defer e.run.Unlock()
		rt := m.Router(siteID)
		bridges, err := rt.Rows(ctx, "/interface/bridge", nil)
		if err != nil || !billing.HasV5Layout(bridges) {
			return
		}
		ifaces, err := rt.Rows(ctx, "/interface", nil)
		if err != nil {
			return
		}
		eff := m.Effective(site)
		w := m.newFixWriter(rt, eff)
		m.nameOLTPorts(ctx, w, ifaces, eff)
		if len(w.applied) > 0 {
			_ = m.st.Update(func(d *store.Data) error {
				d.AddEvent(store.Event{Time: m.now(), SiteID: siteID, Kind: "audit", Actor: ActorSystem, Msg: "ports: " + strings.Join(w.applied, "; ")})
				return nil
			})
			m.dropPortsView(siteID)
		}
	}()
}
