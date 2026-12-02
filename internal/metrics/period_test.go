package metrics

import "testing"

func TestParsePeriod(t *testing.T) {
	cases := []struct {
		v      string
		def    Period
		accept []string
		want   Period
		ok     bool
	}{
		{"", Period7d, nil, Period7d, true},
		{"24h", PeriodToday, []string{Spell24h, Spell7d}, PeriodToday, true},
		{"today", PeriodToday, []string{Spell24h, Spell7d}, PeriodToday, false},
		{"7d", PeriodToday, []string{Spell24h, Spell7d}, Period7d, true},
		{"month", Period7d, []string{SpellMonth}, PeriodMonth, true},
		{"30d", Period7d, []string{SpellToday}, Period7d, false},
		{"1y", PeriodToday, []string{"1y"}, PeriodToday, false}, // not a spelling at all
	}
	for _, c := range cases {
		got, ok := ParsePeriod(c.v, c.def, c.accept...)
		if got != c.want || ok != c.ok {
			t.Errorf("ParsePeriod(%q, %q, %v) = %q %v, want %q %v", c.v, c.def, c.accept, got, ok, c.want, c.ok)
		}
	}
}
