package acs

import (
	"errors"
	"strings"
	"testing"

	"ispbill/internal/store"
)

// A Wi-Fi name and password typed when the ONU is bound to the house are saved (password sealed) before any box has
// reported in, and go to the box over TR-069 when it first checks in and is linked.
func TestSaveHomeWiFiBeforeFirstCheckIn(t *testing.T) {
	f := newFixture(t)
	if err := f.svc.SaveHomeWiFi("op", "1.2.3.4", "a1", "Early Net", "short"); err == nil {
		t.Fatal("a short password was accepted")
	}
	if err := f.svc.SaveHomeWiFi("op", "1.2.3.4", "nope", "Early Net", "earlypass99"); !errors.Is(err, ErrNoAccount) {
		t.Fatalf("unknown house: %v", err)
	}
	if err := f.svc.SaveHomeWiFi("op", "1.2.3.4", "a1", "Early Net", "earlypass99"); err != nil {
		t.Fatal(err)
	}
	f.st.View(func(d *store.Data) {
		w := d.Accounts["a1"].HomeWiFi
		if !w.Set || !w.Same || w.SSID != "Early Net" || w.PassEnc == "" || strings.Contains(w.PassEnc, "earlypass99") {
			t.Fatalf("saved wifi: %+v", w)
		}
	})
	c := newZTE(t, f, "SNEARLY", "10.6.3.30")
	setupLinked(t, c)
	eventually(t, "wifi pushed", func() bool {
		return c.get(c.wlan("1")+"SSID") == "Early Net" && c.get(c.wlan("1")+"PreSharedKey.1.KeyPassphrase") == "earlypass99"
	})
}
