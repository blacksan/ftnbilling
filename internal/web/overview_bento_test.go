package web_test

import (
	"regexp"
	"strings"
	"testing"
)

// The admin shell has one account control, at the foot of the side rail (avatar, name and role, the
// rail toggle, then settings), and the header pill no longer carries an avatar or the theme switch.
func TestShellRailAccountChip(t *testing.T) {
	a := newApp(t, false)
	page := a.adminGet(t, "/admin/accounts")
	for _, want := range []string{`<nav class="side" id="side" aria-label="Main">`, `class="acct"`, `popovertarget="acct-menu"`, `data-rail-pin aria-expanded="true"`,
		`id="acct-menu" popover`, `action="/admin/logout"`, `data-theme-btn`, `aria-label="Settings"`} {
		if !strings.Contains(page, want) {
			t.Errorf("shell lacks %q", want)
		}
	}
	chip := page[strings.Index(page, `class="acct"`):]
	if p, g := strings.Index(chip, "data-rail-pin"), strings.Index(chip, `class="gear`); p < 0 || g < p {
		t.Error("the rail toggle comes before the settings button in the account chip")
	}
	top := page[strings.Index(page, `<header class="top">`):strings.Index(page, `</header>`)]
	for _, no := range []string{"avatar", "theme-btn", "data-theme-btn", "logout"} {
		if strings.Contains(top, no) {
			t.Errorf("the header still carries %q", no)
		}
	}
	if strings.Count(page, `class="av"`) != 1 {
		t.Error("want exactly one avatar")
	}
}

// The Overview: a greeting without a "things need you" count, the Today / Money / Network switch and
// the bento cards; ?view= picks the view that is shown and the others stay in the page, hidden.
func TestOverviewBentoViews(t *testing.T) {
	a := newApp(t, false)
	page := a.adminGet(t, "/admin")
	if !regexp.MustCompile(`<h1>Good (morning|afternoon|evening), <mark>`).MatchString(page) || strings.Contains(page, "need you") {
		t.Error("greeting")
	}
	for _, want := range []string{`aria-label="Overview views"`, `href="/admin?view=money" data-ov-view="money"`, `data-ov-view="today" aria-current="page"`,
		`class="bc c-rev"`, `class="bc c-thr"`, `class="bc c-houses half"`, `class="bc c-rt half"`, `class="bc c-today"`, `class="bc c-lat half"`,
		`class="bc c-next half"`, `class="bc c-mix"`, `id="ov-today" data-ov="today" aria-label="Today">`, `id="ov-money" data-ov="money" aria-label="Money" hidden>`,
		`data-open="addcustomer"`, `data-open="addrouter"`, "See payments"} {
		if !strings.Contains(page, want) {
			t.Errorf("overview lacks %q", want)
		}
	}
	m := a.adminGet(t, "/admin?view=money")
	if !strings.Contains(m, `id="ov-money" data-ov="money" aria-label="Money">`) || !strings.Contains(m, `id="ov-today" data-ov="today" aria-label="Today" hidden>`) {
		t.Error("?view=money does not show the Money view")
	}
	if !strings.Contains(a.adminGet(t, "/admin?view=nonsense"), `id="ov-today" data-ov="today" aria-label="Today">`) {
		t.Error("an unknown view falls back to Today")
	}
	// The Today view's own cards carry no inline style. (The Money and Network views reuse the older
	// charts, which do, and which only draw once a router has reported, so they are left out here.)
	today := page[strings.Index(page, `id="ov-today"`):strings.Index(page, `id="ov-money"`)]
	if strings.Contains(today, ` style="`) {
		t.Error("the Today view carries an inline style attribute")
	}
}
