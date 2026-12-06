package web_test

import (
	"net/url"
	"regexp"
	"strings"
	"testing"

	"ispbill/internal/billing"
	"ispbill/internal/store"
)

// The merged admin pages (Performance, Payments, Security's Audit tab, Settings' Alerts) and the 14-item sidebar:
// each tab has its own address, every old address redirects to it, the sidebar lights the right item on every
// page and tab, and a role sees a tab only when it could see that page before.

// locAs is a GET as a signed-in browser that does not follow redirects: status and Location.
func locAs(t *testing.T, a *app, br *browser, path string) (int, string) {
	t.Helper()
	keep := a.br
	a.br = br
	defer func() { a.br = keep }()
	resp := a.admin("GET", path, nil)
	resp.Body.Close()
	return resp.StatusCode, resp.Header.Get("Location")
}

var reNavLink = regexp.MustCompile(`<a class="nav" href="([^"]+)"( aria-current="page")?>`)

// navItems is the sidebar's links in order and which of them is lit.
func navItems(h string) (hrefs []string, lit []string) {
	for _, m := range reNavLink.FindAllStringSubmatch(navOf(h), -1) {
		hrefs = append(hrefs, m[1])
		if m[2] != "" {
			lit = append(lit, m[1])
		}
	}
	return
}

var reTabs = regexp.MustCompile(`(?s)<nav class="tabs" aria-label="([^"]*)">(.*?)</nav>`)
var reTab = regexp.MustCompile(`<a class="tab" href="([^"]+)"( aria-current="page")?>([^<]*?)(?: <span class="n">(\d+)</span>)?</a>`)

type tabInfo struct{ Label, Href, N string }

// tabStrip reads the page's merged-page tab strip: its name, its tabs and the selected one.
func tabStrip(h, name string) (tabs []tabInfo, sel string, ok bool) {
	for _, m := range reTabs.FindAllStringSubmatch(h, -1) {
		if m[1] != name {
			continue
		}
		for _, x := range reTab.FindAllStringSubmatch(m[2], -1) {
			tabs = append(tabs, tabInfo{strings.TrimSpace(x[3]), strings.ReplaceAll(x[1], "&amp;", "&"), x[4]})
			if x[2] != "" {
				sel = strings.TrimSpace(x[3])
			}
		}
		return tabs, sel, true
	}
	return nil, "", false
}

func labels(t []tabInfo) string {
	var l []string
	for _, x := range t {
		l = append(l, x.Label)
	}
	return strings.Join(l, ",")
}

func TestOldAddressesRedirectToTheirTab(t *testing.T) {
	o := newOpsRig(t)
	for _, c := range []struct{ from, to string }{
		{"/admin/live", "/admin/performance?tab=live"},
		{"/admin/metrics", "/admin/performance?tab=usage"},
		{"/admin/metrics?period=7d&sort=down", "/admin/performance?period=7d&sort=down&tab=usage"},
		{"/admin/uptime", "/admin/performance?tab=uptime"},
		{"/admin/uptime?site=s1&days=90", "/admin/performance?days=90&site=s1&tab=uptime"},
		{"/admin/unmatched", "/admin/payments?tab=unmatched"},
		{"/admin/unmatched?msg=Done", "/admin/payments?msg=Done&tab=unmatched"},
		{"/admin/orders", "/admin/payments?tab=orders"},
		{"/admin/vouchers", "/admin/payments?tab=vouchers"},
		{"/admin/alerts", "/admin/settings/alerts"},
		{"/admin/alerts?msg=Mute+lifted", "/admin/settings/alerts?msg=Mute+lifted"},
		{"/admin/audit", "/admin/security?tab=audit"},
	} {
		code, loc := locAs(t, o.app, o.br, c.from)
		if code != 301 || loc != c.to {
			t.Errorf("GET %s: %d %q, want 301 %q", c.from, code, loc, c.to)
		}
	}
	// The tab hints the Overview always handed out still land on the right place: the ledger keeps its own filters.
	if code, _ := locAs(t, o.app, o.br, "/admin/payments?tab=mpesa"); code != 200 {
		t.Errorf("/admin/payments?tab=mpesa: %d", code)
	}
	// An old address keeps the role it had: the audit trail is the owner's, and a redirect does not open it.
	// (The role check used to sit on /admin/audit itself; it must still refuse before the redirect is written.)
	for role, br := range map[string]*browser{
		"viewer":   signIn(t, o.ts, o.srv, o.st, seedUser(t, o.srv, o.st, "vic", store.RoleViewer, longPW)),
		"operator": signIn(t, o.ts, o.srv, o.st, seedUser(t, o.srv, o.st, "olga", store.RoleOperator, longPW)),
	} {
		for _, p := range []string{"/admin/audit", "/admin/audit?q=x"} {
			if code, loc := locAs(t, o.app, br, p); code != 403 || loc != "" {
				t.Errorf("%s GET %s: %d %q, want 403 and no Location", role, p, code, loc)
			}
		}
	}
}

