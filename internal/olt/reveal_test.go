package olt

import "testing"

// TestRevealReturnsStoredCreds checks that Reveal decrypts and returns the OLT's
// stored login and (when set) enable passwords, and rejects an unknown OLT.
func TestRevealReturnsStoredCreds(t *testing.T) {
	e := newEnv(t)

	// No enable password stored yet: login comes back decrypted, enable empty.
	c, err := e.svc.Reveal(oltID, "op1")
	if err != nil {
		t.Fatal(err)
	}
	if c.User != e.f.User || c.Login != e.f.Pass {
		t.Fatalf("got user=%q login=%q; want %q / %q", c.User, c.Login, e.f.User, e.f.Pass)
	}
	if c.Enable != "" {
		t.Fatalf("enable = %q; want empty when none stored", c.Enable)
	}

	// Once an enable password is stored, Reveal returns it decrypted.
	if err := e.svc.SaveSettings(oltID, SettingsInput{EnablePass: "en-secret-1"}, "owner"); err != nil {
		t.Fatal(err)
	}
	c, err = e.svc.Reveal(oltID, "op1")
	if err != nil {
		t.Fatal(err)
	}
	if c.Enable != "en-secret-1" {
		t.Fatalf("enable = %q; want en-secret-1", c.Enable)
	}

	// An unknown id is rejected rather than returning empty creds.
	if _, err := e.svc.Reveal("nope", "op1"); err == nil {
		t.Fatal("Reveal of an unknown id should fail")
	}
}
