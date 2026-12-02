package metrics

import (
	"strings"
	"testing"
	"time"
)

// Every time label on the charts is 24-hour, in EAT, whatever the server's zone: hourly buckets too.
func TestChartTimeLayoutsAre24HourEAT(t *testing.T) {
	for _, tier := range []Tier{T5, TH} {
		lay := XLayout(tier, "")
		if !strings.Contains(lay, "15:04") {
			t.Errorf("tier %v layout %q is not HH:mm", tier, lay)
		}
		got := time.Date(2026, 12, 1, 15, 5, 0, 0, time.UTC).In(EAT).Format(lay)
		if !strings.Contains(got, "18:05") {
			t.Errorf("tier %v: 15:05 UTC shows as %q, want 18:05 EAT", tier, got)
		}
	}
}
