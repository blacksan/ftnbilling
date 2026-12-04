package olt

import (
	"bytes"
	"context"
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

	sh, err := a.svc.OpenShell(context.Background(), oltID, 120, 40)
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

	sh, err := a.svc.OpenShell(context.Background(), oltID, 80, 24)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.svc.OpenShell(context.Background(), oltID, 80, 24); err == nil {
		t.Fatal("a second shell opened on the same OLT")
	}
	_ = sh.Close()
	sh2, err := a.svc.OpenShell(context.Background(), oltID, 80, 24)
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
	sh, err := a.svc.OpenShell(context.Background(), oltID, 80, 24)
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
	if _, err := a.svc.OpenShell(context.Background(), oltID, 80, 24); err == nil {
		t.Fatal("opened a shell without a stored login")
	}
}
