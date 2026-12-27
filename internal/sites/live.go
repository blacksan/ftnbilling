package sites

import (
	"context"
	"errors"
	"fmt"
	"ispbill/internal/objname"
	"math"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"ispbill/internal/billing"
	"ispbill/internal/oui"
	"ispbill/internal/routeros"
	"ispbill/internal/store"
)

// Live router data (docs/release-plan-routers.md D13, section 3 "W9 notes").
//
// The app and the web UI see a router only through three named views (live,
// interfaces, clients). Each view reads a FIXED list of RouterOS paths (see
// LiveReadPaths), keeps a few named fields of each row in a typed struct and
// throws the row away: no client-supplied path, no raw row and no secret ever
// leaves this file. Answers are cached 5 s per router and view, concurrent
// callers share one read (single flight), a read is cut at 3 s, and when the
// router cannot be read the last good answer is served for up to 60 s marked
// reachable:false.

// LiveReadPaths is every RouterOS path the live views read, nothing else.
// A test fails when a view reads a path that is not listed (and the other way).
var LiveReadPaths = []string{
	"/system/resource",
	"/system/health",
	"/system/routerboard",
	"/interface",
	"/ip/address",
	"/ip/dhcp-server/lease",
	"/ip/arp",
	"/interface/bridge/host",
	"/queue/simple",
}

// liveTimeout cuts one read of a router when the configuration gives none (a
// variable so a test can shorten it; production uses Config.RouterReadTimeout).
var liveTimeout = 8 * time.Second

func (m *Manager) liveReadTimeout() time.Duration {
	if liveTimeout != defaultLiveTimeout {
		return liveTimeout // a test shortened it
	}
	if m.cfg.RouterReadTimeout > 0 {
		return m.cfg.RouterReadTimeout
	}
	return liveTimeout
}

const defaultLiveTimeout = 8 * time.Second

const (
	liveTTL = 10 * time.Second

	liveStaleMax = 120 * time.Second
	liveMaxRows  = 5000
	liveSeries   = 36 // five-minute buckets of the throughput series (3 hours)

	// ClientOnlineWindow is how recent a sign of life must be for a flat to be online.
	ClientOnlineWindow = 3 * time.Minute
)

// ---- types (the API shapes, docs/api-v1.md addendum L) ------------------------------------------------

// LiveSystem is the router's identity and load.
type LiveSystem struct {
	Board      string   `json:"board"`
	Model      string   `json:"model"`
	Serial     string   `json:"serial"`
	Version    string   `json:"version"`
	Arch       string   `json:"arch"`
	CPUCount   int      `json:"cpu_count"`
	CPULoadPct int      `json:"cpu_load_pct"`
	MemUsed    int64    `json:"mem_used_bytes"`
	MemTotal   int64    `json:"mem_total_bytes"`
	DiskFree   int64    `json:"disk_free_bytes"`
	UptimeS    int64    `json:"uptime_s"`
	TempC      *float64 `json:"temp_c"`
}

// LiveWAN is the uplink.
type LiveWAN struct {
	Interface string   `json:"interface"`
	Running   bool     `json:"running"`
	DownBps   *int64   `json:"down_bps"`
	UpBps     *int64   `json:"up_bps"`
	CapMbps   float64  `json:"cap_mbps"`
	UtilPct   *float64 `json:"util_pct"`
}

// LiveTunnel is the WireGuard tunnel to the server (filled by the web layer).
type LiveTunnel struct {
	HandshakeAgeS *int64   `json:"handshake_age_s"`
	RTTMs         *float64 `json:"rtt_ms"`
	LossPct       *float64 `json:"loss_pct"`
}

// LiveThroughput is the WAN rate of the last three hours at 5-minute steps;
// a missing bucket is null.
type LiveThroughput struct {
	StepS   int      `json:"step_s"`
	T       []string `json:"t"`
	DownBps []*int64 `json:"down_bps"`
	UpBps   []*int64 `json:"up_bps"`
}

// LiveFlats counts the router's flats.
type LiveFlats struct {
	Total      int `json:"total"`
	Online     int `json:"online"`
	Active     int `json:"active"`
	Expired    int `json:"expired"`
	Suspended  int `json:"suspended"`
	Expiring7d int `json:"expiring_7d"`
}

// LiveEquipment counts the router's OLTs and ONTs in the inventory.
type LiveEquipment struct {
	OLT int `json:"olt"`
	ONT int `json:"ont"`
}

// LiveRevenue is KES taken, EAT calendar day and month.
type LiveRevenue struct {
	TodayKES int `json:"today_kes"`
	MonthKES int `json:"month_kes"`
}

// LiveProvision is the reconciler's state.
type LiveProvision struct {
	InSync     bool   `json:"in_sync"`
	Drift      int    `json:"drift"`
	PendingOps int    `json:"pending_ops"`
	LastError  string `json:"last_error"`
}

// RouterLive is the answer of GET /routers/{id}/live. Manager.LiveRouter fills
// RouterID, GeneratedAt, Reachable, System, WAN (rates from the collector) and
// Throughput; the web layer fills the rest from the store and the fleet.
type RouterLive struct {
	RouterID           string         `json:"router_id"`
	GeneratedAt        time.Time      `json:"generated_at"`
	Reachable          bool           `json:"reachable"`
	System             LiveSystem     `json:"system"`
	WAN                LiveWAN        `json:"wan"`
	Tunnel             LiveTunnel     `json:"tunnel"`
	Throughput         LiveThroughput `json:"throughput"`
	Flats              LiveFlats      `json:"flats"`
	UnregisteredOnline int            `json:"unregistered_online"`
	ONTsBound          int            `json:"onts_bound"`
	Equipment          LiveEquipment  `json:"equipment"`
	Revenue            LiveRevenue    `json:"revenue"`
	OpenAlerts         int            `json:"open_alerts"`
	Provision          LiveProvision  `json:"provision"`
	SetupState         string         `json:"setup_state"`
}

// Interface is one router interface.
type Interface struct {
	Name       string   `json:"name"`
	Type       string   `json:"type"`
	Running    bool     `json:"running"`
	Disabled   bool     `json:"disabled"`
	Comment    string   `json:"comment"`
	MAC        string   `json:"mac"`
	MTU        int      `json:"mtu"`
	Role       string   `json:"role"` // wan | olt | customer | tunnel | bench | other
	RxBps      *int64   `json:"rx_bps"`
	TxBps      *int64   `json:"tx_bps"`
	RxBytes    uint64   `json:"rx_bytes"`
	TxBytes    uint64   `json:"tx_bytes"`
	Addresses  []string `json:"addresses"`
	LastLinkUp *string  `json:"last_link_up"` // the router's own clock text, as is
}

