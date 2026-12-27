// Package web serves the captive portal, admin UI and payment callbacks.
package web

import (
	"bytes"
	"context"
	"crypto/subtle"
	"embed"
	"encoding/json"
	"fmt"
	"html/template"
	"log/slog"
	"net/http"
	"net/netip"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"ispbill/internal/acs"
	"ispbill/internal/authn"
	"ispbill/internal/billing"
	"ispbill/internal/config"
	"ispbill/internal/olt"
	"ispbill/internal/oui"
	"ispbill/internal/payments"
	"ispbill/internal/settings"
	"ispbill/internal/sites"
	"ispbill/internal/store"
	"ispbill/internal/term"
)

//go:embed templates/*.html
var tplFS embed.FS

//go:embed static/favicon.svg
var faviconSVG []byte

//go:embed static/logo-*.svg
var logoFS embed.FS

// Server wires HTTP handlers to the billing service.
type Server struct {
	cfg       config.Config
	st        *store.Store
	svc       *billing.Service
	providers map[string]payments.Provider
	mpesa     *payments.Mpesa // may be nil
	mgr       *sites.Manager
	log       *slog.Logger
	tpl       *template.Template
	rl        *limiter
	joinRL    *limiter // /j/ by client address
	testRL    *limiter // settings test buttons
	stkRL     *limiter // KES 1 test payments
	revealRL  *limiter // OLT login password reveals, per owner
	oltRL     *limiter // OLT permission steps (password re-entry), per owner
	toolRL    *limiter // ping, traceroute, console
	toolSem   chan struct{}
	toolRun   ToolRunner // runs ping and traceroute from this server; nil = the real programs
	findRL    *limiter   // equipment finder
	wgNet     netip.Prefix
	ops       Ops
	setm      *settings.Manager // nil = environment configuration only
	auth      *adminAuth
	authn     *authn.Service
	alertSink func(string) // tests: take security alerts instead of the outbox
	idem      *idemStore
	searchRL  *limiter     // search, by signed-in user (web and API)
	refreshRL *limiter     // /api/v1/auth/refresh by client address
	acs       *acs.Service // nil = ONU management off
	olt       *olt.Service // nil = OLT management off
	reboots   rebootGuard  // one router reboot per 10 minutes per router (api_live.go)

	term *term.Manager // live terminals of the Tools page (term.go)

	onlineMu sync.Mutex
	online   map[string]onlineEntry
}

type onlineEntry struct {
	ok bool
	at time.Time
}

