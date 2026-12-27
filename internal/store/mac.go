package store

import (
	"errors"
	"strconv"
	"strings"
)

// ErrDuplicateMAC means a change would put one MAC address on more than one
// open account. A MAC is unique across all buildings among open accounts
// (closed accounts do not count; accounts flagged MACConflict are excluded
// until somebody fixes them). Update returns it before and instead of writing,
// and the Postgres backend maps its unique index to it.
var ErrDuplicateMAC = errors.New("that MAC address already belongs to another account")

// ErrBadMAC is returned for text that is not a unicast MAC address.
var ErrBadMAC = errors.New("enter the ONT WAN MAC address like AA:BB:CC:DD:EE:FF")

// CanonMAC returns the upper-case colon form AA:BB:CC:DD:EE:FF of any
// spelling of a 12-digit MAC (colons, dashes, dots, spaces or none). It does
// not judge the address: multicast and all-zero values pass. ok is false when
// s is not 12 hex digits; callers then keep the text as it was.
//
// Separators are exactly ':', '-', '.' and the ASCII space, no other
// whitespace; migration 0004 strips the same set (`[-:. ]`) and a test runs
// the same vectors through both.
func CanonMAC(s string) (string, bool) {
	s = strings.ToUpper(s)
	s = strings.NewReplacer(":", "", "-", "", ".", "", " ", "").Replace(s)
	if len(s) != 12 {
		return "", false
	}
	for _, c := range s {
		if !(c >= '0' && c <= '9' || c >= 'A' && c <= 'F') {
			return "", false
		}
	}
	var b strings.Builder
	for i := 0; i < 12; i += 2 {
		if i > 0 {
			b.WriteByte(':')
		}
		b.WriteString(s[i : i+2])
	}
	return b.String(), true
}

// NormalizeMAC accepts AA:BB:CC:DD:EE:FF, AA-BB-..., aabb.ccdd.eeff or
// aabbccddeeff and returns the upper-case colon form. Multicast and all-zero
// addresses are refused.
func NormalizeMAC(s string) (string, error) {
	m, ok := CanonMAC(strings.TrimSpace(s))
	if !ok {
		return "", ErrBadMAC
	}
	switch m[1] {
	case '1', '3', '5', '7', '9', 'B', 'D', 'F':
		return "", ErrBadMAC // multicast
	}
	if m == "00:00:00:00:00:00" {
		return "", ErrBadMAC
	}
	return m, nil
}

// Refusals the database (or Update's own checks) make for rows that break an
// integrity rule. They all mean "your change was wrong, nothing was written";
// none of them is an outage.
var (
	// ErrDuplicateEquipmentMAC: two live (not retired) equipment items would
	// have the same MAC.
	ErrDuplicateEquipmentMAC = errors.New("another equipment item already has that MAC address")
	// ErrDuplicateUsername: two users would have the same name (any letter case).
	ErrDuplicateUsername = errors.New("that user name is already taken")
	// ErrDuplicateToken: an access or refresh token hash is already in use.
	ErrDuplicateToken = errors.New("that token is already in use")
	// ErrBadAccessMode: a building's access mode is not ipoe.
	ErrBadAccessMode = errors.New("the router access mode must be ipoe")
)

// Apartment rules (format 8).
var (
	// ErrDuplicateUnit: two open accounts of one apartment would have the same unit.
	ErrDuplicateUnit = errors.New("another open account in this apartment already has that house number")
	// ErrDuplicateApartment: two apartments would have the same name (any letter case).
	ErrDuplicateApartment = errors.New("an apartment with that name already exists")
	// ErrBadApartmentLink: an apartment router link points at an apartment or router that does not exist.
	ErrBadApartmentLink = errors.New("an apartment link points at an apartment or router that does not exist")
)

// WANMACWindow is how far past its label MAC an ONU's WAN MACs go: a V-SOL ONU uses label+1 and label+2, one per WAN.
const WANMACWindow = 2

// IsWANMACOf reports whether mac is the label MAC of an ONU or one its WANs use (label+1, label+2).
func IsWANMACOf(label, mac string) bool {
	l, ok1 := CanonMAC(label)
	m, ok2 := CanonMAC(mac)
	if !ok1 || !ok2 {
		return false
	}
	a, err1 := strconv.ParseUint(strings.ReplaceAll(l, ":", ""), 16, 64)
	b, err2 := strconv.ParseUint(strings.ReplaceAll(m, ":", ""), 16, 64)
	return err1 == nil && err2 == nil && b >= a && b-a <= WANMACWindow
}
