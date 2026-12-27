package web

import (
	"strings"

	"ispbill/internal/alerts"
	"ispbill/internal/settings"
	"ispbill/internal/store"
)

// Read-first settings pages: each area shows its values as small cards, one
// card per group of settings, and the fields of a group appear only in that
// group's dialog. The groups, the to-do list and the first-time setup state are
// worked out here from the settings already loaded for the page; nothing is
// stored and the save handlers are the same ones the old one-form pages used.

// setGroup is one card of an area page and the dialog that edits it.
type setGroup struct {
	ID, Title, Icon, Lead string
	Fields                []settings.Field
	// Secret: the group holds a secret (or, for email, the mail login), so the
	// dialog asks for the admin password.
	Secret bool
	// Sheet: the group's choices need long explanations; it opens as a side
	// panel with each choice as a radio card.
	Sheet bool
	// Reregister: the group holds the M-Pesa callback token and M-Pesa is in
	// production, so the "I understand" tick shows.
	Reregister bool
	// Problem: a stored value of the group could not be read.
	Problem bool
}

type groupSpec struct {
	id, title, icon, lead string
	keys                  []string
	sheet, secret         bool
}

var setGroupSpecs = map[string][]groupSpec{
	settings.SecMpesa: {
		{id: "account", title: "Account", icon: "payments", lead: "Your Paybill and the Daraja environment.", keys: []string{"mpesa.env", "mpesa.shortcode", "mpesa.c2b_shortcode"}},
		{id: "keys", title: "Keys", icon: "security", lead: "Stored encrypted. Shown as dots once saved; empty keeps the saved value.", keys: []string{"mpesa.key", "mpesa.secret", "mpesa.passkey", "mpesa.callback_token"}},
		{id: "rules", title: "Payment rules", icon: "unmatched", lead: "M-Pesa · applies as soon as you save", keys: []string{"mpesa.unknown_ref", "mpesa.confirm_receipts", "mpesa.initiator", "mpesa.security_credential"}, sheet: true},
	},
	settings.SecKCB: {
		{id: "collect", title: "Collection", icon: "payments", lead: "Whether the M-Pesa prompt goes through KCB Buni, and KCB's short code.", keys: []string{"kcb.enabled", "kcb.shortcode", "kcb.shared_shortcode"}},
		{id: "keys", title: "Keys", icon: "security", lead: "From your app on the KCB Buni developer portal. Stored encrypted; empty keeps the saved value.", keys: []string{"kcb.consumer_key", "kcb.consumer_secret", "kcb.passkey"}},
		{id: "api", title: "API addresses", icon: "network", lead: "Blank uses KCB's sandbox (UAT) addresses.", keys: []string{"kcb.base_url", "kcb.token_url"}},
	},
	settings.SecWhatsApp: {
		{id: "account", title: "Account", icon: "messages", lead: "WhatsApp Business Cloud API, from Meta.", keys: []string{"wa.phone_number_id", "wa.token", "wa.api_version", "wa.lang"}},
		{id: "webhook", title: "Webhook", icon: "network", lead: "For replies and delivery status. Invent the verify token, then paste the same text into Meta.", keys: []string{"wa.app_secret", "wa.verify_token"}},
		{id: "sending", title: "Sending", icon: "alerts", lead: "Who gets alerts, and when tenants may be messaged.", keys: []string{"wa.admin_numbers", "wa.daily_limit", "wa.min_confirm_kes", "wa.quiet_from", "wa.quiet_to"}},
	},
	settings.SecEmail: {
		{id: "server", title: "Mail server", icon: "network", lead: "Changing the server, port or user name needs your password once a mail password is saved.", keys: []string{"smtp.host", "smtp.port", "smtp.implicit", "smtp.user", "smtp.pass"}, secret: true},
		{id: "sending", title: "Sending", icon: "messages", lead: "Who the alert emails come from and go to.", keys: []string{"smtp.from", "alert.email_to"}},
	},
	settings.SecSupport: {
		{id: "contacts", title: "Contacts", icon: "customers", lead: "Shown on the payment, waiting, receipt and registration pages. Empty hides a contact.", keys: []string{"support.phone", "support.whatsapp", "support.email"}},
	},
}

