package web_test

import (
	"net/url"
	"regexp"
	"strings"
	"testing"
)

// Installing an ONU at a house can carry the house's Wi-Fi name and password: they are saved on the house (the
// password sealed) and sent to the box over TR-069 once it reports in. A bad value stops the install.
func TestInstallONUCapturesWiFi(t *testing.T) {
	a := newONUApp(t)
	a.adminPost(t, "/admin/accounts/create", url.Values{"flat": {"Flat 5C"}, "mac": {mac1}})
	acct := a.account(t, "Flat 5C")
	loc := a.adminPost(t, "/admin/equipment/save", url.Values{"kind": {"ont"}, "serial": {"ztegc0ffee55"}, "mac": {"aa:bb:cc:dd:ee:55"}, "model": {"F601"}})
	m := regexp.MustCompile(`equipment/view\?id=([0-9a-f]+)`).FindStringSubmatch(loc)
	if m == nil {
		t.Fatal(loc)
	}
	eid := m[1]

	// a password that is too short: nothing is installed and nothing is saved
	if l := a.adminPost(t, "/admin/equipment/assign", url.Values{"id": {eid}, "account": {acct.ID}, "old": {"returned"}, "wifi_ssid": {"Home 5C"}, "wifi_password": {"short"}}); !strings.Contains(l, "Error") {
		t.Fatalf("a short Wi-Fi password was accepted: %s", l)
	}
	if got := a.account(t, "Flat 5C"); got.HomeWiFi.Set {
		t.Fatal("wifi saved from a refused install")
	}

	if l := a.adminPost(t, "/admin/equipment/assign", url.Values{"id": {eid}, "account": {acct.ID}, "old": {"returned"}, "wifi_ssid": {"Home 5C"}, "wifi_password": {"homepass-55"}}); strings.Contains(l, "Error") {
		t.Fatal(l)
	}
	w := a.account(t, "Flat 5C").HomeWiFi
	if !w.Set || w.SSID != "Home 5C" || w.PassEnc == "" || strings.Contains(w.PassEnc, "homepass-55") {
		t.Fatalf("saved wifi: %+v", w)
	}
}