// Interface roles.
const (
	RoleWAN      = "wan"
	RoleOLT      = "olt"
	RoleCustomer = "customer"
	RoleTunnel   = "tunnel"
	RoleBench    = "bench"
	RoleOther    = "other"
)

// InterfacesView is the answer of the interfaces view.
type InterfacesView struct {
	Items       []Interface
	GeneratedAt time.Time
	Reachable   bool
}

// LiveLease is the kept part of one /ip/dhcp-server/lease row.
type LiveLease struct {
	IP, MAC, Host, Status, Server string
	LastSeenS                     int64 // seconds since the router saw it; -1 unknown
	Dynamic                       bool
	// CircuitID / RemoteID are the DHCP Option 82 the OLT stamped on this
	// lease's request, lower-cased hex (e.g. "000000000111"), "" when absent.
	// Taken from the lease's live "active-agent-circuit-id" (the plain
	// "agent-circuit-id" is the static/match field and stays blank for the
	// dynamic leases the OLT tags). This is the physical-ONU identity anchor;
	// see the Option 82 design doc. Observe-only for now — not yet used for auth.
	CircuitID, RemoteID string
}

// LiveARP is the kept part of one /ip/arp row.
type LiveARP struct {
	IP, MAC, Interface string
	Complete, Dynamic  bool
}

// LiveHost is the kept part of one /interface/bridge/host row.
type LiveHost struct {
	MAC, Port, Bridge string
	Local             bool
}

// LiveQueue is the kept part of one /queue/simple row.
type LiveQueue struct {
	Name, Target string
	Code         string // the flat's code when it is one of ours
	LimitDown    int64  // bit/s, 0 = none
	LimitUp      int64
}

// LiveTables is the clients view's raw material: four small typed tables.
type LiveTables struct {
	Leases      []LiveLease
	ARP         []LiveARP
	Hosts       []LiveHost
	Queues      []LiveQueue
	GeneratedAt time.Time
	Reachable   bool
}

// ---- cache ---------------------------------------------------------------------------------------------

type liveState struct {
	mu   sync.Mutex
	ent  map[string]*liveEntry
	prev map[string]map[string]ifSample // site -> interface -> last counters
}

type ifSample struct {
	rx, tx uint64
	at     time.Time
}

type liveEntry struct {
	val    any
	at     time.Time
	flight *liveFlight
}

type liveFlight struct {
	done chan struct{}
	err  error
}

const (
	viewLive       = "live"
	viewInterfaces = "interfaces"
	viewClients    = "clients"
)

// liveGet returns the cached value of (site, view), or reads it. reachable is
// false when the value is a stale one served after a failed read; err is set
// only when there is nothing (fresh or stale) to give.
func (m *Manager) liveGet(ctx context.Context, siteID, view string, fetch func(context.Context) (any, error)) (val any, reachable bool, err error) {
	return m.liveGetTTL(ctx, siteID, view, liveTTL, fetch)
}

// liveGetTTL is liveGet with its own freshness window.
func (m *Manager) liveGetTTL(ctx context.Context, siteID, view string, ttl time.Duration, fetch func(context.Context) (any, error)) (val any, reachable bool, err error) {
	key := siteID + "|" + view
	for {
		now := m.now()
		m.live.mu.Lock()
		if m.live.ent == nil {
			m.live.ent = map[string]*liveEntry{}
		}
		e := m.live.ent[key]
		if e == nil {
			e = &liveEntry{}
			m.live.ent[key] = e
		}
		if e.val != nil && e.flight == nil && now.Sub(e.at) < ttl && !now.Before(e.at) {
			v := e.val
			m.live.mu.Unlock()
			return v, true, nil
		}
		if f := e.flight; f != nil { // somebody is reading: wait for it
			m.live.mu.Unlock()
			select {
			case <-f.done:
			case <-ctx.Done():
				return nil, false, ctx.Err()
			}
			m.live.mu.Lock()
			v, at := e.val, e.at
			m.live.mu.Unlock()
			if f.err == nil && v != nil {
				return v, true, nil
			}
			return m.staleOr(v, at, f.err)
		}
		f := &liveFlight{done: make(chan struct{})}
		e.flight = f
		m.live.mu.Unlock()

		// The read outlives the caller that started it (others wait on it) but not longer than the read timeout.
		rctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), m.liveReadTimeout())
		v, ferr := fetch(rctx)
		cancel()

		m.live.mu.Lock()
		if ferr == nil {
			e.val, e.at = v, m.now()
		}
		f.err = ferr
		e.flight = nil
		old, oldAt := e.val, e.at
		m.live.mu.Unlock()
		close(f.done)
		if ferr == nil {
			return v, true, nil
		}
		return m.staleOr(old, oldAt, ferr)
	}
}

// staleOr gives the last good value when it is at most a minute old.
func (m *Manager) staleOr(v any, at time.Time, err error) (any, bool, error) {
	if v != nil && m.now().Sub(at) <= liveStaleMax {
		return v, false, nil
	}
	if err == nil {
		err = errors.New("no answer from the router")
	}
	return nil, false, err
}

func (m *Manager) liveSite(siteID string) (store.Site, error) {
	var site store.Site
	var ok bool
	m.st.View(func(d *store.Data) { site, ok = d.Sites[siteID] })
	if !ok || site.Removed {
		return store.Site{}, billing.ErrNoSite
	}
	return m.Effective(site), nil
}

// ---- reading -------------------------------------------------------------------------------------------

type liveReader struct {
	rt   routeros.Client
	insp routeros.Inspector
}

func newLiveReader(rt routeros.Client) (*liveReader, error) {
	insp, ok := rt.(routeros.Inspector)
	if !ok {
		return nil, routeros.ErrNoInspector
	}
	return &liveReader{rt: rt, insp: insp}, nil
}

func (r *liveReader) one(ctx context.Context, path string) (routeros.Row, error) {
	return r.insp.One(ctx, path)
}

func (r *liveReader) rows(ctx context.Context, path string) ([]routeros.Row, error) {
	rows, err := r.rt.Rows(ctx, path, nil)
	if err != nil {
		return nil, err
	}
	if len(rows) > liveMaxRows {
		rows = rows[:liveMaxRows]
	}
	return rows, nil
}

func atoi(s string) int64 { n, _ := strconv.ParseInt(strings.TrimSpace(s), 10, 64); return n }
func atou(s string) uint64 {
	n, _ := strconv.ParseUint(strings.TrimSpace(s), 10, 64)
	return n
}
func isYes(s string) bool { return s == "true" || s == "yes" }

func int64p(v int64) *int64 { return &v }

// ---- the live view -------------------------------------------------------------------------------------