// New builds the web server. au is the process's one sign-in service (main
// also seeds the owner and prunes with it); the server installs its alert hook.
func New(cfg config.Config, st *store.Store, au *authn.Service, svc *billing.Service, providers map[string]payments.Provider, mpesa *payments.Mpesa, mgr *sites.Manager, log *slog.Logger) *Server {
	s := &Server{cfg: cfg, st: st, svc: svc, providers: providers, mpesa: mpesa, mgr: mgr, log: log,
		rl: newLimiter(15, time.Minute), joinRL: newLimiter(10, time.Minute), testRL: newLimiter(5, time.Minute), stkRL: newLimiter(3, 10*time.Minute), revealRL: newLimiter(5, 10*time.Minute), oltRL: newLimiter(30, 10*time.Minute), toolRL: newLimiter(30, time.Minute), toolSem: make(chan struct{}, 2), findRL: newLimiter(5, time.Minute), online: map[string]onlineEntry{}}
	s.auth = newAdminAuth(s)
	if p, err := netip.ParsePrefix(cfg.WGSubnet); err == nil {
		s.wgNet = p.Masked()
	}
	s.initTerm()
	s.authn = au
	au.SetAlert(s.securityAlert)
	s.idem = newIdemStore()
	s.refreshRL = newLimiter(30, time.Minute)
	s.searchRL = newLimiter(searchPerMinute, time.Minute)
	funcs := template.FuncMap{
		"kes":        func(n int) string { return "KES " + groupInt(n) },
		"num":        groupInt,
		"setupState": sites.StateLabel,
		"house":      houseLabel,
		"houseno":    houseNo,
		"kindName":   kindName,
		"aptName": func(id string) string {
			var n string
			st.View(func(d *store.Data) { n = d.Apartments[id].Name })
			return n
		},
		// acctWhere: "Apartment · House N" for an account.
		"acctWhere": func(a store.Account) string {
			var n string
			st.View(func(d *store.Data) { n = d.Apartments[a.ApartmentID].Name })
			return aptHouse(n, a)
		},
		"endsSoon":     func(t time.Time) bool { return !t.IsZero() && t.Before(svc.Now().Add(72*time.Hour)) },
		"phone":        displayPhone,
		"method":       payMethodName,
		"dur":          billing.DescribeMinutes,
		"eat":          whenEAT, // one date format everywhere: "2 Dec 2026, 07:54" (24-hour, EAT)
		"eats":         whenEAT,
		"left":         func(t time.Time) string { return billing.Remaining(t, svc.Now()) },
		"pkgOf":        func(m map[string]store.Package, id string) store.Package { return m[id] },
		"acctOf":       func(m map[string]store.Account, id string) store.Account { return m[id] },
		"state":        func(a store.Account) string { return billing.AccountState(a, svc.Now()) },
		"dashHref":     dashHref,
		"f1":           func(v float64) string { return fmt.Sprintf("%.1f", v) },
		"f0":           func(v float64) string { return fmt.Sprintf("%.0f", v) },
		"f2":           func(v float64) string { return fmt.Sprintf("%.2f", v) },
		"fv":           func(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }, // a form value that saves back as it was (2.5, not f0's 2)
		"termSessions": s.termSessions,
		"termExtend":   s.termExtendText,
		"oltHeld":      s.oltHeld,
		"eatNow":       func() string { return svc.Now().In(billing.EAT).Format("2006-01-02T15:04") },
		"inc":          func(i int) int { return i + 1 },
		"day":          day,
		"stat":         func(v string) string { return strings.ReplaceAll(v, "_", " ") },
		"kesc":         func(n int) string { return "KES " + commas(n) }, // customer pages: KES 12,500
		"nb":           nbMpesa,                                          // escapes, and keeps "M-Pesa" in one piece
		"eatd":         func(t time.Time) string { return nbsp(t.In(billing.EAT).Format("2 Jan 2006")) },
		"month":        monthText,
		"label":        statusLabel,
		// money: the value is an amount in KES (it reads in gold, app.css .money)
		"money":     func(v any) bool { return strings.HasPrefix(fmt.Sprint(v), "KES ") },
		"eqStat":    func(v string) string { return strings.ReplaceAll(v, "_", " ") }, // an installed item is "installed" everywhere
		"macWarn":   func(w string) bool { return strings.HasPrefix(w, "The WAN MAC this ONU reports") },
		"identWord": identWord,
		"reg":       func(v any) string { return identNames(nil).plain(fmt.Sprint(v)) },
		"boundWord": boundWord,
		"browser":   browserName,
		"msgKind":   msgKindName,
		"tplName":   templateName,
		"phones":    phoneList,
		"identFor":  identFor, // the serial-first identity cell of an ONU (ident_view.go)
		"oltLabel":  store.OLTLabel,
		"vendorTip": oui.VendorFull,
		"deref":     func(b *bool) bool { return b != nil && *b },
		"last4":     lastFour,
		"maskCode":  maskCode,
		"pct": func(a, b float64) float64 {
			if b <= 0 {
				return 0
			}
			return 100 * a / b
		},
		"hours":  func(min float64) float64 { return min / 60 },
		"walink": func(p string) template.URL { return template.URL(billing.WhatsAppLink(p)) },
		// gps writes an apartment's point as "-1.2921,36.8219" ("" when it has none).
		"gps": func(a store.Apartment) string {
			if !a.HasGPS() {
				return ""
			}
			return store.FormatGPS(*a.Lat, *a.Lng)
		},
		"seq": func(p ...string) []string { return p },
		"dict": func(kv ...any) map[string]any {
			m := map[string]any{}
			for i := 0; i+1 < len(kv); i += 2 {
				m[fmt.Sprint(kv[i])] = kv[i+1]
			}
			return m
		},
		"bps":    fmtBps,
		"f64":    func(v int64) float64 { return float64(v) },
		"bytes":  fmtBytes,
		"sub":    func(a, b int) int { return a - b },
		"plural": plural, // "" for one, "s" otherwise
		"cond": func(c bool, a, b any) any {
			if c {
				return a
			}
			return b
		},
		"split": func(v, sep string) []string { return strings.Split(v, sep) },
		// acts builds empty-state buttons from "Label|/href" strings; an href of
		// "#modal:id" opens that dialog instead of navigating.
		"acts": func(p ...string) []heroAct {
			var out []heroAct
			for _, v := range p {
				l, h, _ := strings.Cut(v, "|")
				a := heroAct{Label: l, Href: h}
				if m, ok := strings.CutPrefix(h, "#modal:"); ok {
					a.Href, a.Modal = "", m
				}
				out = append(out, a)
			}
			return out
		},
		"lines": func(v string) string { return strings.ReplaceAll(v, ",", "\n") },
		// read-first settings cards (settings_view.go)
		"optTitle":  optTitle,
		"listText":  func(v string) string { return strings.ReplaceAll(v, ",", ", ") },
		"emptyText": emptyText,
		"radioOpts": radioOpts,
		"lowerish":  strings.ToLower,
		"static":    staticURL,
	}
	s.tpl = template.Must(template.New("").Funcs(funcs).ParseFS(tplFS, "templates/*.html"))
	return s
}

