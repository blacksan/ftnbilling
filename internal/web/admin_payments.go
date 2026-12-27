package web

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"ispbill/internal/billing"
	"ispbill/internal/store"
)

// ---- payments ledger ----------------------------------------------------------------

type payRow struct {
	P   store.Payment
	A   store.Account
	Pkg store.Package
}

func (s *Server) payRows(sc scope, status string, limit int) []payRow {
	var out []payRow
	s.st.View(func(d *store.Data) {
		for _, p := range d.PaymentList() {
			if status != "" && p.Status != status {
				continue
			}
			// An unmatched payment may not know its building yet; it shows everywhere.
			if !sc.Has(p.SiteID) && !(p.SiteID == "" && p.Status == store.PayUnmatched) {
				continue
			}
			out = append(out, payRow{p, d.Accounts[p.AccountID], d.Packages[p.PackageID]})
			if limit > 0 && len(out) >= limit {
				break
			}
		}
	})
	return out
}

// payTabHref is the address of a tab of the Payments page ("payments", the ledger, is the page itself).
func payTabHref(tab string) string {
	if tab == "payments" {
		return "/admin/payments"
	}
	return "/admin/payments?tab=" + tab
}

// adminPaymentsPage is the Money page: the ledger, Unmatched, Orders and Vouchers, each served by the handler it
// had as a page of its own.
func (s *Server) adminPaymentsPage(w http.ResponseWriter, r *http.Request) {
	switch tabOf(r, "payments", "payments", "unmatched", "orders", "vouchers") {
	case "unmatched":
		s.adminUnmatched(w, r)
	case "orders":
		s.adminOrders(w, r)
	case "vouchers":
		s.adminVouchers(w, r)
	default:
		s.adminPayments(w, r)
	}
}

func (s *Server) adminPayments(w http.ResponseWriter, r *http.Request) {
	p := s.page(r, "payments")
	// ?tab=mpesa|cash|voucher|refunded is the ledger's own filter, kept as an address; ?tab=unmatched, orders and
	// vouchers are tabs of the page and never get here (adminPaymentsPage sends them to their own handler).
	if q := r.URL.Query(); q.Get("tab") != "" && q.Get("status") == "" && q.Get("method") == "" {
		switch t := q.Get("tab"); t {
		case "refunded":
			q.Set("status", t)
		case "mpesa", "cash", "voucher":
			q.Set("method", t)
		}
		q.Del("tab")
		r.URL.RawQuery = q.Encode()
	}
	f, form := s.payFilter(r)
	rows, tot := s.svc.FilterPayments(f)
	const limit = 500
	shown := rows
	if len(shown) > limit {
		shown = shown[:limit]
	}
	var out []payRow
	s.st.View(func(d *store.Data) {
		for _, pay := range shown {
			a, _ := d.AnyAccount(pay.AccountID)
			out = append(out, payRow{pay, a, d.Packages[pay.PackageID]})
		}
	})
	// Ledger strip: money in today, this week, this month, and the tab counts.
	now := s.svc.Now()
	var rev billing.Revenue
	pc := map[string]int{}
	sc := s.scopeOf(r)
	s.st.View(func(d *store.Data) {
		rev = billing.RevenueSummary(d, sc.Has, now)
		for _, pay := range d.Payments {
			if !sc.Has(pay.SiteID) && !(pay.SiteID == "" && pay.Status == store.PayUnmatched) {
				continue
			}
			pc["all"]++
			if pay.Status == store.PayUnmatched {
				pc["unmatched"]++
			}
		}
	})
	pToday, pWeek, pMonth := rev.TodayKES, rev.WeekKES, rev.MonthKES
	share := 0
	if pMonth > 0 {
		share = 100 * rev.MonthMpesaKES / pMonth
	}
	ptab := "all"
	switch {
	case form.Status == "unmatched" || form.Status == "refunded":
		ptab = form.Status
	case form.Method == "mpesa" || form.Method == "cash" || form.Method == "voucher":
		ptab = form.Method
	}
	money := func(n int) string { return "KES " + groupInt(n) }
	p.Data["Figs"] = []listFig{
		{K: "Today", V: money(pToday)},
		{K: "Last 7 days", V: money(pWeek)},
		{K: "This month", V: money(pMonth)},
		{K: "M-Pesa share", V: fmt.Sprintf("%d%%", share), S: "of this month"},
		{K: "Unmatched", V: pc["unmatched"], S: "need a house", Href: "/admin/payments?tab=unmatched", Tone: "warn", AlertAt: 1},
	}
	p.Data["Bar"] = s.paymentBar(f, form, ptab)
	empty := listEmpty{None: "No payments yet"}
	if pc["all"] > 0 && form != (payFilterForm{}) {
		empty.Clear = "/admin/payments"
	}
	if p.CanWrite {
		empty.Add = &heroAct{Label: "Record payment", Href: "/admin/payments/record"}
	}
	p.Data["Empty"], p.Data["PTab"] = empty, ptab
	// Export CSV takes the filters of the view it is pressed on, and says so when there are any.
	if r.URL.RawQuery != "" {
		for i := range p.Acts {
			if p.Acts[i].Href == "/admin/payments.csv" {
				p.Acts[i].Href += "?" + r.URL.RawQuery
				if paymentsFiltered(f) {
					p.Acts[i].Label = "Export filtered CSV"
				}
			}
		}
	}
	p.Data["Rows"], p.Data["F"], p.Data["Tot"] = out, form, tot
	p.Data["Total"], p.Data["Limit"] = len(rows), limit
	s.render(w, "admin_payments", p)
}