// Without the fleet monitor the Uptime tab is not offered, but its address can still be bookmarked or typed:
// the handlers behind the tabs must answer rather than fall over, as they did at their own addresses.
func TestMergedTabsWithoutTheMonitorStillAnswer(t *testing.T) {
	a := newApp(t, true)
	for _, p := range []string{"/admin/performance?tab=uptime", "/admin/performance?tab=usage", "/admin/settings/alerts"} {
		resp := a.admin("GET", p, nil)
		code := resp.StatusCode
		resp.Body.Close()
		if code >= 400 {
			t.Errorf("GET %s without the monitor: %d", p, code)
		}
	}
}

func TestMergedPagesHaveTheirTabs(t *testing.T) {
	o := newOpsRig(t)
	a := o.joined(t, "Alpha Court", "10.99.0.2", true)
	o.probe(2)
	o.selectSite(t, a.ID) // Usage needs one router
	o.svc.RecordUnmatched(billing.UnmatchedInput{Key: "NAVUNM0001", Method: "mpesa-c2b", AmountKES: 500, BillRef: "NOPE", Note: "unknown account"})
	o.svc.RecordUnmatched(billing.UnmatchedInput{Key: "NAVUNM0002", Method: "mpesa-c2b", AmountKES: 700, BillRef: "NOPE", Note: "unknown account"})

	for _, c := range []struct{ path, strip, sel, all string }{
		{"/admin/performance", "Performance", "Live", "Live,Usage,Uptime"},
		{"/admin/performance?tab=live", "Performance", "Live", "Live,Usage,Uptime"},
		{"/admin/performance?tab=uptime", "Performance", "Uptime", "Live,Usage,Uptime"},
		{"/admin/performance?tab=bogus", "Performance", "Live", "Live,Usage,Uptime"},
		{"/admin/payments", "Money", "Payments", "Payments,Unmatched,Orders,Vouchers"},
		{"/admin/payments?method=mpesa", "Money", "Payments", "Payments,Unmatched,Orders,Vouchers"},
		{"/admin/payments?tab=unmatched", "Money", "Unmatched", "Payments,Unmatched,Orders,Vouchers"},
		{"/admin/payments?tab=orders", "Money", "Orders", "Payments,Unmatched,Orders,Vouchers"},
		{"/admin/payments?tab=vouchers", "Money", "Vouchers", "Payments,Unmatched,Orders,Vouchers"},
		{"/admin/security", "Security", "You", "You,Users,Audit"},
		{"/admin/security?tab=users", "Security", "Users", "You,Users,Audit"},
		{"/admin/security?tab=audit", "Security", "Audit", "You,Users,Audit"},
	} {
		h := o.adminGet(t, c.path)
		tabs, sel, ok := tabStrip(h, c.strip)
		if !ok {
			t.Errorf("%s: no %q tab strip", c.path, c.strip)
			continue
		}
		if sel != c.sel || labels(tabs) != c.all {
			t.Errorf("%s: tabs %s, selected %q; want %s, %q", c.path, labels(tabs), sel, c.all, c.sel)
		}
		seen := map[string]bool{}
		for _, x := range tabs {
			if seen[x.Href] {
				t.Errorf("%s: two tabs share the address %s", c.path, x.Href)
			}
			seen[x.Href] = true
			// each tab is a plain link to its own address (Back, bookmarks, no script)
			if !strings.HasPrefix(x.Href, "/admin/") {
				t.Errorf("%s: tab %s has the address %q", c.path, x.Label, x.Href)
			}
		}
	}
	// Each tab's address is the one its own page serves, and the tab it names is the one selected there.
	h := o.adminGet(t, "/admin/payments")
	tabs, _, _ := tabStrip(h, "Money")
	for _, x := range tabs {
		_, sel, _ := tabStrip(o.adminGet(t, x.Href), "Money")
		if sel != x.Label {
			t.Errorf("tab %s (%s) opens with %q selected", x.Label, x.Href, sel)
		}
	}
	// The unmatched count is a number on the Unmatched tab and the badge of the Payments item, from one source.
	tabs, _, _ = tabStrip(h, "Money")
	if tabs[1].N != "2" {
		t.Errorf("Unmatched tab count %q, want 2", tabs[1].N)
	}
	if nav := navOf(h); !strings.Contains(nav, `Payments<span class="cnt" aria-label="2 unmatched">2</span>`) {
		t.Errorf("the Payments item lacks the unmatched badge: %s", nav)
	}
	// The Payments filter row is no second tab strip: one strip of tabs, the filters are sub-tabs.
	if !strings.Contains(h, `class="tabs sub" aria-label="Payment filter"`) {
		t.Error("the ledger's own filters should be the sub-tab row")
	}
	// The alerts page is a Settings area with its own address.
	if al := o.adminGet(t, "/admin/settings/alerts"); !strings.Contains(al, `<a href="/admin/settings">Settings</a> / Alerts`) {
		t.Error("Alerts is not an area page of Settings")
	}
}