// requiredKeys are the credentials an area cannot work without: when none of
// them is set the area page opens as the first-time setup form.
var requiredKeys = map[string][]string{
	settings.SecMpesa:    {"mpesa.key", "mpesa.secret", "mpesa.shortcode", "mpesa.passkey"},
	settings.SecKCB:      {"kcb.consumer_key", "kcb.consumer_secret", "kcb.shortcode"},
	settings.SecWhatsApp: {"wa.token", "wa.phone_number_id"},
	settings.SecEmail:    {"smtp.host", "smtp.from"},
}

// optHelp is the plain-language title and explanation of each choice of a
// select shown as radio cards in a side panel.
var optHelp = map[string]map[string][2]string{
	"mpesa.unknown_ref": {
		"reject": {"Reject at the prompt", "The customer sees an error on their phone and no money moves."},
		"accept": {"Accept and hold", "Takes the money and lists it under Unmatched payments for you to assign."},
	},
	"mpesa.confirm_receipts": {
		"off":  {"Off", "Credit the house as soon as Safaricom calls back. Fastest. A leaked callback token could fake a payment."},
		"auto": {"Auto", "Hold each payment until Safaricom confirms the receipt, once the receipt check login below is set; until then payments are credited unchecked."},
		"on":   {"On", "Hold each payment until Safaricom confirms the receipt. Needs the receipt check login below. A wrong login holds every payment for 15 minutes and then lists it under Unmatched, so test it first."},
	},
}

// radioOpt is one choice of a radio-card group.
type radioOpt struct {
	Value, Title, Help string
	Checked            bool
}

// fieldSet tells whether a field has a value: a secret that is set, or a
// non-empty plain value.
func fieldSet(f settings.Field) bool {
	if f.Secret {
		return f.Set
	}
	return strings.TrimSpace(f.Value) != ""
}

func fieldMap(fields []settings.Field) map[string]settings.Field {
	m := make(map[string]settings.Field, len(fields))
	for _, f := range fields {
		m[f.Key] = f
	}
	return m
}

// setGroups splits a section's fields into its groups.
func setGroups(section string, fields []settings.Field, production bool) []setGroup {
	byKey := fieldMap(fields)
	var out []setGroup
	for _, sp := range setGroupSpecs[section] {
		g := setGroup{ID: section + "-" + sp.id, Title: sp.title, Icon: sp.icon, Lead: sp.lead, Sheet: sp.sheet, Secret: sp.secret}
		in := map[string]bool{}
		for _, k := range sp.keys {
			f, ok := byKey[k]
			if !ok {
				continue
			}
			in[k] = true
			g.Fields = append(g.Fields, f)
			if f.Secret {
				g.Secret = true
			}
			if f.Problem != "" {
				g.Problem = true
			}
			if k == "mpesa.callback_token" && production {
				g.Reregister = true
			}
		}
		if len(g.Fields) > 0 {
			out = append(out, g)
		}
	}
	return out
}

// needsSetup is true when none of an area's required credentials is set.
func needsSetup(section string, fields []settings.Field) bool {
	req := requiredKeys[section]
	if len(req) == 0 || len(fields) == 0 {
		return false
	}
	if section == settings.SecMpesa { // once anything is saved, the read-first cards show (like WhatsApp after set-up)
		for _, f := range fields {
			if f.Source == "database" {
				return false
			}
		}
	}
	byKey := fieldMap(fields)
	for _, k := range req {
		if f, ok := byKey[k]; ok && fieldSet(f) {
			return false
		}
	}
	return true
}

