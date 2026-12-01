package web_test

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"ispbill/internal/config"
	"ispbill/internal/store"
)

// get visits path with a Host and a visitor address (as Caddy passes them on).
func (c *captive) get(t *testing.T, path, host, from string) (*http.Response, string) {
	t.Helper()
	req, _ := http.NewRequest("GET", c.ts.URL+path, nil)
	req.Host = host
	req.Header.Set("X-Forwarded-For", from)
	r, err := c.cl.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(r.Body)
	r.Body.Close()
	return r, string(b)
}

func groupKES(n int) string {
	s := fmt.Sprint(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return "KES " + s
}

// A visit to the main site's own name from an ordinary address gets the home page: the tagline, the
// enabled plans with their speed and price from the store, the way to pay and the contacts.
func TestHomePageListsPlansOnMainSite(t *testing.T) {
	c := newCaptive(t, true)
	var pkgs []store.Package
	c.st.View(func(d *store.Data) { pkgs = d.PackageList() })
	if len(pkgs) == 0 {
		t.Fatal("no seeded plans")
	}
	r, html := c.get(t, "/", "isp.ftw.co.ke", "192.0.2.9")
	if r.StatusCode != 200 {
		t.Fatalf("home: %d %s", r.StatusCode, r.Header.Get("Location"))
	}
	for _, want := range []string{"Internet fit for the gods.", "speed of a thunderbolt", `href="/pay"`, "Pay for internet", "How to pay", "0100 133 133", "brandlogo"} {
		if !strings.Contains(html, want) {
			t.Errorf("home lacks %q", want)
		}
	}
	for _, p := range pkgs {
		if p.Disabled {
			continue
		}
		for _, want := range []string{">" + p.Name + "<", fmt.Sprintf("<b>%d</b> Mbps", p.SpeedMbps), groupKES(p.PriceKES)} {
			if !strings.Contains(html, want) {
				t.Errorf("plan %q: home lacks %q", p.Name, want)
			}
		}
	}
	// the port and the case of the name do not matter
	if r, _ := c.get(t, "/", "ISP.ftw.co.ke:443", "192.0.2.9"); r.StatusCode != 200 {
		t.Errorf("host with port and capitals: %d", r.StatusCode)
	}
	// the payment page's entry offers the way back to the plans on the main site only
	if _, pay := c.get(t, "/pay", "isp.ftw.co.ke", "192.0.2.9"); !strings.Contains(pay, `href="/#plans"`) {
		t.Error("pay entry lacks the link to the plans")
	}
	if _, pay := c.get(t, "/pay", "isp.ftw.co.ke", capWANIP); strings.Contains(pay, `href="/#plans"`) {
		t.Error("a walled house must not be sent to the home page from /pay")
	}
}

// Hidden (disabled) plans are not listed, and with no plan on sale the page says so.
func TestHomePageHidesDisabledPlansAndEmptyState(t *testing.T) {
	c := newCaptive(t, true)
	var hidden store.Package
	c.st.Update(func(d *store.Data) error {
		for id, p := range d.Packages {
			if hidden.ID == "" {
				p.Disabled = true
				d.Packages[id] = p
				hidden = p
			}
		}
		return nil
	})
	_, html := c.get(t, "/", "isp.ftw.co.ke", "192.0.2.9")
	if strings.Contains(html, ">"+hidden.Name+"<") {
		t.Errorf("hidden plan %q is listed", hidden.Name)
	}
	if strings.Contains(html, "No plans are on sale") {
		t.Error("empty state with plans on sale")
	}
	c.st.Update(func(d *store.Data) error {
		for id, p := range d.Packages {
			p.Disabled = true
			d.Packages[id] = p
		}
		return nil
	})
	r, html := c.get(t, "/", "isp.ftw.co.ke", "192.0.2.9")
	if r.StatusCode != 200 || !strings.Contains(html, "No plans are on sale right now.") || strings.Contains(html, `class="lplan"`) {
		t.Errorf("empty state: %d", r.StatusCode)
	}
}

// The captive portal is untouched: a house behind one of our routers, any other host name (a probe,
// a typed site) and an install without a domain all still go from / to the payment page.
func TestHomePageKeepsCaptiveRedirects(t *testing.T) {
	c := newCaptive(t, true)
	for _, v := range []struct{ host, from string }{
		{"isp.ftw.co.ke", capWANIP},        // a walled house on the main name
		{"captive.apple.com", "192.0.2.9"}, // a probe's own host
		{"example.com", "192.0.2.9"},       // any other name
		{"203.0.113.10", "192.0.2.9"},      // the server's address
		{"isp.ftw.co.ke.evil.example", "192.0.2.9"},
	} {
		r, _ := c.get(t, "/", v.host, v.from)
		if r.StatusCode != http.StatusFound || r.Header.Get("Location") != "/pay" {
			t.Errorf("%s from %s: %d -> %q", v.host, v.from, r.StatusCode, r.Header.Get("Location"))
		}
	}
	for _, probe := range []string{"/hotspot-detect.html", "/generate_204", "/connecttest.txt"} {
		r, _ := c.get(t, probe, "isp.ftw.co.ke", "192.0.2.9")
		if r.StatusCode/100 != 3 || !strings.Contains(r.Header.Get("Location"), "/pay") {
			t.Errorf("probe %s: %d -> %q", probe, r.StatusCode, r.Header.Get("Location"))
		}
	}
	ip := newCaptiveCfg(t, true, func(cfg *config.Config) { cfg.PublicBaseURL = "http://203.0.113.10" })
	if r, _ := ip.get(t, "/", "203.0.113.10", "192.0.2.9"); r.StatusCode != http.StatusFound || r.Header.Get("Location") != "/pay" {
		t.Errorf("install without a domain: %d -> %q", r.StatusCode, r.Header.Get("Location"))
	}
}