// SetSettings installs the settings manager. Call it before Handler. Without
// one the server uses its boot configuration only.
func (s *Server) SetSettings(m *settings.Manager) { s.setm = m }

// live is the configuration in force now: the boot configuration with the
// admin-edited settings laid over it. Use it for everything Settings can
// change (M-Pesa, WhatsApp, email, the admin user); s.cfg is for boot-only
// values (listen address, WireGuard, data directory).
func (s *Server) live() config.Config {
	if s.setm != nil {
		return s.setm.Effective()
	}
	return s.cfg
}

// Handler returns the full HTTP handler with middleware applied.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", s.home) // the landing page on the main site, /pay for everything else (landing.go)
	mux.HandleFunc("GET /healthz", s.healthz)
	mux.HandleFunc("GET /j/{token}", s.joinScript)
	mux.HandleFunc("GET /j/{token}/reset", s.joinReset)
	mux.HandleFunc("POST /j/{token}/report", s.joinReport)
	s.portalRoutes(mux)
	s.callbackRoutes(mux)
	s.waRoutes(mux)
	s.loginRoutes(mux)
	s.adminRoutes(mux)
	s.apiRoutes(mux)
	s.staticRoutes(mux)
	h := s.middleware(mux)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			h.ServeHTTP(w, r)
			return
		}
		nw := &notFoundWriter{ResponseWriter: w}
		h.ServeHTTP(nw, r)
		if nw.hit {
			s.notFound(w, r)
		}
	})
}

// notFoundWriter holds back the plain-text 404 that the mux (or http.NotFound) writes, so the
// themed page can answer in its place. Anything that is not a plain-text 404 passes through.
type notFoundWriter struct {
	http.ResponseWriter
	hit bool
}

func (n *notFoundWriter) WriteHeader(code int) {
	if code == http.StatusNotFound && strings.HasPrefix(n.Header().Get("Content-Type"), "text/plain") {
		n.hit = true
		return
	}
	n.ResponseWriter.WriteHeader(code)
}

func (n *notFoundWriter) Write(b []byte) (int, error) {
	if n.hit {
		return len(b), nil
	}
	return n.ResponseWriter.Write(b)
}

func (n *notFoundWriter) Flush() {
	if f, ok := n.ResponseWriter.(http.Flusher); ok && !n.hit {
		f.Flush()
	}
}

func (n *notFoundWriter) Unwrap() http.ResponseWriter { return n.ResponseWriter }