// LiveRouter reads the router-side half of RouterLive. billing.ErrNoSite for an
// unknown router; any other trouble gives Reachable=false (with the last good
// reading while it is at most 60 s old).
func (m *Manager) LiveRouter(ctx context.Context, siteID string) (RouterLive, error) {
	site, err := m.liveSite(siteID)
	if err != nil {
		return RouterLive{}, err
	}
	rt := m.Router(siteID)
	v, reach, err := m.liveGet(ctx, siteID, viewLive, func(c context.Context) (any, error) {
		return m.readLive(c, site, rt)
	})
	out := RouterLive{RouterID: siteID, GeneratedAt: m.now().UTC()}
	if lv, ok := v.(RouterLive); ok && err == nil {
		out = lv
		out.Reachable = reach
	}
	out.WAN.Interface = site.WANInterface
	out.WAN.CapMbps = site.WANCapMbps
	m.liveCollector(&out, site)
	out.Tunnel = LiveTunnel{}
	return out, nil
}

// liveCollector adds what the metrics collector knows: the WAN's rate now and
// the throughput series. It is always read fresh (it is in memory).
func (m *Manager) liveCollector(out *RouterLive, site store.Site) {
	now := m.now()
	out.Throughput = LiveThroughput{StepS: 300, T: []string{}, DownBps: []*int64{}, UpBps: []*int64{}}
	out.WAN.DownBps, out.WAN.UpBps, out.WAN.UtilPct = nil, nil, nil
	col := m.Collector(site.ID)
	if col == nil {
		return
	}
	if lp, ok := col.Snapshot().Ports[site.WANInterface]; ok && now.Sub(lp.At) < 5*time.Minute {
		out.WAN.DownBps, out.WAN.UpBps = int64p(int64(lp.RxBps)), int64p(int64(lp.TxBps))
		if site.WANCapMbps > 0 {
			u := math.Round(math.Max(lp.RxBps, lp.TxBps)/(site.WANCapMbps*1e6)*1000) / 10
			out.WAN.UtilPct = &u
		}
	}
	ts, down, up := col.RecentWAN(now, liveSeries)
	for i, t := range ts {
		out.Throughput.T = append(out.Throughput.T, t.UTC().Format(time.RFC3339))
		out.Throughput.DownBps = append(out.Throughput.DownBps, down[i])
		out.Throughput.UpBps = append(out.Throughput.UpBps, up[i])
	}
}

func (m *Manager) readLive(ctx context.Context, site store.Site, rt routeros.Client) (any, error) {
	rd, err := newLiveReader(rt)
	if err != nil {
		return nil, err
	}
	var (
		res, rb     routeros.Row
		health, ifs []routeros.Row
		resErr      error
		wg          sync.WaitGroup
	)
	wg.Add(4)
	go func() { defer wg.Done(); res, resErr = rd.one(ctx, "/system/resource") }()
	go func() { defer wg.Done(); rb, _ = rd.one(ctx, "/system/routerboard") }()
	go func() {
		defer wg.Done()
		health, _ = rd.rows(ctx, "/system/health")
	}()
	go func() { defer wg.Done(); ifs, _ = rd.rows(ctx, "/interface") }()
	wg.Wait()
	if resErr != nil {
		return nil, resErr
	}
	lv := RouterLive{RouterID: site.ID, GeneratedAt: m.now().UTC()}
	sys := &lv.System
	sys.Board, sys.Version, sys.Arch = res["board-name"], res["version"], res["architecture-name"]
	sys.CPUCount, sys.CPULoadPct = int(atoi(res["cpu-count"])), int(atoi(res["cpu-load"]))
	sys.MemTotal = atoi(res["total-memory"])
	if free := atoi(res["free-memory"]); sys.MemTotal > 0 && free <= sys.MemTotal {
		sys.MemUsed = sys.MemTotal - free
	}
	sys.DiskFree = atoi(res["free-hdd-space"])
	sys.UptimeS = int64(routeros.ParseRouterDuration(res["uptime"]).Seconds())
	sys.Model, sys.Serial = rb["model"], rb["serial-number"]
	if sys.Model == "" {
		sys.Model = sys.Board
	}
	sys.TempC = healthTemp(health)
	for _, r := range ifs {
		if r["name"] == site.WANInterface {
			lv.WAN.Running = isYes(r["running"])
		}
	}
	return lv, nil
}

// healthTemp reads the board temperature from /system/health, which RouterOS 7
// answers as name/value rows (older builds as one row with the names as keys).
func healthTemp(rows []routeros.Row) *float64 {
	vals := map[string]string{}
	for _, r := range rows {
		if n := r["name"]; n != "" {
			vals[n] = r["value"]
			continue
		}
		for _, k := range []string{"temperature", "cpu-temperature"} {
			if v, ok := r[k]; ok {
				vals[k] = v
			}
		}
	}
	for _, k := range []string{"temperature", "cpu-temperature"} {
		if v, ok := vals[k]; ok {
			if f, err := strconv.ParseFloat(strings.TrimSpace(v), 64); err == nil {
				return &f
			}
		}
	}
	return nil
}

// ---- the interfaces view -------------------------------------------------------------------------------

// LiveInterfaces reads the router's interfaces with their rates. A rate is the
// byte-counter delta between this read and the previous one, so the first read
// (and a read after a counter reset) has null rates.
func (m *Manager) LiveInterfaces(ctx context.Context, siteID string) (InterfacesView, error) {
	site, err := m.liveSite(siteID)
	if err != nil {
		return InterfacesView{}, err
	}
	rt := m.Router(siteID)
	v, reach, err := m.liveGet(ctx, siteID, viewInterfaces, func(c context.Context) (any, error) {
		return m.readInterfaces(c, site, rt)
	})
	if iv, ok := v.(InterfacesView); ok && err == nil {
		iv.Reachable = reach
		return iv, nil
	}
	return InterfacesView{Items: []Interface{}, GeneratedAt: m.now().UTC()}, nil
}