// paymentBar is the ledger's filter row. The chips are the common methods and "refunded"; the popover has the dates
// and the full method and status selects, so a chip's value shows there too (and a search keeps it).
func (s *Server) paymentBar(f billing.PaymentFilter, form payFilterForm, ptab string) listBar {
	const path = "/admin/payments"
	href := func(from, to, method, status, q string) string {
		return listHref(path, listParam{"from", from}, listParam{"to", to}, listParam{"method", method}, listParam{"status", status}, listParam{"q", q})
	}
	// what of the current method and status a chip does not stand for, and so survives a click on one
	method, status := form.Method, form.Status
	chipMethod := method == "mpesa" || method == "cash" || method == "voucher"
	chipStatus := status == "refunded"
	if chipMethod {
		method = ""
	}
	if chipStatus {
		status = ""
	}
	bar := listBar{Action: path, ChipsLabel: "Payment filter", Q: form.Q, Placeholder: "Search code, phone, name, house", Label: "Search payments",
		ClearSearch:  href(form.From, form.To, form.Method, form.Status, ""),
		ClearSelects: href("", "", cond(chipMethod, form.Method), cond(chipStatus, form.Status), form.Q)}
	for _, c := range [][2]string{{"all", "All"}, {"mpesa", "M-Pesa"}, {"cash", "Cash"}, {"voucher", "Voucher"}, {"refunded", "Refunded"}} {
		m, st := method, status
		switch c[0] {
		case "mpesa", "cash", "voucher":
			m = c[0]
		case "refunded":
			st = c[0]
		}
		// the number is what the click shows: the same filter as the chip's address
		cf := f
		cf.Method, cf.Status = m, st
		rows, _ := s.svc.FilterPayments(cf)
		bar.Chips = append(bar.Chips, listChip{Label: c[1], Href: href(form.From, form.To, m, st, form.Q), N: len(rows), HasN: true, On: c[0] == ptab})
	}
	methods := listSelect{Name: "method", Label: "Method", Value: form.Method, Chip: chipMethod}
	listed := form.Method == ""
	for _, m := range s.paymentMethods() {
		methods.Options = append(methods.Options, listOption{m, payMethodName(m)})
		listed = listed || m == form.Method
	}
	if !listed {
		methods.Options = append(methods.Options, listOption{form.Method, payMethodName(form.Method)})
	}
	statuses := listSelect{Name: "status", Label: "Status", Value: form.Status, Chip: chipStatus}
	for _, st := range []string{"applied", "unmatched", "refunded", "ignored"} {
		statuses.Options = append(statuses.Options, listOption{st, statusLabel(st)})
	}
	bar.Selects = []listSelect{{Name: "from", Label: "From", Value: form.From, Date: true}, {Name: "to", Label: "To", Value: form.To, Date: true}, methods, statuses}
	return bar
}

// paymentsFiltered is whether the ledger's filter narrows anything (the router switch is not one of its filters).
func paymentsFiltered(f billing.PaymentFilter) bool {
	return f.Method != "" || f.Status != "" || f.Q != "" || !f.From.IsZero() || !f.To.IsZero()
}

// cond is v when c holds, else nothing.
func cond(c bool, v string) string {
	if c {
		return v
	}
	return ""
}

