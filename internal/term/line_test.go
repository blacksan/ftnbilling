package term

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"
)

// drain reads what the line session has printed so far, waiting a little for more.
func drain(c *LineConn, wait time.Duration) string {
	var out strings.Builder
	done := make(chan struct{})
	go func() {
		buf := make([]byte, 4096)
		for {
			n, err := c.Read(buf)
			if n > 0 {
				out.Write(buf[:n])
			}
			if err != nil {
				close(done)
				return
			}
		}
	}()
	time.Sleep(wait)
	_ = c.Close()
	<-done
	return out.String()
}

func plain(s string) string { // what a screen would show: no escapes
	var sc screen
	sc.feed([]byte(s))
	return sc.text()
}

func TestLineConnRunsEachLineAndPrintsTheAnswer(t *testing.T) {
	var mu sync.Mutex
	var ran []string
	c := NewLineConn("R1 > ", func(ctx context.Context, line string) (string, error) {
		mu.Lock()
		ran = append(ran, line)
		mu.Unlock()
		return "name: mock\nuptime: 3d", nil
	})
	_, _ = c.Write([]byte("/system identity print\r"))
	out := drain(c, 150*time.Millisecond)
	if !strings.Contains(out, "R1 > /system identity print\r\n") || !strings.Contains(out, "name: mock\r\nuptime: 3d\r\n") {
		t.Fatalf("%q", out)
	}
	if len(ran) != 1 || ran[0] != "/system identity print" {
		t.Fatalf("ran %q", ran)
	}
	if !strings.HasSuffix(plain(out), "R1 >") {
		t.Fatalf("no fresh prompt after the answer: %q", plain(out))
	}
}

func TestLineConnEditing(t *testing.T) {
	var got string
	c := NewLineConn("> ", func(ctx context.Context, line string) (string, error) { got = line; return "", nil })
	// type "ab", left, "X" (aXb), Home, "Y" (YaXb), End, backspace (YaX), Ctrl+U clears before the cursor? cursor at end -> all
	_, _ = c.Write([]byte("ab\x1b[DX\x1b[HY\x1b[F\x7fz\r"))
	drain(c, 120*time.Millisecond)
	if got != "YaXz" {
		t.Fatalf("ran %q", got)
	}
}

func TestLineConnHistory(t *testing.T) {
	var mu sync.Mutex
	var ran []string
	c := NewLineConn("> ", func(ctx context.Context, line string) (string, error) {
		mu.Lock()
		ran = append(ran, line)
		mu.Unlock()
		return "", nil
	})
	_, _ = c.Write([]byte("one\r"))
	time.Sleep(50 * time.Millisecond)
	_, _ = c.Write([]byte("two\r"))
	time.Sleep(50 * time.Millisecond)
	_, _ = c.Write([]byte("\x1b[A\x1b[A\r\x1b[A\x1b[B\x1b[B\r")) // up up -> one; run; up -> one, down -> back to the empty line
	drain(c, 150*time.Millisecond)
	if strings.Join(ran, ",") != "one,two,one" {
		t.Fatalf("ran %q", ran)
	}
}

func TestLineConnCtrlCStopsWaitingAndSaysSo(t *testing.T) {
	started := make(chan struct{})
	c := NewLineConn("> ", func(ctx context.Context, line string) (string, error) {
		close(started)
		<-ctx.Done()
		return "", ctx.Err()
	})
	_, _ = c.Write([]byte("/tool/ping 8.8.8.8\r"))
	<-started
	_, _ = c.Write([]byte("\x03"))
	out := drain(c, 150*time.Millisecond)
	if !strings.Contains(out, "stopped waiting") || !strings.Contains(out, "may still finish") {
		t.Fatalf("%q", out)
	}
}

func TestLineConnTypeAheadRunsInOrder(t *testing.T) {
	release := make(chan struct{})
	var mu sync.Mutex
	var ran []string
	c := NewLineConn("> ", func(ctx context.Context, line string) (string, error) {
		mu.Lock()
		ran = append(ran, line)
		mu.Unlock()
		if line == "first" {
			<-release
		}
		return "did " + line, nil
	})
	_, _ = c.Write([]byte("first\rsecond\rthird\r")) // a paste of three lines
	time.Sleep(60 * time.Millisecond)
	close(release)
	out := drain(c, 200*time.Millisecond)
	if strings.Join(ran, ",") != "first,second,third" {
		t.Fatalf("ran %q", ran)
	}
	for _, w := range []string{"did first", "> second\r\n", "did second", "> third\r\n", "did third"} {
		if !strings.Contains(out, w) {
			t.Errorf("output lacks %q: %q", w, out)
		}
	}
}

func TestLineConnErrorsAreRedAndEscapesAreStripped(t *testing.T) {
	c := NewLineConn("> ", func(ctx context.Context, line string) (string, error) {
		if line == "bad" {
			return "", context.DeadlineExceeded
		}
		return "evil \x1b]0;title\x07 text\x1b[2J", nil
	})
	_, _ = c.Write([]byte("bad\r"))
	time.Sleep(50 * time.Millisecond)
	_, _ = c.Write([]byte("good\r"))
	out := drain(c, 150*time.Millisecond)
	if !strings.Contains(out, "\x1b[31m") || strings.Contains(out, "\x1b]0;") || strings.Contains(out, "\x1b[2J") {
		t.Fatalf("%q", out)
	}
}

func TestLineConnExitAndCtrlDEndTheSession(t *testing.T) {
	for _, in := range []string{"exit\r", "\x04"} {
		c := NewLineConn("> ", func(ctx context.Context, line string) (string, error) { return "", nil })
		_, _ = c.Write([]byte(in))
		buf := make([]byte, 1024)
		deadline := time.After(2 * time.Second)
		done := make(chan error, 1)
		go func() {
			for {
				if _, err := c.Read(buf); err != nil {
					done <- err
					return
				}
			}
		}()
		select {
		case <-done:
		case <-deadline:
			t.Fatalf("%q did not end the session", in)
		}
	}
}

func TestLineConnLimits(t *testing.T) {
	c := NewLineConn("> ", func(ctx context.Context, line string) (string, error) { time.Sleep(time.Second); return "", nil })
	defer c.Close()
	_, _ = c.Write([]byte(strings.Repeat("a", maxLineRune+50)))
	c.mu.Lock()
	n := len(c.line)
	c.mu.Unlock()
	if n != maxLineRune {
		t.Fatalf("line length %d", n)
	}
}

func TestScreenTracksWhatTheTerminalShows(t *testing.T) {
	var s screen
	s.feed([]byte("gpon-olt# show vexx\x08\x08rsion\x1b[K"))
	if s.text() != "gpon-olt# show version" {
		t.Fatalf("%q", s.text())
	}
	s.feed([]byte("\r\n\x1b[1;33mPassword:\x1b[0m "))
	if s.text() != "Password:" {
		t.Fatalf("%q", s.text())
	}
	var tr tracker
	tr.scr = s
	if !tr.atPasswordPrompt() {
		t.Fatal("password prompt not recognised")
	}
	for _, p := range []string{"Enter password: ", "Password for admin:", "login: "} {
		var x screen
		x.feed([]byte(p))
		tr.scr = x
		if got := tr.atPasswordPrompt(); got != (p != "login: ") {
			t.Errorf("%q: %v", p, got)
		}
	}
}