// todoItem is one thing left before an area works; Open is the dialog that fixes it.
type todoItem struct{ Text, Open, Btn string }

// shortName is how the to-do strip names a required setting.
var shortName = map[string]string{
	"mpesa.key": "consumer key", "mpesa.secret": "consumer secret", "mpesa.shortcode": "Paybill", "mpesa.passkey": "passkey",
	"kcb.consumer_key": "consumer key", "kcb.consumer_secret": "consumer secret", "kcb.shortcode": "short code",
	"wa.token": "access token", "wa.phone_number_id": "phone number ID", "smtp.host": "mail server", "smtp.from": "From address",
}

// todoMissing lists the required keys of a section that are not set, as "set the …".
func todoMissing(section string, fields []settings.Field, open map[string]string) []todoItem {
	byKey := fieldMap(fields)
	var out []todoItem
	for _, k := range requiredKeys[section] {
		f, ok := byKey[k]
		if !ok || fieldSet(f) {
			continue
		}
		n := shortName[k]
		if n == "" {
			n = lowerFirst(stripParen(f.Label))
		}
		out = append(out, todoItem{Text: "set the " + n, Open: open[k], Btn: "Set the " + n})
	}
	return out
}

func stripParen(s string) string {
	if i := strings.Index(s, " ("); i > 0 {
		return s[:i]
	}
	return s
}

func lowerFirst(s string) string {
	if s == "" {
		return s
	}
	// keep acronyms (ID, API) and brand words as they are
	if len(s) > 1 && s[1] >= 'A' && s[1] <= 'Z' {
		return s
	}
	if strings.HasPrefix(s, "Lipa") || strings.HasPrefix(s, "Paybill") {
		return s
	}
	return strings.ToLower(s[:1]) + s[1:]
}

// groupOf maps each key of a section to the id of the dialog that edits it.
func groupOf(section string) map[string]string {
	m := map[string]string{}
	for _, sp := range setGroupSpecs[section] {
		for _, k := range sp.keys {
			m[k] = "g-" + section + "-" + sp.id
		}
	}
	return m
}

// radioOpts lists a select field's choices as radio cards.
func radioOpts(f settings.Field) []radioOpt {
	var out []radioOpt
	cur := f.Value
	if cur == "" && len(f.Options) > 0 {
		cur = f.Options[len(f.Options)-1] // the select showed its first option; "" means the default (off/reject)
		for _, o := range f.Options {
			if o == "off" || o == "reject" {
				cur = o
			}
		}
	}
	opts := f.Options
	if f.Key == "mpesa.confirm_receipts" {
		opts = []string{"off", "auto", "on"} // the default first, the stricter choices after it
	}
	for _, o := range opts {
		h := optHelp[f.Key][o]
		t := h[0]
		if t == "" {
			t = statusLabel(o)
		}
		out = append(out, radioOpt{Value: o, Title: t, Help: h[1], Checked: o == cur})
	}
	return out
}

// sectionView fills the read-first parts of an area page: its groups, its
// first-time setup state and its to-do list.
func (s *Server) sectionView(p adminPage, section string, production bool) {
	fields, _ := p.Data["Fields"].([]settings.Field)
	p.Data["Groups"] = setGroups(section, fields, production)
	p.Data["Setup"] = needsSetup(section, fields)
	p.Data["F"] = fieldMap(fields)
	p.Data["Todo"] = todoMissing(section, fields, groupOf(section))
}

// ---- the Settings index -------------------------------------------------------------------

// setCard is one area on the Settings index.
type setCard struct {
	Title, Href, Icon string
	Pill, Tone        string // the status pill ("" for none) and its colour class
	Rows              [][2]string
	Note              string // a line of text instead of rows (an area not set up yet)
	Cta               string // the button-like label inside such a card
}

