package web

import (
	"net/url"
	"strings"
)

// The shared layout of a list page (templates/admin_list.html): after the lead row and the page's tabs come a strip of
// short figures, one filter row and the table card with its empty state. A handler fills these; the partials draw them.
// Every filter is a GET parameter and every control a link or a form field, so the row works without script.

// listFig is one tile of the figures strip. S is an optional short caption; Tone "bad" or "warn" colours the number.
type listFig struct {
	K       string
	V       any
	S       string
	Href    string
	Tone    string
	AlertAt int    // with Tone, the colour applies only from this number up (0: always)
	Key     string // data-stat, for a figure a script refreshes
}

// Toned is the tone to draw: none while the number is under AlertAt.
func (f listFig) Toned() string {
	if n, ok := f.V.(int); ok && n < f.AlertAt {
		return ""
	}
	return f.Tone
}

// listParam is one GET parameter. A slice of them keeps the order they are written in the address.
type listParam struct{ Name, Value string }

// listHref is path with the parameters that have a value, in the order given.
func listHref(path string, params ...listParam) string {
	var parts []string
	for _, p := range params {
		if p.Value != "" {
			parts = append(parts, url.QueryEscape(p.Name)+"="+url.QueryEscape(p.Value))
		}
	}
	if len(parts) == 0 {
		return path
	}
	return path + "?" + strings.Join(parts, "&")
}

// listChip is one status chip. N is drawn only when HasN.
type listChip struct {
	Label, Href string
	N           int
	HasN, On    bool
}

type listOption struct{ Value, Label string }

// listSelect is one control of the filter popover: a select of Options (with "All" first), or a date field when
// Date is set.
type listSelect struct {
	Name, Label, Value string
	Options            []listOption
	Date               bool
	Chip               bool // the value is what a chosen chip stands for: not counted on the filter button
}

// listBar is the filter row: status chips, the search box and the popover with the rest of the page's filters.
type listBar struct {
	NoSearch           bool        // the page has no q parameter
	Action             string      // the page's path, the form's action
	Keep               []listParam // parameters the form carries along (tab, the chosen chip)
	ChipsLabel         string
	Chips              []listChip
	Q                  string
	Placeholder, Label string // of the search box
	ClearSearch        string // the address without q
	Selects            []listSelect
	ClearSelects       string // the address without the popover's filters
}

// Active is how many of the popover's filters are set: the badge on its button.
func (b listBar) Active() int {
	n := 0
	for _, s := range b.Selects {
		if s.Value != "" && !s.Chip {
			n++
		}
	}
	return n
}

// listEmpty is the empty state inside the table card. Nothing at all: "No X yet". A filter that matches nothing:
// "Nothing matches" and a "Clear all" link that drops the chip, the search and the popover's filters. Add is the page's add button, nil for a read-only role.
type listEmpty struct {
	None  string // "No subscribers yet"
	Clear string // set when a filter is active: the address without any filter
	Add   *heroAct
}
