package web

import (
	"net"
	"net/http"
	"net/netip"
	"strings"

	"ispbill/internal/store"
)

// realIP is the address of the client: the connection's, unless it comes from
// the local reverse proxy, which appends the real one to X-Forwarded-For.
func realIP(r *http.Request) string {
	ip := clientIP(r)
	if a, err := netip.ParseAddr(ip); err == nil && a.IsLoopback() {
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			parts := strings.Split(xff, ",")
			if last := strings.TrimSpace(parts[len(parts)-1]); last != "" {
				return last
			}
		}
	}
	return ip
}

// ---- helpers ------------------------------------------------------------

func clientIP(r *http.Request) string {
	h, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return h
}

// fromTunnel reports whether the request came from inside the WireGuard
// subnet (a router, not a person). The admin pages and the API are refused
// there (404, as if they did not exist).
func (s *Server) fromTunnel(r *http.Request) bool {
	if !s.wgNet.IsValid() {
		return false
	}
	a, err := netip.ParseAddr(realIP(r))
	return err == nil && s.wgNet.Contains(a.Unmap())
}

// sitesByAddr lists the live routers whose WireGuard peer endpoint has this address: the routers a request
// from this address may come from. Walled devices leave through their router's masquerade, so this is the
// router's public WAN address, and every router behind the same public (carrier-grade NAT) address matches.
func (s *Server) sitesByAddr(ip string) []store.Site {
	if ip == "" {
		return nil
	}
	var cands []store.Site
	s.st.View(func(d *store.Data) {
		for _, st := range d.SiteList() {
			if !st.Removed && !st.Disabled && st.WGPublicKey != "" {
				cands = append(cands, st)
			}
		}
	})
	var hit []store.Site
	for _, st := range cands {
		ps, found, _ := s.mgr.PeerStatus(st.ID)
		if !found || ps.Endpoint == "" {
			continue
		}
		host, _, err := net.SplitHostPort(ps.Endpoint)
		if err != nil {
			host = ps.Endpoint
		}
		if host == ip {
			hit = append(hit, st)
		}
	}
	return hit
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
