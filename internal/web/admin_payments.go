package web

import (
	"errors"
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
			switch {
			case pay.Status == store.PayUnmatched:
				pc["unmatched"]++
			case pay.Status == store.PayRefunded:
				pc["refunded"]++
			}
			switch {
			case billing.MethodMatches("mpesa", pay.Method):
				pc["mpesa"]++
			case pay.Method == "cash" || pay.Method == "voucher":
				pc[pay.Method]++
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
	p.Data["PToday"], p.Data["PWeek"], p.Data["PMonth"], p.Data["PShare"], p.Data["PCnt"], p.Data["PTab"] = pToday, pWeek, pMonth, share, pc, ptab
	p.Data["Rows"], p.Data["Status"], p.Data["F"], p.Data["Tot"] = out, form.Status, form, tot
	p.Data["Methods"], p.Data["Total"], p.Data["Limit"] = s.paymentMethods(), len(rows), limit
	p.Data["Query"] = r.URL.RawQuery
	s.render(w, "admin_payments", p)
}

func csvSafe(v string) string {
	if v != "" && strings.ContainsRune("=+-@\t\r", rune(v[0])) {
		return "'" + v
	}
	return v
}

func (s *Server) adminPaymentsCSV(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="payments-ledger.csv"`)
	f, _ := s.payFilter(r)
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
	s.render(w, "admin_orders", p)
}

func (s *Server) adminMarkPaid(w http.ResponseWriter, r *http.Request) {
	id := r.PostFormValue("id")
	err := s.svc.CompleteOrder(r.Context(), id, "MANUAL-"+strings.ToUpper(id))
	s.back(w, r, payTabHref("orders"), msgOr(err, "Order marked paid"))
}