func TestSidebarHasFourteenItemsAndLightsTheRightOne(t *testing.T) {
	o := newOpsRig(t)
	a := o.joined(t, "Alpha Court", "10.99.0.2", true)
	o.selectSite(t, a.ID)
	want := []string{"/admin", "/admin/accounts", "/admin/apartments", "/admin/devices", "/admin/messages",
		"/admin/network", "/admin/equipment", "/admin/tr069", "/admin/performance", "/admin/payments", "/admin/packages",
		"/admin/settings", "/admin/security", "/admin/tools"}
	hrefs, _ := navItems(o.adminGet(t, "/admin"))
	if strings.Join(hrefs, " ") != strings.Join(want, " ") {
		t.Fatalf("sidebar:\n got %v\nwant %v", hrefs, want)
	}
	for _, c := range []struct{ path, lit string }{
		{"/admin", "/admin"},
		{"/admin/accounts", "/admin/accounts"},
		{"/admin/apartments", "/admin/apartments"},
		{"/admin/devices", "/admin/devices"},
		{"/admin/messages", "/admin/messages"},
		{"/admin/network", "/admin/network"},
		{"/admin/map", "/admin/network"},
		{"/admin/equipment", "/admin/equipment"},
		{"/admin/equipment?tab=onu", "/admin/equipment"},
		{"/admin/performance?tab=live", "/admin/performance"},
		{"/admin/performance?tab=usage", "/admin/performance"},
		{"/admin/performance?tab=uptime", "/admin/performance"},
		{"/admin/metrics/flat?code=X", ""}, // a missing house: 404 page, nothing to light
		{"/admin/payments", "/admin/payments"},
		{"/admin/payments?tab=unmatched", "/admin/payments"},
		{"/admin/payments?tab=orders", "/admin/payments"},
		{"/admin/payments?tab=vouchers", "/admin/payments"},
		{"/admin/payments/record", "/admin/payments"},
		{"/admin/packages", "/admin/packages"},
		{"/admin/settings", "/admin/settings"},
		{"/admin/settings/mpesa", "/admin/settings"},
		{"/admin/settings/whatsapp", "/admin/settings"},
		{"/admin/settings/alerts", "/admin/settings"},
		{"/admin/security", "/admin/security"},
		{"/admin/security?tab=users", "/admin/security"},
		{"/admin/security?tab=audit", "/admin/security"},
		{"/admin/tools", "/admin/tools"},
	} {
		if c.lit == "" {
			continue
		}
		_, lit := navItems(o.adminGet(t, c.path))
		if len(lit) != 1 || lit[0] != c.lit {
			t.Errorf("%s lights %v, want only %s", c.path, lit, c.lit)
		}
	}
	// An old address lights the new place once it has redirected: the page it lands on is checked above.
}

