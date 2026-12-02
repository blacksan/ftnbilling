package metrics

import ()

// XLayout picks the x label layout for a tier and period.
func XLayout(t Tier, p Period) string {
	switch {
	case t == T5:
		return "15:04"
	case t == TH:
		return "Mon 15:04"
	}
	return "2 Jan"
}