func csvSafe(v string) string {
	if v != "" && strings.ContainsRune("=+-@\t\r", rune(v[0])) {
		return "'" + v
	}
	return v
}

func (s *Server) adminPaymentsCSV(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	f, _ := s.payFilter(r)
	name := "payments-ledger.csv"
	if paymentsFiltered(f) {
		name = "payments-ledger-filtered.csv"
	}
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	rows, _ := s.svc.FilterPayments(f)
	names := map[string]string{}
	for _, st := range s.scopeOf(r).Sites {
		names[st.ID] = st.Name
	}
	s.writePaymentsCSV(w, rows, names)
}

func (s *Server) adminRecordForm(w http.ResponseWriter, r *http.Request) {
	p := s.page(r, "record")
	sc := s.scopeOf(r)
	var accts []store.Account
	var pkgs []store.Package
	s.st.View(func(d *store.Data) {
		for _, a := range d.AccountList() {
			if sc.Has(a.SiteID) {
				accts = append(accts, a)
			}
		}
		pkgs = d.EffectivePackages(sc.ID)
	})
	amount, _ := strconv.Atoi(r.URL.Query().Get("amount"))
	selected := ""
	if amount > 0 {
		site := sc.ID
		if ac, ok := s.svc.AccountByCode(r.URL.Query().Get("account")); ok {
			site = ac.SiteID
		}
		if pk, ok := s.svc.PackageForAmount(site, amount); ok {
			selected = pk.ID
		}
	}
	p.Data["Accounts"], p.Data["Pkgs"] = accts, pkgs
	p.Data["Code"], p.Data["Amount"], p.Data["Selected"] = r.URL.Query().Get("account"), amount, selected
	p.Data["Trans"], p.Data["Phone"] = r.URL.Query().Get("trans"), r.URL.Query().Get("phone")
	s.render(w, "admin_record", p)
}

func (s *Server) adminRecordPost(w http.ResponseWriter, r *http.Request) {
	a, ok := s.svc.AccountByCode(r.PostFormValue("account"))
	if !ok {
		s.back(w, r, "/admin/payments/record", "Error: choose an account")
		return
	}
	amount, _ := strconv.Atoi(strings.TrimSpace(r.PostFormValue("amount")))
	var paid time.Time
	if v := strings.TrimSpace(r.PostFormValue("date")); v != "" {
		t, err := time.ParseInLocation("2006-01-02T15:04", v, billing.EAT)
		if err != nil {
			t, err = time.ParseInLocation("2006-01-02", v, billing.EAT)
		}
		if err != nil {
			s.back(w, r, "/admin/payments/record", "Error: the date is not valid")
			return
		}
		paid = t
	}
	pay, err := s.svc.RecordManual(r.Context(), billing.ManualInput{
		AccountID: a.ID, TransCode: r.PostFormValue("trans"), AmountKES: amount, Phone: r.PostFormValue("phone"),
		PackageID: r.PostFormValue("package"), Force: r.PostFormValue("force") == "1", PaidAt: paid, Note: r.PostFormValue("note"),
	})
	if errors.Is(err, billing.ErrLowerPlan) {
		s.back(w, r, payTabHref("unmatched"), "This house is active on a faster plan, so the payment was put in the Unmatched list instead of lowering the speed. Assign it there, or record it again with \"apply even if lower speed\" ticked.")
		return
	}
	if err != nil {
		q := "?account=" + url.QueryEscape(a.Code) + "&amount=" + strconv.Itoa(amount) + "&trans=" + url.QueryEscape(r.PostFormValue("trans")) + "&phone=" + url.QueryEscape(r.PostFormValue("phone"))
		s.back(w, r, "/admin/payments/record"+q, "Error: "+err.Error())
		return
	}
	s.back(w, r, s.accountURL(a.ID), "Recorded "+pay.Key+": KES "+strconv.Itoa(pay.AmountKES)+" applied to "+a.Flat)
}