func (m *Manager) readInterfaces(ctx context.Context, site store.Site, rt routeros.Client) (any, error) {
	rd, err := newLiveReader(rt)
	if err != nil {
		return nil, err
	}
	var addrs []routeros.Row
	var wg sync.WaitGroup
	wg.Add(1)
	go func() { defer wg.Done(); addrs, _ = rd.rows(ctx, "/ip/address") }()
	rows, err := rd.rows(ctx, "/interface")
	wg.Wait()
	if err != nil {
		return nil, err
	}
	now := m.now()

	byIface := map[string][]string{}
	customer := ""
	gw := ""
	if pl, err := PlanSubnet(site.CustomerSubnet); err == nil {
		gw = pl.GatewayIP
	}
	for _, a := range addrs {
		if isYes(a["disabled"]) || a["interface"] == "" {
			continue
		}
		byIface[a["interface"]] = append(byIface[a["interface"]], a["address"])
		if gw != "" && a["address"] == gw {
			customer = a["interface"]
		}
	}
	if customer == "" {
		customer = CustomerBridge
	}

	m.live.mu.Lock()
	if m.live.prev == nil {
		m.live.prev = map[string]map[string]ifSample{}
	}
	prev := m.live.prev[site.ID]
	cur := make(map[string]ifSample, len(rows))
	m.live.mu.Unlock()

	items := make([]Interface, 0, len(rows))
	for _, r := range rows {
		name := r["name"]
		if name == "" {
			continue
		}
		it := Interface{Name: name, Type: r["type"], Running: isYes(r["running"]), Disabled: isYes(r["disabled"]), Comment: r["comment"],
			MAC: r["mac-address"], MTU: int(atoi(firstNonEmpty(r["actual-mtu"], r["mtu"]))), RxBytes: atou(r["rx-byte"]), TxBytes: atou(r["tx-byte"]),
			Addresses: append([]string{}, byIface[name]...)}
		if v := strings.TrimSpace(r["last-link-up-time"]); v != "" {
			it.LastLinkUp = &v
		}
		it.Role = ifaceRole(site, it, customer)
		cur[name] = ifSample{rx: it.RxBytes, tx: it.TxBytes, at: now}
		if p, ok := prev[name]; ok {
			if dt := now.Sub(p.at).Seconds(); dt > 0 && it.RxBytes >= p.rx && it.TxBytes >= p.tx {
				it.RxBps = int64p(int64(float64(it.RxBytes-p.rx) * 8 / dt))
				it.TxBps = int64p(int64(float64(it.TxBytes-p.tx) * 8 / dt))
			}
		}
		items = append(items, it)
	}
	m.live.mu.Lock()
	m.live.prev[site.ID] = cur
	m.live.mu.Unlock()
	return InterfacesView{Items: items, GeneratedAt: now.UTC()}, nil
}

func firstNonEmpty(v ...string) string {
	for _, s := range v {
		if strings.TrimSpace(s) != "" {
			return s
		}
	}
	return ""
}

func ifaceRole(site store.Site, it Interface, customer string) string {
	switch {
	case it.Type == "wg" || it.Type == "wireguard" || it.Name == WGInterface:
		return RoleTunnel
	case it.Name == site.WANInterface:
		return RoleWAN
	case it.Name == site.OLTInterface:
		return RoleOLT
	case containsStr(SplitPorts(site.CustomerPorts), it.Name):
		return RoleBench
	case it.Name == customer:
		return RoleCustomer
	}
	return RoleOther
}

// ---- the clients view (router side) --------------------------------------------------------------------

// LiveClientTables reads the leases, ARP, bridge hosts and queues of a router.
func (m *Manager) LiveClientTables(ctx context.Context, siteID string) (LiveTables, error) {
	if _, err := m.liveSite(siteID); err != nil {
		return LiveTables{}, err
	}
	rt := m.Router(siteID)
	v, reach, err := m.liveGet(ctx, siteID, viewClients, func(c context.Context) (any, error) {
		return m.readTables(c, rt)
	})
	if t, ok := v.(LiveTables); ok && err == nil {
		t.Reachable = reach
		return t, nil
	}
	return LiveTables{GeneratedAt: m.now().UTC()}, nil
}

func (m *Manager) readTables(ctx context.Context, rt routeros.Client) (any, error) {
	rd, err := newLiveReader(rt)
	if err != nil {
		return nil, err
	}
	paths := []string{"/ip/dhcp-server/lease", "/ip/arp", "/interface/bridge/host", "/queue/simple"}
	rows := make([][]routeros.Row, len(paths))
	errs := make([]error, len(paths))
	var wg sync.WaitGroup
	for i, p := range paths {
		wg.Add(1)
		go func() { defer wg.Done(); rows[i], errs[i] = rd.rows(ctx, p) }()
	}
	wg.Wait()
	failed := 0
	var first error
	for _, e := range errs {
		if e != nil {
			failed++
			if first == nil {
				first = e
			}
		}
	}
	if failed == len(paths) {
		return nil, first
	}
	t := LiveTables{GeneratedAt: m.now().UTC()}
	for _, r := range rows[0] {
		mac, _ := store.CanonMAC(r["mac-address"])
		l := LiveLease{IP: r["address"], MAC: mac, Host: cleanHost(r["host-name"]), Status: r["status"], Server: r["server"],
			Dynamic: isYes(r["dynamic"]), LastSeenS: -1}
		if v := r["last-seen"]; v != "" {
			l.LastSeenS = int64(routeros.ParseRouterDuration(v).Seconds())
		}
		// Option 82: prefer the live "active-" field (the OLT-stamped value on a
		// dynamic lease); fall back to the static field for any static leases.
		l.CircuitID = normOpt82(firstNonEmpty(r["active-agent-circuit-id"], r["agent-circuit-id"]))
		l.RemoteID = normOpt82(firstNonEmpty(r["active-agent-remote-id"], r["agent-remote-id"]))
		t.Leases = append(t.Leases, l)
	}
	for _, r := range rows[1] {
		mac, _ := store.CanonMAC(r["mac-address"])
		t.ARP = append(t.ARP, LiveARP{IP: r["address"], MAC: mac, Interface: r["interface"], Complete: isYes(r["complete"]), Dynamic: isYes(r["dynamic"])})
	}
	for _, r := range rows[2] {
		mac, _ := store.CanonMAC(r["mac-address"])
		t.Hosts = append(t.Hosts, LiveHost{MAC: mac, Port: r["on-interface"], Bridge: r["bridge"], Local: isYes(r["local"])})
	}
	for _, r := range rows[3] {
		q := LiveQueue{Name: r["name"], Target: r["target"]}
		q.LimitUp, q.LimitDown = splitPair(r["max-limit"])
		if c := strings.TrimPrefix(r["name"], objname.Name); c != r["name"] && c != "" {
			q.Code = c
		}
		t.Queues = append(t.Queues, q)
	}
	return t, nil
}

func splitPair(s string) (int64, int64) {
	a, b, _ := strings.Cut(s, "/")
	return atoi(a), atoi(b)
}

// cleanHost keeps a DHCP host name printable and short.
func cleanHost(s string) string {
	s = strings.Map(func(r rune) rune {
		if r < 32 || r == 127 {
			return -1
		}
		return r
	}, strings.TrimSpace(s))
	if r := []rune(s); len(r) > 63 {
		s = string(r[:63])
	}
	return s
}

// ---- clients: the merge --------------------------------------------------------------------------------

