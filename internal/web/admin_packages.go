package web

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"ispbill/internal/billing"
	"ispbill/internal/store"
)

func (s *Server) adminPackages(w http.ResponseWriter, r *http.Request) {
	p := s.page(r, "packages")
	tab := r.URL.Query().Get("tab")
	if tab == "" {
		tab = "all"
	}
	cnt := map[string]int{}
	subs := map[string]int{}
	var shown []store.Package
	var active, disabled, subTotal int
	now := s.svc.Now()
	s.st.View(func(d *store.Data) {
		for _, a := range d.Accounts {
			if a.PackageID != "" && billing.AccountState(a, now) == "active" {
				subs[a.PackageID]++
				subTotal++
			}
		}
		for _, pk := range d.PackageList() {
			if pk.Deleted {
				continue
			}
			quick := pk.DurationMin < 28*24*60
			kinds := []string{"all"}
			if pk.Disabled {
				disabled++
				kinds = append(kinds, "disabled")
			} else {
				active++
			}
			if quick {
				kinds = append(kinds, "quick")
			} else {
				kinds = append(kinds, "monthly")
			}
			match := false
			for _, k := range kinds {
				cnt[k]++
				match = match || k == tab
			}
			if match {
				shown = append(shown, pk)
			}
		}
	})
	p.Data["Pkgs"], p.Data["PSubMap"] = shown, subs
	p.Data["Figs"] = []listFig{
		{K: "Plans", V: cnt["all"]},
		{K: "Active", V: active, S: "on the payment page"},
		{K: "Disabled", V: disabled, Tone: "warn", AlertAt: 1},
		{K: "Subscribers", V: subTotal, S: "on a plan now"},
	}
	const path = "/admin/packages"
	bar := listBar{Action: path, NoSearch: true, ChipsLabel: "Plan filter"}
	for _, c := range [][2]string{{"all", "All"}, {"quick", "Quick passes"}, {"monthly", "Monthly"}, {"disabled", "Disabled"}} {
		bar.Chips = append(bar.Chips, listChip{Label: c[1], Href: listHref(path, listParam{"tab", c[0]}), N: cnt[c[0]], HasN: true, On: c[0] == tab})
	}
	empty := listEmpty{None: "No plans yet"}
	if cnt["all"] > 0 && tab != "all" {
		empty.Clear = path
	}
	if p.CanWrite {
		empty.Add = &heroAct{Label: "New plan", Href: "#new"}
	}
	p.Data["Bar"], p.Data["Empty"] = bar, empty
	s.render(w, "admin_packages", p)
}

func (s *Server) adminSavePackage(w http.ResponseWriter, r *http.Request) {
	atoi := func(k string) int { n, _ := strconv.Atoi(strings.TrimSpace(r.PostFormValue(k))); return n }
	pkg := store.Package{
		ID: r.PostFormValue("id"), Name: strings.TrimSpace(r.PostFormValue("name")),
		DurationMin: atoi("duration"), SpeedMbps: atoi("speed"), PriceKES: atoi("price"),
		Disabled: r.PostFormValue("disabled") == "1",
	}
	_, err := s.svc.SavePackage(r.Context(), pkg)
	s.back(w, r, "/admin/packages", msgOr(err, "Plan saved"))
}

func (s *Server) adminVouchers(w http.ResponseWriter, r *http.Request) {
	p := s.page(r, "vouchers")
	sc := s.scopeOf(r)
	s.st.View(func(d *store.Data) {
		var v []store.Voucher
		for _, x := range d.VoucherList() {
			// A voucher for "any building" shows in every view.
			if x.SiteID == "" || sc.Has(x.SiteID) {
				v = append(v, x)
			}
		}
		if len(v) > 500 {
			v = v[:500]
		}
		p.Data["Vouchers"] = v
		p.Data["SeeCodes"] = p.CanWrite // viewers get masked codes: an unused code is prepaid value
		p.Data["Pkgs"] = d.PackageList()
		p.Data["PkgMap"] = d.Packages
	})
	empty := listEmpty{None: "No vouchers yet"}
	if p.CanWrite {
		empty.Add = &heroAct{Label: "Make vouchers", Href: "#d-vouchers"}
	}
	p.Data["Empty"] = empty
	s.render(w, "admin_vouchers", p)
}

func (s *Server) adminGenVouchers(w http.ResponseWriter, r *http.Request) {
	n, _ := strconv.Atoi(r.PostFormValue("count"))
	batch, _, err := s.svc.GenerateVouchers(r.PostFormValue("package"), strings.TrimSpace(r.PostFormValue("site")), n)
	if err != nil {
		s.back(w, r, payTabHref("vouchers"), "Error: "+err.Error())
		return
	}
	http.Redirect(w, r, "/admin/vouchers/print?batch="+batch, http.StatusSeeOther)
}

func (s *Server) adminPrintVouchers(w http.ResponseWriter, r *http.Request) {
	batch := r.URL.Query().Get("batch")
	var list []store.Voucher
	pkgs := map[string]store.Package{}
	s.st.View(func(d *store.Data) {
		for _, v := range d.VoucherList() {
			if v.Batch == batch && !v.Used {
				list = append(list, v)
			}
		}
		for k, v := range d.Packages {
			pkgs[k] = v
		}
	})
	if u, ok := userOf(r); ok {
		s.authn.AuditNow(u.Username, realIP(r), fmt.Sprintf("voucher sheet printed: batch %s, %d unused codes", batch, len(list)))
	}
	s.render(w, "admin_print", map[string]any{"Brand": s.cfg.BrandName, "Vouchers": list, "Pkgs": pkgs, "Batch": batch, "Support": s.live().SupportPhone})
}

func (s *Server) adminDeletePackage(w http.ResponseWriter, r *http.Request) {
	s.back(w, r, "/admin/packages", msgOr(s.svc.DeletePackage(r.Context(), r.PostFormValue("id")), "Package deleted"))
}
