package olt

import (
	"context"
	"strings"
	"testing"
)

func TestConsoleRunsWithStoredCreds(t *testing.T) {
	a := newAdoptEnv(t)
	a.f.SetCreds("admin", "owner-typed-pass", "owner-enable")
	if err := a.svc.SetCredentials(oltID, "admin", "owner-typed-pass", "owner-enable", "olga"); err != nil {
		t.Fatal(err)
	}
	a.adopt(t)
	a.f.Reset()

	// Blank lines are skipped; the stored login + enable are used (no creds passed in).
	lines, err := a.svc.Console(context.Background(), oltID, "olga", []string{"show version", ""})
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) != 1 {
		t.Fatalf("got %d lines, want 1: %+v", len(lines), lines)
	}
	if lines[0].Cmd != "show version" {
		t.Fatalf("cmd = %q", lines[0].Cmd)
	}
	if lines[0].Err != "" {
		t.Fatalf("unexpected error: %q", lines[0].Err)
	}
	if strings.TrimSpace(lines[0].Out) == "" {
		t.Fatal("no output captured for show version")
	}
	// Commands reached the OLT through the authenticated session.
	if len(a.f.Lines()) == 0 {
		t.Fatal("no commands reached the OLT")
	}
	// The run is audited (commands only).
	if !strings.Contains(a.auditText(), "OLT console ran") {
		t.Fatalf("no console audit:\n%s", a.auditText())
	}
}