// Client is one row of the clients view: a flat (an account) or a device that
// has no account.
type Client struct {
	Kind      string `json:"kind"` // flat | unregistered
	AccountID string `json:"account_id"`
	Code      string `json:"code"`
	Flat      string `json:"flat"`
	Tenant    string `json:"tenant"`
	State     string `json:"state"`
	MAC       string `json:"mac"`
	CircuitID string `json:"circuit_id,omitempty"` // DHCP Option 82 circuit-id the OLT stamped on this flat's lease (physical-ONU anchor); observe-only for now
	Vendor    string `json:"vendor"`
	// HostName is the device's DHCP host-name, shown only when it is NOT an ONU's own label-bearing name (that one is
	// never surfaced: an ONU is identified by Serial).
	HostName string `json:"host_name"`
	// Serial is the ONU's TR-069 serial (the primary identifier); Identifier is what the row shows for the ONU: the serial,
	// else its label MAC while it is AwaitingTR069 (it has not informed yet). TR069State: known | awaiting | ambiguous | "".
	Serial            string  `json:"serial,omitempty"`
	Identifier        string  `json:"identifier,omitempty"`
	LabelMAC          string  `json:"label_mac,omitempty"`
	TR069State        string  `json:"tr069_state,omitempty"`
	AwaitingTR069     bool    `json:"awaiting_tr069,omitempty"`
	IP                string  `json:"ip"`
	Online            bool    `json:"online"`
	LeaseStatus       string  `json:"lease_status"` // bound | waiting | none
	LastSeen          *string `json:"last_seen"`
	Port              string  `json:"port"`
	QueueLimit        string  `json:"queue_limit"` // "<down>/<up>", like 20M/20M; "" = no queue
	DownBps           int64   `json:"down_bps"`
	UpBps             int64   `json:"up_bps"`
	UsageTodayBytes   uint64  `json:"usage_today_bytes"`
	UsageMonthBytes   uint64  `json:"usage_month_bytes"`
	SuspendedOnRouter bool    `json:"suspended_on_router"`
	InSync            bool    `json:"in_sync"`
	// GroupMACs / GroupIPs are the other leases of the same ONU (its service, mgmt and any
	// later per-VLAN MACs, found by the label MAC they share in their host-name). The primary
	// internet lease is the one in IP and is not repeated here.
	GroupMACs []string `json:"group_macs,omitempty"`
	GroupIPs  []string `json:"group_ips,omitempty"`
	// MACSet is every MAC this flat's ONU presents (sorted, canonical): any lease on one of them belongs to this
	// flat. EquipmentID (set on a flat) is the serial-linked register item the set is keyed by.
	MACSet []string `json:"mac_set,omitempty"`
	// Equipment is the register label of an unregistered device that is an ONU ("ONU <model> · <serial>"),
	// EquipmentID its item; NotCreatable: that ONU is not in stock, so Create customer is not offered.
	Equipment    string `json:"equipment,omitempty"`
	EquipmentID  string `json:"equipment_id,omitempty"`
	NotCreatable bool   `json:"not_creatable,omitempty"`
	onu          bool   // the row looks like an ONU (unregistered rows only; drives the "awaiting TR-069" reading)
}

// ClientCounts are the totals of the whole list, before q/kind/online filters.
type ClientCounts struct {
	Flats        int `json:"flats"`
	Online       int `json:"online"`
	Unregistered int `json:"unregistered"`
}

// ClientAccount is what the merge needs to know about an account.
type ClientAccount struct {
	ID, Code, Flat, Tenant, State, MAC, IP string
	// Serial is the ONU's TR-069 serial when the account's ONU is known ("" otherwise).
	Serial string
	// EquipmentID is the register item linked to the account's ONU by serial, and AnchorMACs the MACs that
	// item records (its label/WAN MAC and the ONU's reported WAN MACs). Both are optional extra anchors for the
	// MACSet; they come from the serial link, never from a MAC.
	EquipmentID               string
	AnchorMACs                []string
	LeaseStatus               string
	LastSeen                  time.Time
	SuspendedOnRouter, InSync bool
	UsageToday, UsageMonth    uint64
	LiveDown, LiveUp          float64 // bit/s from the collector
	LiveAt                    time.Time
}

// ClientDevice is a device that has no account (billing.UnregDevice, trimmed).
type ClientDevice struct {
	MAC, IP, HostName, Vendor string
	Online                    bool
	LastSeen                  time.Time
}

// ClientInput is everything MergeClients needs.
type ClientInput struct {
	Now      time.Time
	Accounts []ClientAccount
	Devices  []ClientDevice
	// Dismissed are the MACs the operator dismissed on this router: a bound lease of one of them is not listed
	// as a new device (it comes back only when the device opens the portal again, which clears the dismissal).
	Dismissed []string
	Tables    LiveTables
	// Classify, when set, classes a device MAC (billing.Service.ClassifyMAC). Network equipment (an OLT, a router
	// interface) is not a customer or a new device and is left out; an ONU of the register is listed with its label,
	// and without Create customer when it is not in stock. Account rows are never classed: an account's MAC is the
	// WAN MAC of the ONU installed for it, and that is the house.
	Classify func(mac string) billing.DeviceClass
	// SerialOf, when set, finds the TR-069 serial of an ONU from its register item (may be ""), the MACs it presents and
	// its label MAC (may be ""): state is known | awaiting | ambiguous | "" (not an ONU). It never guesses between candidates.
	SerialOf func(equipmentID string, macs []string, label string) (serial, state string)
}