func countSet(fields map[string]settings.Field, keys ...string) (n int, missing []string) {
	for _, k := range keys {
		if f, ok := fields[k]; ok && fieldSet(f) {
			n++
		} else if ok {
			n := shortName[k]
			if n == "" {
				n = lowerFirst(stripParen(f.Label))
			}
			missing = append(missing, n)
		}
	}
	return
}

func orNot(v, none string) string {
	if strings.TrimSpace(v) == "" {
		return none
	}
	return v
}

func (s *Server) settingsCards(p adminPage) []setCard {
	live := s.live()
	fields := func(sec string) map[string]settings.Field {
		if s.setm == nil {
			return map[string]settings.Field{}
		}
		return fieldMap(s.setm.Fields(sec))
	}
	var cards []setCard

	// General
	db := "JSON file"
	if s.st.Kind() == "postgres" {
		db = "PostgreSQL"
	}
	gen := setCard{Title: "General", Href: "/admin/settings/general", Icon: "settings"}
	if err := s.st.Healthy(); err != nil {
		gen.Pill, gen.Tone, db = "Problem", "failed", db+", not healthy"
	} else {
		db += ", healthy"
	}
	gen.Rows = append(gen.Rows, [2]string{"Name", s.cfg.BrandName}, [2]string{"Public address", orNot(strings.TrimPrefix(strings.TrimPrefix(live.PublicBaseURL, "https://"), "http://"), "not set")}, [2]string{"Database", db})
	if b := s.backupStatus(); !b.Present {
		gen.Rows = append(gen.Rows, [2]string{"Backups", "no status file yet"})
	} else if b.ReadFailed {
		gen.Rows = append(gen.Rows, [2]string{"Backups", "status file unreadable"})
	} else if b.DumpAt.IsZero() {
		gen.Rows = append(gen.Rows, [2]string{"Last backup", "never"})
	} else {
		gen.Rows = append(gen.Rows, [2]string{"Last backup", whenEAT(b.DumpAt)})
		if b.Stale && gen.Pill == "" {
			gen.Pill, gen.Tone = "Backup old", "expired"
		}
	}
	if s.cfg.TestMode && gen.Pill != "Problem" {
		gen.Pill, gen.Tone = "Test payments on", "failed"
	}
	cards = append(cards, gen)

	// M-Pesa
	mf := fields(settings.SecMpesa)
	mp := setCard{Title: "M-Pesa", Href: "/admin/settings/mpesa", Icon: "payments"}
	n, miss := countSet(mf, "mpesa.key", "mpesa.secret", "mpesa.passkey")
	env := "Sandbox"
	if live.MpesaEnv == "production" {
		env = "Production"
	}
	switch {
	case live.MpesaEnabled():
		mp.Pill, mp.Tone = env, "expired"
		if env == "Production" {
			mp.Tone = "active"
		}
	case n == 0 && live.MpesaShortcode == "":
		mp.Pill, mp.Tone = "Not set up", "failed"
	default:
		mp.Pill, mp.Tone = "Not live", "expired"
	}
	keys := plural3(n, 3)
	if len(miss) > 0 {
		keys += " · " + strings.Join(miss, ", ") + " missing"
	}
	mp.Rows = append(mp.Rows, [2]string{"Environment", env}, [2]string{"Paybill", orNot(live.MpesaShortcode, "not set")}, [2]string{"Keys", keys})
	if on, _ := live.MpesaConfirm(); on {
		mp.Rows = append(mp.Rows, [2]string{"Receipt check", "on"})
	} else {
		mp.Rows = append(mp.Rows, [2]string{"Receipt check", "off"})
	}
	cards = append(cards, mp)

	// KCB Buni
	kf := fields(settings.SecKCB)
	kc := setCard{Title: "KCB Buni", Href: "/admin/settings/kcbbuni", Icon: "cash"}
	if needsSetup(settings.SecKCB, mapFields(kf)) {
		kc.Pill, kc.Tone = "Not set up", "failed"
		kc.Note, kc.Cta = "A second way to get paid: the M-Pesa prompt goes through KCB's paybill. Needs a consumer key and secret from KCB.", "Set up KCB Buni"
	} else {
		if live.KCBBuniCollect() {
			kc.Pill, kc.Tone = "Collecting", "active"
		} else {
			kc.Pill, kc.Tone = "Off", "paused"
		}
		n, _ := countSet(kf, "kcb.consumer_key", "kcb.consumer_secret")
		kc.Rows = append(kc.Rows, [2]string{"Short code", orNot(live.KCBBuniShortcode, "not set")}, [2]string{"Keys", plural3(n, 2)})
		if live.KCBBuniEnabled {
			kc.Rows = append(kc.Rows, [2]string{"Collection", "on"})
		} else {
			kc.Rows = append(kc.Rows, [2]string{"Collection", "off"})
		}
	}
	cards = append(cards, kc)

	// WhatsApp
	wa := setCard{Title: "WhatsApp", Href: "/admin/settings/whatsapp", Icon: "messages"}
	if live.WhatsAppConfigured() {
		wa.Pill, wa.Tone = "Set up", "active"
	} else {
		wa.Pill, wa.Tone = "Not set up", "failed"
	}
	if s.ops.Box != nil {
		if _, ok := s.ops.Box.Paused()["whatsapp"]; ok {
			wa.Pill, wa.Tone = "Paused", "failed"
		}
	}
	wa.Rows = append(wa.Rows, [2]string{"Phone number ID", orNot(live.WAPhoneNumberID, "not set")})
	switch len(live.WAAdminNumbers) {
	case 0:
		wa.Rows = append(wa.Rows, [2]string{"Alerts to", "nobody yet"})
	case 1:
		wa.Rows = append(wa.Rows, [2]string{"Alerts to", displayPhone(live.WAAdminNumbers[0])})
	default:
		wa.Rows = append(wa.Rows, [2]string{"Alerts to", itoa(len(live.WAAdminNumbers)) + " numbers"})
	}
	if live.WAAppSecret != "" && live.WAVerifyToken != "" {
		wa.Rows = append(wa.Rows, [2]string{"Webhook", "set"})
	} else {
		wa.Rows = append(wa.Rows, [2]string{"Webhook", "not set"})
	}
	cards = append(cards, wa)

	// Email
	em := setCard{Title: "Email", Href: "/admin/settings/email", Icon: "alerts"}
	if live.EmailConfigured() {
		em.Pill, em.Tone = "Set up", "active"
	} else {
		em.Pill, em.Tone = "Not set up", "failed"
	}
	em.Rows = append(em.Rows, [2]string{"From", orNot(live.SMTPFrom, "not set")}, [2]string{"Mail server", orNot(live.SMTPHost, "not set")})
	switch len(live.AlertEmailTo) {
	case 0:
		em.Rows = append(em.Rows, [2]string{"Alerts to", "nobody yet"})
	case 1:
		em.Rows = append(em.Rows, [2]string{"Alerts to", live.AlertEmailTo[0]})
	default:
		em.Rows = append(em.Rows, [2]string{"Alerts to", itoa(len(live.AlertEmailTo)) + " addresses"})
	}
	cards = append(cards, em)

	// Alerts (only with the fleet monitor, as the page was)
	if s.ops.Alerts != nil {
		set := s.ops.Alerts.Settings()
		al := setCard{Title: "Alerts", Href: "/admin/settings/alerts", Icon: "alerts"}
		open := 0
		for _, a := range s.ops.Alerts.Active() {
			if scp, ok := p.Data["Scope"].(scope); !ok || scp.Has(a.SiteID) {
				open++
			}
		}
		al.Pill, al.Tone = s.alertsPill(open, set)
		var by []string
		if set.Email {
			by = append(by, "email")
		}
		if set.WhatsApp {
			by = append(by, "WhatsApp")
		}
		sent := "nowhere"
		if len(by) > 0 {
			sent = strings.Join(by, " and ")
		}
		on := 0
		for _, k := range alerts.RuleOrder {
			if set.Rules[k].Enabled {
				on++
			}
		}
		al.Rows = append(al.Rows, [2]string{"Sent by", sent}, [2]string{"Rules on", itoa(on) + " of " + itoa(len(alerts.RuleOrder))}, [2]string{"Muted routers", itoa(len(s.ops.Alerts.Mutes()))})
		cards = append(cards, al)
	}

	// Support contacts
	sp := setCard{Title: "Support contacts", Href: "/admin/settings/support", Icon: "customers"}
	wan := "hidden"
	if live.SupportWhatsApp != "" {
		wan = displayPhone(live.SupportWhatsApp)
	}
	sp.Rows = append(sp.Rows, [2]string{"Phone", orNot(displayPhone(live.SupportPhone), "hidden")}, [2]string{"WhatsApp", wan}, [2]string{"Email", orNot(live.SupportEmail, "hidden")})
	cards = append(cards, sp)

	// Equipment
	eq := setCard{Title: "Equipment", Href: "/admin/settings/equipment", Icon: "equipment"}
	stock := 0
	sc := p.Data["Scope"]
	s.st.View(func(d *store.Data) {
		for _, e := range d.Equipment {
			if e.Kind == store.KindONT && e.MAC != "" && e.AccountID == "" {
				if scp, ok := sc.(scope); ok && e.SiteID != "" && !scp.Has(e.SiteID) {
					continue
				}
				stock++
			}
		}
	})
	eq.Rows = append(eq.Rows, [2]string{"ONUs in stock with a MAC", itoa(stock)}, [2]string{"Find a MAC", "asks every router"})
	cards = append(cards, eq)

	// ONU management
	on := setCard{Title: "ONU management", Href: "/admin/settings/onu", Icon: "sites"}
	if s.acs != nil {
		on.Pill, on.Tone = "On", "active"
		_, u := s.mgr.ACSAddress()
		on.Rows = append(on.Rows, [2]string{"ACS address", u}, [2]string{"Inform every", itoa(s.cfg.ACSInformInterval) + " seconds"})
	} else {
		on.Pill, on.Tone = "Off", "paused"
		on.Note = "This server runs without the TR-069 service."
	}
	cards = append(cards, on)
	return cards
}

