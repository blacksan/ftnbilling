package olt

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"
)

// readUntil reads from the shell until the text shows up (or the time runs out).
func readUntil(t *testing.T, sh *Shell, want string) string {
	t.Helper()
	var got bytes.Buffer
	deadline := time.Now().Add(5 * time.Second)
	buf := make([]byte, 4096)
	type res struct {
		n   int
		err error
	}
	for !strings.Contains(got.String(), want) {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %q in %q", want, got.String())
		}
		ch := make(chan res, 1)
		go func() { n, err := sh.Read(buf); ch <- res{n, err} }()
		select {
		case r := <-ch:
			got.Write(buf[:r.n])
			if r.err != nil {
				t.Fatalf("read: %v (have %q, want %q)", r.err, got.String(), want)
			}
		case <-time.After(time.Until(deadline)):
			t.Fatalf("timed out waiting for %q in %q", want, got.String())
		}
	}
	return got.String()
}

func TestShellIsALiveSessionWithTheStoredLoginAndEnable(t *testing.T) {
	a := newAdoptEnv(t)
	a.f.SetCreds("admin", "owner-typed-pass", "owner-enable")
	if err := a.svc.SetCredentials(oltID, "admin", "owner-typed-pass", "owner-enable", "olga"); err != nil {
		t.Fatal(err)
	}
	a.adopt(t)
	a.f.Reset()

	sh, err := a.svc.OpenShell(context.Background(), oltID, 120, 40, "tester")
	if err != nil {
		t.Fatal(err)
	}
	// the person never typed the login or the enable password; the shell starts at the privileged prompt
	readUntil(t, sh, "#")
	// (the bench OLT answers "show version" in configuration mode only)
	if _, err := io.WriteString(sh, "configure terminal\r"); err != nil {
		t.Fatal(err)
	}
	readUntil(t, sh, "(config)#")
	if _, err := io.WriteString(sh, "show version\r"); err != nil {
		t.Fatal(err)
	}
	out := readUntil(t, sh, "V1600GS-R")
	if !strings.Contains(out, "show version") {
		t.Fatalf("the OLT's echo of the typed line is missing: %q", out)
	}
	if got := strings.Join(a.f.Lines(), "\n"); !strings.Contains(got, "show version") {
		t.Fatalf("the OLT never received the line: %q", got)
	}
	sh.Resize(100, 30) // must not fail or block
	if err := sh.Close(); err != nil {
		t.Fatal(err)
	}
	// closing released the OLT: a scripted console run works again
	if _, err := a.svc.Console(context.Background(), oltID, "olga", []string{"show version"}); err != nil {
		t.Fatalf("the OLT stayed locked after the shell closed: %v", err)
	}
}

func TestShellHoldsTheOLTsOneSessionSlot(t *testing.T) {
	a := newAdoptEnv(t)
	a.f.SetCreds("admin", "owner-typed-pass", "owner-enable")
	if err := a.svc.SetCredentials(oltID, "admin", "owner-typed-pass", "owner-enable", "olga"); err != nil {
		t.Fatal(err)
	}
	a.adopt(t)
	old := ShellOpenTimeout
	ShellOpenTimeout = 300 * time.Millisecond
	defer func() { ShellOpenTimeout = old }()

	sh, err := a.svc.OpenShell(context.Background(), oltID, 80, 24, "tester")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.svc.OpenShell(context.Background(), oltID, 80, 24, "tester"); err == nil {
		t.Fatal("a second shell opened on the same OLT")
	}
	_ = sh.Close()
	sh2, err := a.svc.OpenShell(context.Background(), oltID, 80, 24, "tester")
	if err != nil {
		t.Fatalf("not released: %v", err)
	}
	_ = sh2.Close()
}

func TestShellReadEndsWhenTheOLTHangsUp(t *testing.T) {
	a := newAdoptEnv(t)
	a.f.SetCreds("admin", "owner-typed-pass", "owner-enable")
	if err := a.svc.SetCredentials(oltID, "admin", "owner-typed-pass", "owner-enable", "olga"); err != nil {
		t.Fatal(err)
	}
	a.adopt(t)
	sh, err := a.svc.OpenShell(context.Background(), oltID, 80, 24, "tester")
	if err != nil {
		t.Fatal(err)
	}
	defer sh.Close()
	readUntil(t, sh, "#")
	_ = sh.sess.rw.Close() // the connection drops under the shell
	done := make(chan error, 1)
	go func() {
		buf := make([]byte, 1024)
		for {
			if _, err := sh.Read(buf); err != nil {
				done <- err
				return
			}
		}
	}()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("no error")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Read did not end")
	}
}

