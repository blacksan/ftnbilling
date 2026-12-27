package web

import (
	"fmt"
	"net/http"
	"time"

	"ispbill/internal/billing"
	"ispbill/internal/notify"
	"ispbill/internal/store"
)

type msgRow struct {
	M        notify.Message
	Created  string
	Building string
	Who      string
	Info     string
}

func (s *Server) adminMessages(w http.ResponseWriter, r *http.Request) {
	if s.ops.Box == nil {
		s.notReady(w, r, "messages", "The message outbox")
		return
	}
	p := s.page(r, "messages")
	sc := s.scopeOf(r)
	f := notify.Filter{Status: r.URL.Query().Get("status"), Channel: r.URL.Query().Get("channel"), Limit: 400}
	names := map[string]string{}
	for _, st := range sc.Sites {
		names[st.ID] = st.Name
	}
	flat := map[string]string{}
	s.st.View(func(d *store.Data) {
		for id, a := range d.Accounts {
			flat[id] = a.Flat
		}
	})
	var rows []msgRow
	for _, m := range s.ops.Box.List(f) {
		if m.SiteID != "" && !sc.Has(m.SiteID) {
			continue
		}
		who := m.To
		if m.Channel == notify.ChanWhatsApp {
			who = displayPhone(m.To)
		}
		if m.AccountID != "" {
			who = flat[m.AccountID] + " " + who
		}
		info := m.LastErr
		if m.Status == notify.StatusQueued && !m.NextTry.IsZero() && m.NextTry.After(s.svc.Now()) {
			info = "retry " + m.NextTry.In(billing.EAT).Format("15:04") + ". " + info
		}
		if m.Status == notify.StatusQueued && m.NotBefore.After(s.svc.Now()) {
			info = "held until " + m.NotBefore.In(billing.EAT).Format("Mon 15:04")
		}
		rows = append(rows, msgRow{M: m, Created: whenEAT(m.CreatedAt), Building: names[m.SiteID], Who: who, Info: info})
	}
	p.Data["Rows"] = rows
	s.messageList(&p, f)
	p.Data["Pauses"] = s.ops.Box.Paused()
	p.Data["Now"] = time.Now()
	s.render(w, "admin_messages", p)
}

// messageList is the Messages page's figures, filter row and empty state: status is the chips, channel the popover.
func (s *Server) messageList(p *adminPage, f notify.Filter) {
	c := s.ops.Box.Counts()
	p.Data["Figs"] = []listFig{
		{K: "Waiting", V: c[notify.StatusQueued], Tone: "warn", AlertAt: 1},
		{K: "Sent", V: c[notify.StatusSent], S: "kept 60 days"},
		{K: "Failed", V: c[notify.StatusFailed], S: "failed for good", Tone: "bad", AlertAt: 1},
		{K: "Skipped / cancelled", V: fmt.Sprintf("%d / %d", c[notify.StatusSkipped], c[notify.StatusCancelled])},
		{K: "WhatsApp today", V: s.ops.Box.WASentToday(), S: fmt.Sprintf("of %d, admin alerts not counted", s.live().WADailyLimit)},
	}
	const path = "/admin/messages"
	href := func(status string) string {
		return listHref(path, listParam{"status", status}, listParam{"channel", f.Channel})
	}
	bar := listBar{Action: path, NoSearch: true, Keep: []listParam{{"status", f.Status}}, ChipsLabel: "Filter by status",
		Chips:        []listChip{{Label: "All", Href: href(""), On: f.Status == ""}},
		ClearSelects: listHref(path, listParam{"status", f.Status}),
		Selects: []listSelect{{Name: "channel", Label: "Channel", Value: f.Channel,
			Options: []listOption{{notify.ChanWhatsApp, "WhatsApp"}, {notify.ChanEmail, "Email"}}}}}
	for _, st := range []string{notify.StatusQueued, notify.StatusSent, notify.StatusFailed, notify.StatusSkipped, notify.StatusCancelled} {
		bar.Chips = append(bar.Chips, listChip{Label: statusLabel(st), Href: href(st), On: f.Status == st})
	}
	empty := listEmpty{None: "No messages yet"}
	if f.Status != "" || f.Channel != "" {
		empty.Clear = path
	}
	p.Data["Bar"], p.Data["Empty"] = bar, empty
}

func (s *Server) adminMessageRetry(w http.ResponseWriter, r *http.Request) {
	if s.ops.Box == nil {
		http.NotFound(w, r)
		return
	}
	ok := s.ops.Box.Retry(r.PostFormValue("id"))
	msg := "Message queued again"
	if !ok {
		msg = "Error: only failed, skipped or cancelled messages can be retried"
	}
	s.back(w, r, "/admin/messages", msg)
}

func (s *Server) adminMessageCancel(w http.ResponseWriter, r *http.Request) {
	if s.ops.Box == nil {
		http.NotFound(w, r)
		return
	}
	if m, found := s.ops.Box.Get(r.PostFormValue("id")); found && m.Kind == notify.KindAdminAlert {
		if u, _ := userOf(r); u.Role != store.RoleOwner {
			// A rogue operator must not be able to silence the warning about their own attack.
			s.back(w, r, "/admin/messages", "Error: only an owner can cancel a security or monitoring alert")
			return
		}
	}
	ok := s.ops.Box.Cancel(r.PostFormValue("id"))
	msg := "Message cancelled"
	if !ok {
		msg = "Error: only a queued message can be cancelled"
	}
	s.back(w, r, "/admin/messages", msg)
}

func (s *Server) adminMessageResume(w http.ResponseWriter, r *http.Request) {
	if s.ops.Box == nil {
		http.NotFound(w, r)
		return
	}
	s.ops.Box.Resume(r.PostFormValue("channel"))
	s.back(w, r, "/admin/messages", "Channel resumed. If the credentials are still wrong it will pause again.")
}