func mapFields(m map[string]settings.Field) []settings.Field {
	out := make([]settings.Field, 0, len(m))
	for _, f := range m {
		out = append(out, f)
	}
	return out
}

func plural3(n, of int) string { return itoa(n) + " of " + itoa(of) + " set" }

// optTitle is how a card shows a select's value: the choice's plain title, the
// default choice when nothing is set.
func optTitle(key, v string) string {
	if v == "" {
		switch key {
		case "mpesa.confirm_receipts":
			v = "off"
		case "mpesa.unknown_ref":
			v = "reject"
		case "mpesa.env":
			v = "sandbox"
		}
	}
	if t := optHelp[key][v][0]; t != "" {
		return t
	}
	return statusLabel(v)
}

// emptyText is what a card shows for a setting with no value.
func emptyText(key string) string {
	switch key {
	case "mpesa.c2b_shortcode":
		return "same as the Paybill"
	case "kcb.base_url":
		return "KCB sandbox (UAT)"
	case "kcb.token_url":
		return "KCB's shared endpoint"
	case "wa.admin_numbers", "alert.email_to":
		return "nobody yet"
	case "support.phone", "support.email", "support.whatsapp":
		return "hidden"
	case "mpesa.initiator":
		return "not set"
	}
	return "not set"
}

// addTodo appends an item to an area page's to-do strip.
func addTodo(p adminPage, it todoItem) {
	l, _ := p.Data["Todo"].([]todoItem)
	p.Data["Todo"] = append(l, it)
}
