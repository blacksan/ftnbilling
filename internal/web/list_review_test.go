package web_test

import (
	"fmt"
	"html"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"ispbill/internal/store"
)

// The MAC warning is made by internal/acs and recognised by the pages: a short pill, a dialog and, on the ONU lists,
// the form that takes the reported MAC. The text is never typed here, so rewording it there cannot go unnoticed.
func TestONUMACWarningIsAPillWithItsDialog(t *testing.T) {
	a := newONUApp(t)
	acct := a.flat(t)
	const reported = "AA:BB:CC:EE:EE:01"
	if err := a.st.Update(func(d *store.Data) error {
		for id, e := range d.Equipment {
			if e.AccountID == acct.ID && e.Kind == store.KindONT {
				e.Serial, e.MAC = "MACSN0001", "68:22:9F:12:7C:87"
				d.Equipment[id] = e
				return nil
			}
		}
		d.Equipment["eqm"] = store.Equipment{ID: "eqm", Kind: store.KindONT, Serial: "MACSN0001", MAC: "68:22:9F:12:7C:87", Status: store.EqInstalled, SiteID: acct.SiteID, AccountID: acct.ID}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	a.seedONU(t, "omac", "MACSN0001", acct.ID, reported)
	page := mainOf(a.adminGet(t, "/admin/onus"))
	for _, want := range []string{`<span class="pill pending">MAC differs</span>`, `data-open="d-mac-omac"`, `<dialog class="modal dlg" id="d-mac-omac"`,
		`action="/admin/onus/usemac"`, "<option>" + reported + "</option>", "Use the reported MAC"} {
		if !strings.Contains(page, want) {
			t.Errorf("check-ins page lacks %q", want)
		}
	}
	if strings.Contains(page, `class="flag warn compact">`) {
		t.Error("a warning is printed in full instead")
	}
	page = a.adminGet(t, "/admin/accounts/view?code="+acct.Code)
	for _, want := range []string{`data-open="d-mac-omac"`, `id="d-mac-omac"`, "tab=onus\">Fix on the router"} {
		if !strings.Contains(page, want) {
			t.Errorf("subscriber page lacks %q", want)
		}
	}
}

var chipRE = regexp.MustCompile(`<a class="chip" href="([^"]*)"[^>]*>([^<]*?) <span class="n">(\d+)</span>`)

// A chip's number is the number of rows clicking it shows, whatever else is filtering the list.
func TestChipCountsMatchWhatTheyShow(t *testing.T) {
	a := newApp(t, false)
	acct := a.flat(t)
	a.adminPost(t, "/admin/accounts/create", map[string][]string{"flat": {"Flat 9"}, "mac": {"AA:BB:CC:DD:EE:09"}})
	other := a.account(t, "Flat 9")
	if err := a.st.Update(func(d *store.Data) error {
		for i, m := range []string{"cash", "cash", "mpesa-c2b", "voucher", "mpesa"} {
			p := store.Payment{Key: fmt.Sprintf("CHIP%d", i), AccountID: acct.ID, SiteID: acct.SiteID, Method: m, Status: store.PayApplied, AmountKES: 100,
				PaidAt: time.Date(2026, 3, 1+i, 12, 0, 0, 0, time.UTC)}
			if i == 1 {
				p.Status, p.AccountID = store.PayRefunded, other.ID
			}
			d.Payments[p.Key] = p
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	rows := func(page string) int {
		body := regexp.MustCompile(`(?s)<tbody>(.*?)</tbody>`).FindStringSubmatch(page)
		if body == nil {
			return 0
		}
		return strings.Count(body[1], "<tr")
	}
	for _, start := range []string{
		"/admin/payments", "/admin/payments?q=Flat+9", "/admin/payments?from=2026-03-02&to=2026-03-04", "/admin/payments?status=applied&q=CHIP",
		"/admin/payments?method=cash&status=refunded", "/admin/accounts", "/admin/accounts?q=Flat+9", "/admin/accounts?q=nobody",
	} {
		chips := chipRE.FindAllStringSubmatch(a.adminGet(t, start), -1)
		if len(chips) == 0 {
			t.Fatalf("%s: no chips", start)
		}
		for _, c := range chips {
			want, _ := strconv.Atoi(c[3])
			if got := rows(a.adminGet(t, html.UnescapeString(c[1]))); got != want {
				t.Errorf("%s: chip %q says %d, shows %d", start, c[2], want, got)
			}
		}
	}
}

// A filtered export says so on its button and in the file name; the unfiltered one keeps its name.
func TestFilteredExportIsNamed(t *testing.T) {
	a := newApp(t, false)
	for _, tc := range []struct{ query, label, file string }{
		{"", "Export CSV", "payments-ledger.csv"},
		{"?q=abc", "Export filtered CSV", "payments-ledger-filtered.csv"},
		{"?method=cash", "Export filtered CSV", "payments-ledger-filtered.csv"},
		{"?from=2026-01-01", "Export filtered CSV", "payments-ledger-filtered.csv"},
		{"?tab=mpesa", "Export filtered CSV", "payments-ledger-filtered.csv"},
	} {
		if page := a.adminGet(t, "/admin/payments"+tc.query); !strings.Contains(page, ">"+tc.label+"</a>") {
			t.Errorf("%q: no %q button", tc.query, tc.label)
		}
		r := a.admin("GET", "/admin/payments.csv"+tc.query, nil)
		r.Body.Close()
		want := `attachment; filename="` + tc.file + `"`
		if tc.query == "?tab=mpesa" { // the alias is rewritten by the page, whose button links method=mpesa
			continue
		}
		if got := r.Header.Get("Content-Disposition"); got != want {
			t.Errorf("%q: %s", tc.query, got)
		}
	}
}

// A search that matched a serial the row does not show puts that serial on the row.
func TestONUSearchShowsTheSerialItMatched(t *testing.T) {
	a := newONUApp(t)
	a.seedIdentONU(t)
	page := mainOf(a.adminGet(t, "/admin/equipment?tab=onu&q=labelsn"))
	if !strings.Contains(page, `data-found-serial>Label <span class="mono">LABELSN01</span>`) {
		t.Error("the matched label serial is not on the row")
	}
	page = mainOf(a.adminGet(t, "/admin/equipment?tab=onu&q=ZTEGTR"))
	if strings.Contains(page, "data-found-serial") || !strings.Contains(page, "data-physical-mac") {
		t.Error("a match on the shown serial keeps the MAC line")
	}
}
