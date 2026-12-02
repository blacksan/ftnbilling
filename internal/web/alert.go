package web

import (
	"time"

	"ispbill/internal/notify"
	"ispbill/internal/store"
)

// securityAlert tells the owners (WhatsApp and e-mail, the same targets as the
// monitoring alerts) that something about sign-in needs a look. It never
// carries a secret. Without the outbox (tests, or no messaging set up) it only
// leaves the audit trail the caller already wrote.
func (s *Server) securityAlert(msg string) { s.ownerAlert("Admin sign-in", msg) }

// ownerAlert sends through the owner alerter main built (Ops.Owner), the one payments, the ACS and OLT
// management use too. Test rigs that install only an outbox get one built on it.
func (s *Server) ownerAlert(subject, msg string) {
	if s.alertSink != nil { // tests
		s.alertSink(msg)
		return
	}
	a := s.ops.Owner
	if a == nil {
		a = notify.NewOwnerAlerter(s.ops.Box, s.cfg.BrandName, s.ownerTargets)
	}
	a.Alert(subject, msg)
}

// ownerTargets are the live owner alert targets (Settings over the environment file).
func (s *Server) ownerTargets() notify.OwnerTargets {
	live := s.live()
	return notify.OwnerTargets{WhatsApp: live.WAAdminNumbers, Lang: live.WALang, Email: live.AlertEmailTo}
}

// passwordAccepted records that a stranger got the password right and now has
// to give the second factor, and tells the owners (at most once per user per
// window, so a flood of attempts cannot flood their phones).
func (s *Server) passwordAccepted(u store.AdminUser, ip string) {
	msg := "password accepted for " + u.Username + ", second factor pending from " + ip
	s.authn.AuditNow(u.Username, ip, msg)
	a := s.auth
	a.mu.Lock()
	last, seen := a.alerted[u.ID]
	due := !seen || time.Since(last) >= loginWindow
	if due {
		a.alerted[u.ID] = time.Now()
		if len(a.alerted) > 1000 {
			trimTimes(a.alerted)
		}
	}
	a.mu.Unlock()
	if due {
		s.securityAlert(msg)
	}
}
