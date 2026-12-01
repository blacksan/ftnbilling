package web

import (
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"

	"ispbill/internal/store"
)

// The public home page. GET / used to send everyone to /pay because the server is also the captive
// portal: a router walls an unpaid house by sending its web traffic here (with the probe's or the
// typed site's own Host), and those visitors must land on the payment page. That stays exactly so.
// Only a visit to the main site's own name (the host of PUBLIC_BASE_URL, when it is a DNS name) from
// an address that is not one of our routers gets the landing page; every other root visit, an
// install without a domain (served on the VPS address) and every visitor recognised as behind one of
// our routers still goes to /pay.

// mainHost is the host name of the public site, "" when the install has none (an address).
func (s *Server) mainHost() string {
	u, err := url.Parse(s.cfg.PublicBaseURL)
	if err != nil || u.Hostname() == "" {
		return ""
	}
	h := strings.ToLower(u.Hostname())
	if _, err := netip.ParseAddr(h); err == nil {
		return ""
	}
	return h
}

// wantsLanding reports whether a root visit is an ordinary visit to the main site.
func (s *Server) wantsLanding(r *http.Request) bool {
	main := s.mainHost()
	if main == "" {
		return false
	}
	h := r.Host
	if hh, _, err := net.SplitHostPort(h); err == nil {
		h = hh
	}
	if !strings.EqualFold(strings.TrimSuffix(h, "."), main) {
		return false
	}
	return len(s.sitesByAddr(realIP(r))) == 0
}

type landingPage struct {
	Brand    string
	Groups   []packageGroup
	Contacts supportContacts
}

func (s *Server) home(w http.ResponseWriter, r *http.Request) {
	if !s.wantsLanding(r) {
		http.Redirect(w, r, "/pay", http.StatusFound)
		return
	}
	p := landingPage{Brand: s.cfg.BrandName, Contacts: s.contacts("")}
	// the same plans, and the same rule, as the payment page offers a customer: enabled ones, by price
	s.st.View(func(d *store.Data) { p.Groups = packageGroups(d.EffectivePackages("")) })
	w.Header().Set("Cache-Control", "no-cache")
	s.render(w, "landing", p)
}
