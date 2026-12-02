package olt

import (
	"context"
	"strings"

	"ispbill/internal/store"
)

// ConsoleLine is one command an operator ran on the OLT and its output.
type ConsoleLine struct {
	Cmd string
	Out string
	Err string
}

// Console opens an authenticated session with the OLT's stored credentials (the
// SSH login and the enable password), raises to the privileged prompt, and runs
// each command line in order, capturing output. It is for an operator-driven
// console in the admin Tools page: the caller must gate the operator role. The
// passwords are supplied from the sealed settings, so the operator never needs
// them. Commands run in the session's current mode — include `configure
// terminal` and `end` to move in and out of configuration mode. Execution stops
// at the first command the OLT rejects (its error is returned on that line).
func (s *Service) Console(ctx context.Context, id, by string, lines []string) ([]ConsoleLine, error) {
	var cmds []string
	for _, l := range lines {
		if l = strings.TrimSpace(strings.TrimRight(l, "\r")); l != "" {
			cmds = append(cmds, l)
		}
	}
	var out []ConsoleLine
	err := s.withSession(ctx, id, true, func(o *opened) error {
		if err := o.sess.Raise(ctx, ModePriv); err != nil {
			return err
		}
		for _, ln := range cmds {
			txt, e := o.sess.RunLine(ctx, ln)
			cl := ConsoleLine{Cmd: ln, Out: txt}
			if e != nil {
				cl.Err = e.Error()
				out = append(out, cl)
				return nil // a rejected command is reported per line, not as a transport failure
			}
			out = append(out, cl)
		}
		return nil
	})
	if len(cmds) > 0 {
		red := make([]string, len(cmds))
		for i, c := range cmds {
			red[i] = Redact(c)
		}
		_ = s.upd(id, func(d *store.Data, e store.Equipment, _ *store.OLTState) {
			s.audit(d, e, by, "OLT console ran: "+strings.Join(red, " ; "))
		})
	}
	return out, err
}
