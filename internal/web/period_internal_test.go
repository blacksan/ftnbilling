package web

import (
	"net/http/httptest"
	"testing"

	"ispbill/internal/metrics"
)

// Every period selector keeps the values and default it had before the readers were merged into
// metrics.ParsePeriod (the Android app 0.5.0 sends today/7d/30d for availability, 24h/7d/30d for QoE).
func TestPeriodSelectorsKeepTheirValues(t *testing.T) {
	const bad = metrics.Period("")
	cases := []struct {
		in                    string
		page, panel, apiAvail metrics.Period // bad = 400
	}{
		{"", metrics.PeriodToday, metrics.Period7d, metrics.PeriodToday},
		{"today", metrics.PeriodToday, metrics.PeriodToday, metrics.PeriodToday},
		{"24h", metrics.PeriodToday, metrics.Period7d, metrics.PeriodToday},
		{"7d", metrics.Period7d, metrics.Period7d, metrics.Period7d},
		{"30d", metrics.Period30d, metrics.Period30d, metrics.Period30d},
		{"month", metrics.PeriodMonth, metrics.Period7d, bad},
		{"1y", metrics.PeriodToday, metrics.Period7d, bad},
		{"TODAY", metrics.PeriodToday, metrics.Period7d, bad},
	}
	for _, c := range cases {
		r := httptest.NewRequest("GET", "/x?period="+c.in, nil)
		if got := pagePeriod(r); got != c.page {
			t.Errorf("metrics page %q: %q, want %q", c.in, got, c.page)
		}
		if got := availPeriodOf(c.in); got != c.panel {
			t.Errorf("uptime panel %q: %q, want %q", c.in, got, c.panel)
		}
		w := httptest.NewRecorder()
		got, ok := availPeriod(w, r)
		if c.apiAvail == bad {
			if ok || w.Code != 400 {
				t.Errorf("availability API %q: accepted as %q (%d)", c.in, got, w.Code)
			}
		} else if !ok || got != c.apiAvail {
			t.Errorf("availability API %q: %q %v, want %q", c.in, got, ok, c.apiAvail)
		}
	}
}