func (s *Server) adminUnmatched(w http.ResponseWriter, r *http.Request) {
	p := s.page(r, "unmatched")
	sc := s.scopeOf(r)
	var accts []store.Account
	var pkgs []store.Package
	s.st.View(func(d *store.Data) {
		for _, a := range d.AccountList() {
			if sc.Has(a.SiteID) {
				accts = append(accts, a)
			}
		}
		pkgs = d.PackageList()
	})
	var open, done []payRow
	for _, row := range s.payRows(sc, "", 0) {
		switch row.P.Status {
		case store.PayUnmatched:
			open = append(open, row)
		case store.PayRefunded, store.PayIgnored:
			done = append(done, row)
		}
	}
	// A payment also counts as handled once assigned; show those with "applied" only in the ledger.
	p.Data["Open"], p.Data["Done"], p.Data["Accounts"], p.Data["Pkgs"] = open, done, accts, pkgs
	p.Data["Figs"] = []listFig{{K: "Waiting", V: len(open), S: "payments to decide", Tone: "warn", AlertAt: 1}, {K: "Decided", V: len(done), S: "refunded or ignored"}}
	p.Data["Empty"] = listEmpty{None: "Nothing waiting: every payment found its house"}
	s.render(w, "admin_unmatched", p)
}

func (s *Server) adminUnmatchedAssign(w http.ResponseWriter, r *http.Request) {
	key, acct, pkg, note := r.PostFormValue("key"), r.PostFormValue("account"), r.PostFormValue("package"), r.PostFormValue("note")
	lower := r.PostFormValue("lower")
	if lower != billing.AssignSwitchPlan && lower != billing.AssignAddTime {
		lower = billing.AssignRefuseLower
	}
	err := s.svc.AssignPaymentOpts(r.Context(), key, acct, pkg, note, billing.AssignOpts{Lower: lower, AcceptDuplicate: r.PostFormValue("dup") == "1"})
	var dup *billing.DuplicateError
	if errors.As(err, &dup) {
		// The account has a "Mark paid" payment of the same amount: this may be
		// that money. Ask before crediting it a second time.
		p := s.page(r, "unmatched")
		p.Data["Key"], p.Data["Account"], p.Data["Package"], p.Data["Note"], p.Data["Lower"] = key, acct, pkg, note, lower
		p.Data["Manual"], p.Data["DupNote"] = dup.ManualKey, billing.ManualDupNote
		w.WriteHeader(http.StatusConflict)
		s.render(w, "admin_assign_dup", p)
		return
	}
	if errors.Is(err, billing.ErrLowerPlan) {
		// Do not downgrade silently: ask which way the admin wants it.
		a, _ := s.svc.GetAccount(acct)
		var cur, want store.Package
		s.st.View(func(d *store.Data) { cur, want = d.Packages[a.PackageID], d.Packages[pkg] })
		p := s.page(r, "unmatched")
		p.Data["Key"], p.Data["Account"], p.Data["Package"], p.Data["Note"], p.Data["Dup"] = key, acct, pkg, note, r.PostFormValue("dup")
		p.Data["Flat"], p.Data["Cur"], p.Data["Want"], p.Data["Expires"] = a.Flat, cur, want, a.ExpiresAt
		w.WriteHeader(http.StatusConflict)
		s.render(w, "admin_assign_lower", p)
		return
	}
	s.back(w, r, payTabHref("unmatched"), msgOr(err, "Payment assigned and applied"))
}

func (s *Server) adminUnmatchedResolve(w http.ResponseWriter, r *http.Request) {
	err := s.svc.ResolvePayment(r.PostFormValue("key"), r.PostFormValue("status"), r.PostFormValue("note"))
	s.back(w, r, payTabHref("unmatched"), msgOr(err, "Marked "+r.PostFormValue("status")))
}

// ---- orders, packages, vouchers ----------------------------------------------------------

func (s *Server) adminOrders(w http.ResponseWriter, r *http.Request) {
	p := s.page(r, "orders")
	sc := s.scopeOf(r)
	s.st.View(func(d *store.Data) {
		var o []store.Order
		for _, x := range d.OrderList() {
			if sc.Has(x.SiteID) {
				o = append(o, x)
			}
		}
		if len(o) > 300 {
			o = o[:300]
		}
		p.Data["Orders"] = o
		p.Data["PkgMap"] = d.Packages
		p.Data["AcctMap"] = d.Accounts
	})
	p.Data["Empty"] = listEmpty{None: "No orders yet"}
	s.render(w, "admin_orders", p)
}

func (s *Server) adminMarkPaid(w http.ResponseWriter, r *http.Request) {
	id := r.PostFormValue("id")
	err := s.svc.CompleteOrder(r.Context(), id, "MANUAL-"+strings.ToUpper(id))
	s.back(w, r, payTabHref("orders"), msgOr(err, "Order marked paid"))
}