// MergeClients joins accounts, unregistered devices and the router's tables.
// Flats come first (by flat label), then devices (online first).
func MergeClients(in ClientInput) []Client {
	leaseByMAC := map[string]LiveLease{}
	leaseByIP := map[string]LiveLease{}
	// groups groups leases by the label MAC in their ONU host-name (see macset.go):
	// one ONU presents several MACs and a lease that appears later under the same host-name joins
	// its group with no code change.
	groups := groupLeases(in.Tables.Leases)
	for _, l := range in.Tables.Leases {
		if l.MAC != "" {
			// a bound row wins over a waiting one for the same MAC
			if old, ok := leaseByMAC[l.MAC]; !ok || (old.Status != "bound" && l.Status == "bound") {
				leaseByMAC[l.MAC] = l
			}
		}
		if l.IP != "" {
			leaseByIP[l.IP] = l
		}
	}
	hostByMAC := map[string]LiveHost{}
	for _, h := range in.Tables.Hosts {
		if h.MAC != "" && !h.Local {
			hostByMAC[h.MAC] = h
		}
	}
	arpOn := map[string]bool{}
	for _, a := range in.Tables.ARP {
		if a.MAC != "" && a.Dynamic && a.Complete {
			arpOn[a.MAC] = true
		}
	}
	queueByCode := map[string]LiveQueue{}
	for _, q := range in.Tables.Queues {
		if q.Code != "" {
			queueByCode[q.Code] = q
		}
	}
	seen := func(t time.Time) bool {
		return !t.IsZero() && in.Now.Sub(t) <= ClientOnlineWindow && !t.After(in.Now.Add(time.Minute))
	}
	macs := map[string]bool{}

	out := make([]Client, 0, len(in.Accounts)+len(in.Devices))
	for _, a := range in.Accounts {
		mac, _ := store.CanonMAC(a.MAC)
		if mac != "" {
			macs[mac] = true
		}
		c := Client{Kind: "flat", AccountID: a.ID, Code: a.Code, Flat: a.Flat, Tenant: a.Tenant, State: a.State, MAC: mac,
			Vendor: oui.Vendor(mac), IP: a.IP, LeaseStatus: a.LeaseStatus, SuspendedOnRouter: a.SuspendedOnRouter, InSync: a.InSync,
			UsageTodayBytes: a.UsageToday, UsageMonthBytes: a.UsageMonth}
		if c.LeaseStatus == "" {
			c.LeaseStatus = "none"
		}
		l, hasLease := leaseByMAC[mac]
		// The ONU's MACSet: the group of leases (sharing one label MAC in their host-name) that any MAC
		// the account is anchored by resolves to. The anchors are the account's own MAC plus the MACs
		// of the equipment linked to its ONU by serial (a.AnchorMACs). The set only answers "which
		// subscriber owns this lease"; it never decides which ONU (serial) the account has. An exact
		// lease that carries no ONU label host-name stays a plain exact-MAC match.
		anchors := anchorMACs(mac, a.AnchorMACs)
		var group []LiveLease
		// Precedence: the serial link is authoritative. An account whose ONU is linked by serial owns exactly
		// the host-name group(s) that linked equipment presents; its own (possibly stale or typed) MAC does not
		// pull in another group, and an exact-MAC lease with no label host-name does not hide the linked
		// group. The MAC/host-name heuristic below is only the fallback when there is no serial link, or when the
		// linked equipment presents no lease group yet.
		serialWins := false
		if serialAnchors := anchorMACs("", a.AnchorMACs); a.EquipmentID != "" || len(serialAnchors) > 0 {
			if g := groups.of(serialAnchors); len(g) > 0 {
				group, anchors, serialWins = g, serialAnchors, true
			}
		}
		if !serialWins && !(mac != "" && hasLease && hostNameMAC(l.Host) == "") {
			group = groups.of(anchors)
		}
		var groupMACs map[string]bool
		if len(group) > 0 {
			best := group[0]
			for _, gl := range group[1:] {
				if hostLeaseRank(gl) > hostLeaseRank(best) {
					best = gl
				}
			}
			l, hasLease = best, true
			groupMACs = map[string]bool{}
			for _, gl := range group {
				if gl.MAC != "" {
					groupMACs[gl.MAC] = true
				}
			}
			c.GroupMACs, c.GroupIPs = groupLists(group, l)
		}
		set := NewMACSet(a.EquipmentID, anchors, group)
		for _, m := range set.MACs {
			macs[m] = true // every MAC of the ONU is this flat's, not a new device
		}
		if len(set.MACs) > 1 || a.EquipmentID != "" {
			c.MACSet, c.EquipmentID = set.MACs, set.EquipmentID
		}
		if !hasLease && a.IP != "" {
			l, hasLease = leaseByIP[a.IP]
			if hasLease && l.MAC != "" && l.MAC != mac {
				hasLease = false // the address belongs to someone else's MAC
			}
		}
		if hasLease {
			c.HostName = l.Host
			c.LabelMAC = hostNameMAC(l.Host)
			if l.IP != "" {
				c.IP = l.IP
			}
			if l.Status == "bound" || l.Status == "waiting" {
				c.LeaseStatus = l.Status
			}
			c.CircuitID = l.CircuitID
			if l.Server == billing.DHCPServerName && l.Status == "bound" && l.IP != "" && a.IP != "" && l.IP != a.IP {
				c.InSync = false // the ONU holds another address than the house's (the walled range): the house is not served
			}
		}
		var h LiveHost
		var hasHost bool
		if !serialWins { // a stale account MAC must not lend its port/online state to a serial-linked group
			h, hasHost = hostByMAC[mac]
		}
		for gm := range groupMACs {
			if gh, ok := hostByMAC[gm]; ok && !hasHost {
				h, hasHost = gh, true
			}
		}
		if hasHost {
			c.Port = h.Port
		}
		if q, ok := queueByCode[a.Code]; ok {
			c.QueueLimit = fmtRate(q.LimitDown) + "/" + fmtRate(q.LimitUp)
		}
		liveNow := seen(a.LiveAt)
		if liveNow {
			c.DownBps, c.UpBps = int64(a.LiveDown), int64(a.LiveUp)
		}
		c.Online = liveNow || seen(a.LastSeen) || hasHost || (mac != "" && !serialWins && arpOn[mac]) || anyMAC(groupMACs, arpOn)
		if !a.LastSeen.IsZero() {
			s := a.LastSeen.UTC().Format(time.RFC3339)
			c.LastSeen = &s
		}
		serial := a.Serial
		if serial == "" && in.SerialOf != nil && (a.EquipmentID != "" || c.LabelMAC != "" || len(set.MACs) > 0) {
			serial, c.TR069State = in.SerialOf(a.EquipmentID, set.MACs, c.LabelMAC)
		}
		c.setIdentity(serial, c.LabelMAC, a.EquipmentID != "" || c.LabelMAC != "")
		out = append(out, c)
	}
	sort.SliceStable(out, func(i, j int) bool { return naturalLess(out[i].Flat, out[j].Flat) })

	var devs []Client
	var metas []devMeta
	addDev := func(d ClientDevice) {
		mac, _ := store.CanonMAC(d.MAC)
		if mac == "" || macs[mac] {
			return
		}
		var cl billing.DeviceClass
		if in.Classify != nil {
			if cl = in.Classify(mac); cl.IsEquipment() {
				return
			}
		}
		macs[mac] = true
		c := Client{Kind: "unregistered", MAC: mac, Vendor: firstNonEmpty(d.Vendor, oui.Vendor(mac)), HostName: d.HostName, IP: d.IP,
			LeaseStatus: "none", InSync: true}
		if cl.Class == billing.ClassONU {
			c.Equipment, c.EquipmentID, c.NotCreatable = cl.Label, cl.EquipmentID, !cl.Creatable
		}
		if l, ok := leaseByMAC[mac]; ok {
			c.HostName = firstNonEmpty(c.HostName, l.Host)
			c.IP = firstNonEmpty(l.IP, c.IP)
			if l.Status == "bound" || l.Status == "waiting" {
				c.LeaseStatus = l.Status
			}
			c.CircuitID = l.CircuitID
		}
		if h, ok := hostByMAC[mac]; ok {
			c.Port = h.Port
		}
		c.Online = d.Online || hostByMAC[mac].MAC != "" || arpOn[mac]
		if !d.LastSeen.IsZero() {
			s := d.LastSeen.UTC().Format(time.RFC3339)
			c.LastSeen = &s
		}
		label := hostNameMAC(c.HostName)
		c.LabelMAC = label
		onu := label != "" || cl.Class == billing.ClassONU || cl.Class == billing.ClassONUMgmt ||
			strings.Contains(strings.ToLower(c.Vendor), "v-sol")
		c.onu = onu
		devs = append(devs, c)
		metas = append(metas, devMeta{label: label, onu: onu, rank: hostLeaseRank(leaseByMAC[mac])})
	}
	for _, d := range in.Devices {
		addDev(d)
	}
	// devices the router shows that the server has not noted yet (not the ones the operator dismissed)
	dismissed := map[string]bool{}
	for _, m := range in.Dismissed {
		if c, _ := store.CanonMAC(m); c != "" {
			dismissed[c] = true
		}
	}
	for _, l := range in.Tables.Leases {
		if c, _ := store.CanonMAC(l.MAC); c != "" && dismissed[c] {
			continue
		}
		if l.MAC != "" && l.Status == "bound" && !macs[l.MAC] {
			addDev(ClientDevice{MAC: l.MAC, IP: l.IP, HostName: l.Host})
		}
	}
	devs = collapseONUs(devs, metas)
	for i := range devs {
		c := &devs[i]
		if !c.onu {
			continue
		}
		serial := ""
		if in.SerialOf != nil {
			macs := c.MACSet
			if len(macs) == 0 {
				macs = []string{c.MAC}
			}
			serial, c.TR069State = in.SerialOf(c.EquipmentID, macs, c.LabelMAC)
		}
		c.setIdentity(serial, c.LabelMAC, true)
	}
	sort.SliceStable(devs, func(i, j int) bool {
		if devs[i].Online != devs[j].Online {
			return devs[i].Online
		}
		return devs[i].MAC < devs[j].MAC
	})
	out = append(out, devs...)
	for i := range out {
		out[i].HostName = billing.DisplayHostName(out[i].HostName) // an ONU's own host-name is never surfaced
	}
	return out
}