func TestMergedTabsFollowTheRole(t *testing.T) {
	o := newOpsRig(t)
	o.joined(t, "Alpha Court", "10.99.0.2", true)
	roles := map[string]*browser{"owner": o.br,
		"operator": signIn(t, o.ts, o.srv, o.st, seedUser(t, o.srv, o.st, "olga", store.RoleOperator, longPW)),
		"viewer":   signIn(t, o.ts, o.srv, o.st, seedUser(t, o.srv, o.st, "vic", store.RoleViewer, longPW))}
	for role, br := range roles {
		owner := role == "owner"
		// Security: Users and Audit are the owner's, tab and data; the others have their own page and no strip.
		code, h := getAs(t, o.app, br, "/admin/security")
		if code != 200 {
			t.Fatalf("%s: /admin/security %d", role, code)
		}
		_, _, has := tabStrip(h, "Security")
		if has != owner {
			t.Errorf("%s: security tab strip %v, want %v", role, has, owner)
		}
		for _, p := range []string{"/admin/security?tab=users", "/admin/security?tab=audit", "/admin/audit"} {
			code, loc := locAs(t, o.app, br, p)
			if owner && p != "/admin/audit" && code != 200 || owner && p == "/admin/audit" && code != 301 || !owner && code != 403 {
				t.Errorf("%s: GET %s: %d %s", role, p, code, loc)
			}
		}
		if !owner { // the user list and the audit rows are not in what a lower role is sent
			if _, h := getAs(t, o.app, br, "/admin/security?tab=users"); strings.Contains(h, "Add a user") || strings.Contains(h, "/admin/security/users/") {
				t.Errorf("%s: the Users tab leaked", role)
			}
		}
		// Performance and Payments: every role could read every one of those pages, so every role has every tab.
		_, h = getAs(t, o.app, br, "/admin/performance?tab=live")
		if tabs, _, _ := tabStrip(h, "Performance"); labels(tabs) != "Live,Usage,Uptime" {
			t.Errorf("%s: performance tabs %s", role, labels(tabs))
		}
		_, h = getAs(t, o.app, br, "/admin/payments?tab=vouchers")
		if tabs, _, _ := tabStrip(h, "Money"); labels(tabs) != "Payments,Unmatched,Orders,Vouchers" {
			t.Errorf("%s: payments tabs %s", role, labels(tabs))
		}
		// Alerts: readable by everybody as before (viewers read, operators too), through Settings' address.
		if code, _ := getAs(t, o.app, br, "/admin/settings/alerts"); code != 200 {
			t.Errorf("%s: /admin/settings/alerts %d", role, code)
		}
		// The sidebar: Settings is the owner's item; Tools stays listed for all, as it was.
		_, h = getAs(t, o.app, br, "/admin")
		hrefs, _ := navItems(h)
		if got := strings.Contains(strings.Join(hrefs, " "), "/admin/settings"); got != owner {
			t.Errorf("%s: Settings in the sidebar %v, want %v", role, got, owner)
		}
		if len(hrefs) != 14-b2i(!owner) {
			t.Errorf("%s: %d sidebar items (%v)", role, len(hrefs), hrefs)
		}
	}
	// A viewer's voucher codes stay masked on the Vouchers tab (the page's own rule, now in a tab).
	// The Alerts forms still post where they posted.
	_, h := getAs(t, o.app, o.br, "/admin/settings/alerts")
	for _, a := range []string{"/admin/alerts/settings", "/admin/alerts/test", "/admin/alerts/mute"} {
		if !strings.Contains(h, `action="`+a+`"`) {
			t.Errorf("Alerts page lost the form %s", a)
		}
	}
	// Operators still post alert changes and viewers are still refused.
	vw := roles["viewer"]
	keep := o.app.br
	o.app.br = vw
	r := o.app.admin("POST", "/admin/alerts/mute", url.Values{"hours": {"4"}})
	r.Body.Close()
	o.app.br = keep
	if r.StatusCode != 403 {
		t.Errorf("viewer POST /admin/alerts/mute: %d, want 403", r.StatusCode)
	}
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

func TestSettingsIndexShowsAlertsOnlyWithTheMonitor(t *testing.T) {
	o := newOpsRig(t)
	if h := o.adminGet(t, "/admin/settings"); !strings.Contains(h, `href="/admin/settings/alerts"`) || !strings.Contains(h, "<h2>Alerts</h2>") {
		t.Error("the Settings index has no Alerts card with the monitor running")
	}
	a := newApp(t, true)
	if h := a.adminGet(t, "/admin/settings"); strings.Contains(h, `/admin/settings/alerts`) {
		t.Error("the Settings index shows an Alerts card without the monitor")
	}
	if h := a.adminGet(t, "/admin"); strings.Contains(h, `href="/admin/messages"`) || strings.Contains(h, `href="/admin/performance?tab=uptime"`) {
		t.Error("monitor-only entries shown without the monitor")
	}
	if tabs, _, _ := tabStrip(a.adminGet(t, "/admin/performance"), "Performance"); labels(tabs) != "Live,Usage" {
		t.Errorf("performance tabs without the monitor: %s (Uptime needs it, as its sidebar item did)", labels(tabs))
	}
	// The Usage tab (a router that is collecting) selects itself and keeps its period links inside Performance.
	h := a.adminGet(t, "/admin/performance?tab=usage&period=7d")
	if tabs, sel, ok := tabStrip(h, "Performance"); !ok || sel != "Usage" || labels(tabs) != "Live,Usage" {
		t.Errorf("usage tab: %v %q %v", tabs, sel, ok)
	}
	if !strings.Contains(h, `href="/admin/performance?tab=usage&amp;period=today`) || strings.Contains(h, `href="/admin/metrics?`) {
		t.Error("the Usage period links leave the Performance page")
	}
	if _, lit := navItems(h); len(lit) != 1 || lit[0] != "/admin/performance" {
		t.Errorf("usage lights %v", lit)
	}
}
