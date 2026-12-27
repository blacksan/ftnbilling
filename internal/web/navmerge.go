package web

import (
	"net/http"
	"net/url"
	"strings"

	"ispbill/internal/store"
)

// The merged admin pages. Several old pages became tabs of one page, each tab with its own address
// (?tab=…, the convention of Equipment and the router page), so it can be linked and bookmarked and the
// browser's Back button moves between tabs:
//
//	/admin/performance?tab=live|usage|uptime      Live now, Usage and quality, Uptime
//	/admin/payments?tab=unmatched|orders|vouchers the ledger (no tab), Unmatched, Orders, Vouchers
//	/admin/security?tab=users|audit               the signed-in user's own page, Users, Audit log
//	/admin/settings/alerts                        Alerts, one more area of Settings
//
// The old addresses answer with a permanent redirect to the new one (query kept, so ?period=, ?site= and the
// flash message survive). Each tab is still served by the handler of the page it came from, so what a role may
// read is decided exactly where it was before.

// navKey is the sidebar item a page lights up.
func navKey(active string) string {
	switch active {
	case "live", "metrics", "uptime":
		return "performance"
	case "payments", "record", "unmatched", "orders", "vouchers":
		return "payments"
	case "network", "map":
		return "network"
	case "ident": // the Problems tab of TR-069
		return "tr069"
	case "equipment", "sites", "fleet", "onus":
		return "equipment"
	case "security", "audit":
		return "security"
	case "set-tools":
		return "tools"
	}
	if strings.HasPrefix(active, "set-") {
		return "settings"
	}
	return active
}

// mTab is one tab of a merged page.
type mTab struct {
	Key, Label, Href string
	N                int
	HasN             bool
}

// tabsFor fills the tab strip of a merged page: Data.MTabs (the tabs this signed-in user may see), Data.MTab (the
// selected one) and Data.MLabel (the strip's accessible name). A page that is not a tab of a merged page gets none.
func (p *adminPage) tabsFor(hasOps bool) {
	var label, cur string
	var tabs []mTab
	switch p.Active {
	case "live", "metrics", "uptime":
		label = "Performance"
		cur = map[string]string{"live": "live", "metrics": "usage", "uptime": "uptime"}[p.Active]
		tabs = []mTab{{Key: "live", Label: "Live", Href: "/admin/performance?tab=live"}, {Key: "usage", Label: "Usage", Href: "/admin/performance?tab=usage"}}
		if hasOps { // the uptime pages need the fleet monitor, as the sidebar item always did
			tabs = append(tabs, mTab{Key: "uptime", Label: "Uptime", Href: "/admin/performance?tab=uptime"})
		}
	case "tr069", "ident": // Problems is the owner's; everybody else has only the check-ins, so no strip
		label, cur = "TR-069", p.Active
		if p.IsOwner {
			tabs = []mTab{{Key: "tr069", Label: "Check-ins", Href: "/admin/tr069"}, {Key: "ident", Label: "Problems", Href: "/admin/ident"}}
		}
	case "payments", "unmatched", "orders", "vouchers":
		label, cur = "Money", p.Active
		tabs = []mTab{{Key: "payments", Label: "Payments", Href: "/admin/payments"},
			{Key: "unmatched", Label: "Unmatched", Href: "/admin/payments?tab=unmatched", N: p.UnmatchedCount, HasN: true},
			{Key: "orders", Label: "Orders", Href: "/admin/payments?tab=orders"},
			{Key: "vouchers", Label: "Vouchers", Href: "/admin/payments?tab=vouchers"}}
	case "security", "audit":
		label, cur = "Security", "you"
		if p.Active == "audit" {
			cur = "audit"
		}
		if p.IsOwner { // Users and Audit are the owner's; everybody else has only their own page, so no strip
			tabs = []mTab{{Key: "you", Label: "You", Href: "/admin/security"},
				{Key: "users", Label: "Users", Href: "/admin/security?tab=users"},
				{Key: "audit", Label: "Audit", Href: "/admin/security?tab=audit"}}
		}
	}
	if len(tabs) == 0 {
		return
	}
	p.Data["MTabs"], p.Data["MTab"], p.Data["MLabel"] = tabs, cur, label
}

// tabOf is the ?tab= of a request when it is one of the keys, else def.
func tabOf(r *http.Request, def string, keys ...string) string {
	t := r.URL.Query().Get("tab")
	for _, k := range keys {
		if k == t {
			return t
		}
	}
	return def
}

// redirectTab is the handler of an old address: a permanent redirect to the page that took it over, with the
// request's own query kept and the given values set.
func redirectTab(path string, set url.Values) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		for k, v := range set {
			q.Set(k, v[0])
		}
		to := path
		if len(q) > 0 {
			to += "?" + q.Encode()
		}
		http.Redirect(w, r, to, http.StatusMovedPermanently)
	}
}

func (s *Server) navMergeRoutes(get func(string, http.HandlerFunc)) {
	get("/admin/performance", s.adminPerformance)
	get("/admin/live", redirectTab("/admin/performance", url.Values{"tab": {"live"}}))
	get("/admin/metrics", redirectTab("/admin/performance", url.Values{"tab": {"usage"}}))
	get("/admin/uptime", redirectTab("/admin/performance", url.Values{"tab": {"uptime"}}))
	get("/admin/unmatched", redirectTab("/admin/payments", url.Values{"tab": {"unmatched"}}))
	get("/admin/orders", redirectTab("/admin/payments", url.Values{"tab": {"orders"}}))
	get("/admin/vouchers", redirectTab("/admin/payments", url.Values{"tab": {"vouchers"}}))
	get("/admin/alerts", redirectTab("/admin/settings/alerts", nil))
	get("/admin/audit", redirectTab("/admin/security", url.Values{"tab": {"audit"}}))
}

// adminPerformance is Live, Usage and Uptime under one address.
func (s *Server) adminPerformance(w http.ResponseWriter, r *http.Request) {
	switch tabOf(r, "live", "live", "usage", "uptime") {
	case "usage":
		s.adminUsageTab(w, r)
	case "uptime":
		s.adminUptime(w, r)
	default:
		s.adminLive(w, r)
	}
}

// ownerTab answers a tab that only owners may read (Users, Audit) with the same page every other owner-only
// address gives; it returns false when it has answered.
func (s *Server) ownerTab(w http.ResponseWriter, r *http.Request) bool {
	u, ok := userOf(r)
	if ok && u.Role == store.RoleOwner {
		return true
	}
	sess, _ := sessOf(r)
	s.forbidden(w, r, sess, u)
	return false
}