func TestShellWithNoLoginFails(t *testing.T) {
	a := newAdoptEnv(t) // the adoption env's OLT has no stored login yet
	if _, err := a.svc.OpenShell(context.Background(), oltID, 80, 24, "tester"); err == nil {
		t.Fatal("opened a shell without a stored login")
	}
}

func shellEnv(t *testing.T) *aenv {
	t.Helper()
	a := newAdoptEnv(t)
	a.f.SetCreds("admin", "owner-typed-pass", "owner-enable")
	if err := a.svc.SetCredentials(oltID, "admin", "owner-typed-pass", "owner-enable", "olga"); err != nil {
		t.Fatal(err)
	}
	a.adopt(t)
	return a
}

func TestShellHolderIsNamedWhileOpenAndClearedWhenItEnds(t *testing.T) {
	a := shellEnv(t)
	if _, ok := a.svc.ShellHolderOf(oltID); ok {
		t.Fatal("held before any shell")
	}
	sh, err := a.svc.OpenShell(context.Background(), oltID, 80, 24, "olga")
	if err != nil {
		t.Fatal(err)
	}
	h, ok := a.svc.ShellHolderOf(oltID)
	if !ok || h.By != "olga" || h.Since.IsZero() {
		t.Fatalf("holder %+v %v", h, ok)
	}
	if len(a.svc.ShellHolders()) != 1 {
		t.Fatal("not listed")
	}
	_ = sh.Close()
	if _, ok := a.svc.ShellHolderOf(oltID); ok {
		t.Fatal("still held after Close")
	}
}

func TestPollSkipsAHeldOLTLogsItOnceAndNamesTheHolder(t *testing.T) {
	a := shellEnv(t)
	sh, err := a.svc.OpenShell(context.Background(), oltID, 80, 24, "olga")
	if err != nil {
		t.Fatal(err)
	}
	defer sh.Close()
	a.svc.PollAll(context.Background())
	a.svc.PollAll(context.Background())
	if n := strings.Count(a.logs.String(), "OLT poll skipped"); n != 1 {
		t.Fatalf("logged %d times, want once per hold:\n%s", n, a.logs.String())
	}
	if !strings.Contains(a.logs.String(), "by=olga") {
		t.Fatalf("the log does not name who holds it:\n%s", a.logs.String())
	}
	if strings.Contains(a.logs.String(), "OLT poll failed") {
		t.Fatal("a held OLT was reported as a failed poll")
	}
	// the direct poll is an ErrBusy, as before, and says why
	err = a.svc.Poll(context.Background(), oltID, false)
	var he *HeldError
	if !errors.Is(err, ErrBusy) || !errors.As(err, &he) || he.Holder.By != "olga" {
		t.Fatalf("poll error %v", err)
	}
}

func TestAJobWaitingOnAHeldOLTSaysWhyAndNotJustADeadline(t *testing.T) {
	a := shellEnv(t)
	sh, err := a.svc.OpenShell(context.Background(), oltID, 80, 24, "olga")
	if err != nil {
		t.Fatal(err)
	}
	defer sh.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	err = a.svc.Poll(ctx, oltID, true)
	if err == nil {
		t.Fatal("no error")
	}
	msg := err.Error()
	for _, want := range []string{"a live terminal is holding this OLT", "olga", "since"} {
		if !strings.Contains(msg, want) {
			t.Errorf("%q lacks %q", msg, want)
		}
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal("the deadline is no longer in the chain")
	}
	// a free OLT keeps its plain deadline error
	_ = sh.Close()
	if h, ok := a.svc.ShellHolderOf(oltID); ok {
		t.Fatal(h)
	}
}

func TestOnlyOneShellOverAllOLTs(t *testing.T) {
	a := shellEnv(t)
	sh, err := a.svc.OpenShell(context.Background(), oltID, 80, 24, "olga")
	if err != nil {
		t.Fatal(err)
	}
	defer sh.Close()
	err = a.svc.takeShell("another-olt", "bob")
	if !errors.Is(err, ErrShellLimit) || !strings.Contains(err.Error(), "olga") {
		t.Fatalf("a second shell was allowed or unnamed: %v", err)
	}
	a.svc.dropShell("another-olt")
	if _, ok := a.svc.ShellHolderOf(oltID); !ok {
		t.Fatal("dropping another id released this one")
	}
}
