package olt

import (
	"errors"
	"fmt"
	"time"
)

// ShellHolder is the person whose live terminal holds an OLT: nothing else can log in to it while the terminal is open,
// so its status is not updating and new ONUs are not being authorised.
type ShellHolder struct {
	By    string
	Since time.Time
}

// ErrShellLimit is returned by OpenShell when another live OLT terminal is already open anywhere. The server allows one,
// so that the polls and the automatic ONU add always have OLT sessions left.
var ErrShellLimit = errors.New("another OLT terminal is already open")

// HeldError says an OLT could not be used because a live terminal holds it. It is an ErrBusy (and, when the wait ran
// out, the context's error), so the callers that handle those still do; its text names the real cause.
type HeldError struct {
	Holder ShellHolder
	cause  error
}

func (e *HeldError) Error() string {
	return fmt.Sprintf("a live terminal is holding this OLT (%s, since %s): try again when it ends", e.Holder.By, eat(e.Holder.Since))
}

func (e *HeldError) Is(target error) bool { return target == ErrBusy }
func (e *HeldError) Unwrap() error        { return e.cause }

func eat(t time.Time) string { return t.In(time.FixedZone("EAT", 3*3600)).Format("2 Jan 2006, 15:04") }

// ShellHolderOf says whether a live terminal holds the OLT, and who.
func (s *Service) ShellHolderOf(id string) (ShellHolder, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	h, ok := s.shells[id]
	return h, ok
}

// ShellHolders returns every OLT a live terminal holds.
func (s *Service) ShellHolders() map[string]ShellHolder {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make(map[string]ShellHolder, len(s.shells))
	for k, v := range s.shells {
		out[k] = v
	}
	return out
}

// heldOr is the error for a session that could not start: the terminal's name when one holds the OLT, else err.
func (s *Service) heldOr(id string, err error) error {
	if h, ok := s.ShellHolderOf(id); ok {
		return &HeldError{Holder: h, cause: err}
	}
	return err
}

// noteSkipped logs, once for each hold, that the periodic poll left an OLT alone because a terminal holds it.
func (s *Service) noteSkipped(id string, h ShellHolder) {
	s.mu.Lock()
	first := !s.skipLogged[id].Equal(h.Since)
	s.skipLogged[id] = h.Since
	s.mu.Unlock()
	if first {
		s.o.Log.Warn("OLT poll skipped: a live terminal is holding the OLT, so its status is not updating and new ONUs are not being authorised",
			"olt", id, "by", h.By, "since", h.Since)
	}
}

// takeShell records a terminal on the OLT, unless one is open already.
func (s *Service) takeShell(id, by string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, h := range s.shells {
		return &shellLimitError{h}
	}
	s.shells[id] = ShellHolder{By: by, Since: s.now()}
	return nil
}

func (s *Service) dropShell(id string) {
	s.mu.Lock()
	delete(s.shells, id)
	s.mu.Unlock()
}

type shellLimitError struct{ h ShellHolder }

func (e *shellLimitError) Error() string {
	return fmt.Sprintf("another OLT terminal is already open (%s, since %s)", e.h.By, eat(e.h.Since))
}
func (e *shellLimitError) Is(t error) bool { return t == ErrShellLimit }