// devMeta is what collapseONUs needs about one unregistered row.
type devMeta struct {
	label string // the ONU's label MAC from its host-name ("" = none)
	onu   bool   // looks like an ONU: a label host-name, a register ONU, or a V-SOL OUI
	rank  int    // hostLeaseRank of its lease: the customer-server lease outranks the mgmt one
}

// setIdentity makes the TR-069 serial the row's identifier. Without a serial an ONU-looking row (onu) shows its label
// MAC (else its own MAC) and reads "awaiting TR-069"; any other device has no ONU identifier.
func (c *Client) setIdentity(serial, label string, onu bool) {
	switch {
	case serial != "":
		c.Serial, c.Identifier, c.AwaitingTR069 = serial, serial, false
		if c.TR069State == "" {
			c.TR069State = "known"
		}
	case onu:
		c.Identifier = firstNonEmpty(label, c.MAC)
		c.AwaitingTR069 = c.TR069State != "ambiguous"
		if c.TR069State == "" {
			c.TR069State = "awaiting"
		}
	}
}

// collapseONUs folds the rows of one ONU into one. Rows join when they share the label MAC from their host-name, or
// (the serial-less fallback, display only) when both look like ONUs and their MACs are MAC-near (see billing.GroupONUs: same
// OUI, last 24 bits within 8: V-SOL label, WAN +1, TR-069 mgmt +2) and they do not carry two different labels. The row
// of the best lease leads; the others' MACs and IPs go to GroupMACs / GroupIPs and MACSet. This only reshapes the list:
// it never moves a lease to a subscriber (that is MergeClients' account half).
func collapseONUs(devs []Client, metas []devMeta) []Client {
	if len(devs) < 2 {
		return devs
	}
	keys := make([]billing.ONUKey, len(devs))
	for i := range devs {
		keys[i] = billing.ONUKey{MAC: devs[i].MAC, Label: metas[i].label, ONU: metas[i].onu}
	}
	groups := billing.GroupONUs(keys)
	out := make([]Client, 0, len(groups))
	for _, m := range groups {
		best := m[0]
		for _, k := range m[1:] {
			a, b := devs[k], devs[best]
			if metas[k].rank != metas[best].rank {
				if metas[k].rank > metas[best].rank {
					best = k
				}
			} else if a.Online != b.Online {
				if a.Online {
					best = k
				}
			} else if a.MAC < b.MAC {
				best = k
			}
		}
		c := devs[best]
		if len(m) > 1 {
			var macs []string
			for _, k := range m {
				d := devs[k]
				macs = append(macs, d.MAC)
				if k == best {
					continue
				}
				c.GroupMACs = append(c.GroupMACs, d.MAC)
				if d.IP != "" && d.IP != c.IP {
					c.GroupIPs = append(c.GroupIPs, d.IP)
				}
				c.Online = c.Online || d.Online
				c.onu = c.onu || d.onu
				c.Port = firstNonEmpty(c.Port, d.Port)
				c.LabelMAC = firstNonEmpty(c.LabelMAC, d.LabelMAC)
				c.HostName = firstNonEmpty(c.HostName, d.HostName)
				if c.Equipment == "" && d.Equipment != "" {
					c.Equipment, c.EquipmentID, c.NotCreatable = d.Equipment, d.EquipmentID, d.NotCreatable
				}
				if d.LastSeen != nil && (c.LastSeen == nil || *d.LastSeen > *c.LastSeen) {
					c.LastSeen = d.LastSeen
				}
			}
			sort.Strings(macs)
			sort.Strings(c.GroupMACs)
			sort.Strings(c.GroupIPs)
			c.MACSet = macs
		}
		out = append(out, c)
	}
	return out
}

// groupLists returns the MACs and IPs of an ONU group's leases other than the primary one, sorted.
func groupLists(group []LiveLease, primary LiveLease) (macs, ips []string) {
	for _, gl := range group {
		if gl.MAC != "" && gl.MAC != primary.MAC {
			macs = append(macs, gl.MAC)
		}
		if gl.IP != "" && gl.IP != primary.IP {
			ips = append(ips, gl.IP)
		}
	}
	sort.Strings(macs)
	sort.Strings(ips)
	return macs, ips
}

// anyMAC reports whether any MAC of set is true in on.
func anyMAC(set, on map[string]bool) bool {
	for m := range set {
		if on[m] {
			return true
		}
	}
	return false
}

// hostLeaseRank orders candidate leases for the host-name match: a lease on the
// customer/internet server (anything but the ONU-mgmt server) outranks a mgmt
// lease, and within that a bound lease outranks a waiting one.
func hostLeaseRank(l LiveLease) int {
	r := 0
	if l.Server != ONUMgmtDHCPServer {
		r += 2
	}
	if l.Status == "bound" {
		r++
	}
	return r
}