// notFound is the themed 404 for pages that do not exist. API and machine paths keep the
// plain one-line answer.
func (s *Server) notFound(w http.ResponseWriter, r *http.Request) {
	p := r.URL.Path
	if strings.HasPrefix(p, "/api/") || strings.HasPrefix(p, "/pay/cb/") || strings.HasPrefix(p, "/wa/") || strings.HasPrefix(p, "/static/") || strings.HasPrefix(p, "/brand/") || strings.HasPrefix(p, "/j/") || s.fromTunnel(r) {
		// Routers on the tunnel never see a themed page or a link to the admin.
		http.NotFound(w, r)
		return
	}
	back, label := "/pay", "Back to the payment page"
	if p == "/admin" || strings.HasPrefix(p, "/admin/") {
		back, label = "/admin", "Back to the admin"
	}
	s.notice(w, r, http.StatusNotFound, "Page not found", "There is nothing at this address. It may have moved, or the link may be old.", back, label)
}

// siteOnline reports whether a building's router answered a ping recently.
// The answer is cached for 15 seconds, so health checks never pile up pings.
func (s *Server) siteOnline(ctx context.Context, siteID string) bool {
	s.onlineMu.Lock()
	e, ok := s.online[siteID]
	s.onlineMu.Unlock()
	if ok && time.Since(e.at) < 15*time.Second {
		return e.ok
	}
	pc, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	up := s.svc.Ping(pc, siteID) == nil
	s.onlineMu.Lock()
	s.online[siteID] = onlineEntry{up, time.Now()}
	s.onlineMu.Unlock()
	return up
}

// healthz: sites_total counts the buildings, sites_online those whose router
// answered recently (cached for 15 s). router_ok is true when every building
// that should be running is online (and trivially true with no buildings), so
// a single legacy router behaves as before.
func (s *Server) healthz(w http.ResponseWriter, r *http.Request) {
	var all, runnable []string
	s.st.View(func(d *store.Data) {
		for _, st := range d.SiteList() {
			all = append(all, st.ID)
			if st.Runnable() {
				runnable = append(runnable, st.ID)
			}
		}
	})
	var wg sync.WaitGroup
	var mu sync.Mutex
	online := 0
	for _, id := range runnable {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if s.siteOnline(r.Context(), id) {
				mu.Lock()
				online++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{
		"ok": true, "router_ok": online == len(runnable), "sites_total": len(all), "sites_online": online,
		"test_mode": s.cfg.TestMode, "mpesa_enabled": s.live().MpesaEnabled(),
		"db": s.st.Kind(), "db_ok": s.st.Healthy() == nil,
	})
}

// render executes a template into a buffer first so errors never produce half pages.
func (s *Server) render(w http.ResponseWriter, name string, data any) {
	var buf bytes.Buffer
	if err := s.tpl.ExecuteTemplate(&buf, name, data); err != nil {
		s.log.Error("template", "name", name, "err", err)
		http.Error(w, "internal error", 500)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write(buf.Bytes())
}

func safeEq(a, b string) bool { return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1 }

// packageGroups splits the plans on sale (store.Data.SellablePackages) into
// short-term passes and monthly plans, each cheapest first.
type packageGroup struct {
	Title    string
	Packages []store.Package
}

func packageGroups(all []store.Package) []packageGroup {
	var short, monthly []store.Package
	for _, p := range all {
		if p.DurationMin >= 43200 {
			monthly = append(monthly, p)
		} else {
			short = append(short, p)
		}
	}
	byPrice := func(x []store.Package) {
		sort.SliceStable(x, func(i, j int) bool { return x[i].PriceKES < x[j].PriceKES })
	}
	byPrice(short)
	byPrice(monthly)
	var out []packageGroup
	if len(short) > 0 {
		out = append(out, packageGroup{"Quick passes", short})
	}
	if len(monthly) > 0 {
		out = append(out, packageGroup{"Monthly plans", monthly})
	}
	return out
}

func jsonMarshal(v any) ([]byte, error) { return json.Marshal(v) }

// Auth is the sign-in service (users, sessions, devices): the one main passes
// to New. Only the tests read it through this.
func (s *Server) Auth() *authn.Service { return s.authn }
