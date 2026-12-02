package web

import (
	"encoding/json"
	"strconv"
	"strings"

	"ispbill/internal/store"
)

// houseNo is the house number as the team reads it: a leading "Flat " is
// dropped, so a house stored as "Flat 1A" shows as "1A". The stored text is
// never changed.
func houseNo(unit string) string {
	u := strings.TrimSpace(unit)
	if len(u) > 5 && strings.EqualFold(u[:5], "flat ") {
		u = strings.TrimSpace(u[5:])
	}
	return u
}

// houseLabel is "House 1A" ("" when the account has no house number).
func houseLabel(unit string) string {
	if n := houseNo(unit); n != "" {
		return "House " + n
	}
	return ""
}

// kindName is the equipment kind in words: the key "ont" is shown as ONU.
func kindName(k string) string {
	switch k {
	case store.KindONT:
		return "ONU"
	case store.KindOLT:
		return "OLT"
	case "":
		return ""
	}
	return strings.ToUpper(k[:1]) + strings.ReplaceAll(k[1:], "_", " ")
}

// aptHouse writes "Apartment · House N" for an account.
func aptHouse(apt string, a store.Account) string {
	parts := []string{}
	if apt != "" {
		parts = append(parts, apt)
	}
	if h := houseLabel(a.Unit); h != "" {
		parts = append(parts, h)
	} else if h := houseLabel(a.Flat); h != "" {
		parts = append(parts, h)
	}
	return strings.Join(parts, " · ")
}

func itoa(n int) string { b, _ := json.Marshal(n); return string(b) }

// groupInt writes n with thousands separators: 115448 -> "115,448".
func groupInt(n int) string {
	s := strconv.Itoa(n)
	neg := strings.HasPrefix(s, "-")
	if neg {
		s = s[1:]
	}
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	if neg {
		s = "-" + s
	}
	return s
}

// displayPhone shows a Kenyan number as "0712 345 678" whatever way it is
// stored (254712345678, +254712345678, 0712345678). Anything else comes back
// unchanged. Stored values are never rewritten.
func displayPhone(p string) string {
	d := strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, p)
	switch {
	case len(d) == 12 && strings.HasPrefix(d, "254"):
		d = "0" + d[3:]
	case len(d) == 9 && (d[0] == '7' || d[0] == '1'):
		d = "0" + d
	}
	if len(d) != 10 || d[0] != '0' {
		return p
	}
	return d[:4] + " " + d[4:7] + " " + d[7:]
}

// payMethodName turns a payment method code into the words the team uses.
func payMethodName(m string) string {
	switch m {
	case "mpesa-c2b":
		return "M-Pesa Paybill"
	case "mpesa-stk":
		return "M-Pesa prompt"
	case "mpesa-manual":
		return "M-Pesa (recorded by hand)"
	case "mpesa":
		return "M-Pesa"
	case "cash":
		return "Cash"
	case "voucher":
		return "Voucher"
	case "":
		return ""
	}
	return strings.ToUpper(m[:1]) + strings.ReplaceAll(m[1:], "-", " ")
}