// hostNameMAC is the label MAC an ONU embeds in its DHCP host-name, canonicalised; "" for any other name. Internal
// parsing only (billing.ONULabelMAC): it keys the data-plane lease group and is never displayed.
func hostNameMAC(host string) string { return billing.ONULabelMAC(host) }

// normOpt82 canonicalises a DHCP Option 82 sub-option value for comparison:
// trimmed and lower-cased. RouterOS reports these as hex (e.g. "000000000111");
// an all-zero value is a real "empty" tag and is treated as absent.
func normOpt82(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "" {
		return ""
	}
	allZero := true
	for _, r := range s {
		if r != '0' {
			allZero = false
			break
		}
	}
	if allZero {
		return ""
	}
	return s
}

// CircuitIDCollision is one DHCP Option 82 circuit-id seen on more than one
// distinct ONU MAC within the same DHCP server — the signature of a per-PON
// (not per-ONU) circuit-id, which would make Option 82 unusable as a per-flat
// identity anchor.
type CircuitIDCollision struct {
	Server    string
	CircuitID string
	MACs      []string // distinct, sorted
}

// CircuitIDCollisions scans live leases and returns every circuit-id that maps
// to two or more distinct MACs on the SAME DHCP server. An empty result means
// every observed circuit-id is unique to one MAC per server so far — i.e. the
// OLT is stamping per-ONU, and Option 82 is safe to trust as the identity
// anchor. This is the live uniqueness gate for the Option 82 auth engine (see
// claude/option82-integration-design.md).
//
// Scoping by server matters: a single ONU presents two MACs — its WAN/internet
// lease on the customer server and its management/TR-069 lease on the mgmt
// server — and both can carry the same circuit-id. Counting across servers
// would flag that one ONU as a false per-PON collision. If servers is
// non-empty, only leases on those servers are considered (e.g. the customer
// internet server), so management leases never interfere.
func CircuitIDCollisions(leases []LiveLease, servers ...string) []CircuitIDCollision {
	only := map[string]bool{}
	for _, s := range servers {
		if s != "" {
			only[s] = true
		}
	}
	// key: server\x00circuit-id → set of distinct MACs
	macsByKey := map[string]map[string]struct{}{}
	for _, l := range leases {
		id := normOpt82(l.CircuitID)
		if id == "" || l.MAC == "" {
			continue
		}
		if len(only) > 0 && !only[l.Server] {
			continue
		}
		key := l.Server + "\x00" + id
		if macsByKey[key] == nil {
			macsByKey[key] = map[string]struct{}{}
		}
		macsByKey[key][l.MAC] = struct{}{}
	}
	var out []CircuitIDCollision
	for key, set := range macsByKey {
		if len(set) < 2 {
			continue
		}
		server, id, _ := strings.Cut(key, "\x00")
		macs := make([]string, 0, len(set))
		for m := range set {
			macs = append(macs, m)
		}
		sort.Strings(macs)
		out = append(out, CircuitIDCollision{Server: server, CircuitID: id, MACs: macs})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Server != out[j].Server {
			return out[i].Server < out[j].Server
		}
		return out[i].CircuitID < out[j].CircuitID
	})
	return out
}

// CountClients totals a list.
func CountClients(all []Client) ClientCounts {
	var n ClientCounts
	for _, c := range all {
		if c.Kind == "flat" {
			n.Flats++
		} else {
			n.Unregistered++
		}
		if c.Online {
			n.Online++
		}
	}
	return n
}

// FilterClients applies the view's query: q (name, flat, code, IP, MAC, vendor,
// host name; case-insensitive substring), kind (all|flats|unregistered) and
// online ("" = any, "true", "false").
func FilterClients(all []Client, q, kind, online string) []Client {
	q = strings.ToLower(strings.TrimSpace(q))
	hexQ := ""
	if q != "" && macQueryRe(q) {
		hexQ = strings.NewReplacer(":", "", "-", "", ".", "", " ", "").Replace(q)
		if len(hexQ) < 2 {
			hexQ = ""
		}
	}
	out := make([]Client, 0, len(all))
	for _, c := range all {
		switch kind {
		case "flats":
			if c.Kind != "flat" {
				continue
			}
		case "unregistered":
			if c.Kind != "unregistered" {
				continue
			}
		}
		switch online {
		case "true":
			if !c.Online {
				continue
			}
		case "false":
			if c.Online {
				continue
			}
		}
		if q != "" && !clientMatches(c, q, hexQ) {
			continue
		}
		out = append(out, c)
	}
	return out
}

func macQueryRe(q string) bool {
	for _, r := range q {
		if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'f' || r == ':' || r == '-' || r == '.' || r == ' ') {
			return false
		}
	}
	return true
}

func clientMatches(c Client, q, hexQ string) bool {
	for _, f := range []string{c.Tenant, c.Flat, c.Code, c.IP, c.MAC, c.Vendor, c.HostName, c.Serial, c.Identifier, c.LabelMAC} {
		if f != "" && strings.Contains(strings.ToLower(f), q) {
			return true
		}
	}
	if hexQ != "" && strings.Contains(strings.ToLower(strings.ReplaceAll(c.MAC, ":", "")), hexQ) {
		return true
	}
	return false
}

// fmtRate renders bit/s the way RouterOS people write it: 20M, 512k, 0 = none.
func fmtRate(bps int64) string {
	switch {
	case bps <= 0:
		return "0"
	case bps%1_000_000 == 0:
		return fmt.Sprintf("%dM", bps/1_000_000)
	case bps >= 1_000_000:
		return strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.1f", float64(bps)/1e6), "0"), ".") + "M"
	case bps%1000 == 0:
		return fmt.Sprintf("%dk", bps/1000)
	}
	return strconv.FormatInt(bps, 10)
}

// naturalLess orders "Flat 2" before "Flat 10".
func naturalLess(a, b string) bool {
	a, b = strings.ToLower(a), strings.ToLower(b)
	i, j := 0, 0
	for i < len(a) && j < len(b) {
		if isDigit(a[i]) && isDigit(b[j]) {
			si := i
			for i < len(a) && isDigit(a[i]) {
				i++
			}
			sj := j
			for j < len(b) && isDigit(b[j]) {
				j++
			}
			na, nb := strings.TrimLeft(a[si:i], "0"), strings.TrimLeft(b[sj:j], "0")
			if len(na) != len(nb) {
				return len(na) < len(nb)
			}
			if na != nb {
				return na < nb
			}
			continue
		}
		if a[i] != b[j] {
			return a[i] < b[j]
		}
		i++
		j++
	}
	return len(a)-i < len(b)-j
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

func containsStr(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}
