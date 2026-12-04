package term

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

// The tracker is what the transcript is made from. It follows two streams of one session:
//
//   - the bytes the person types, split into lines (backspace, Ctrl+U and Ctrl+C edit the line; Tab and the arrow
//     keys are written into it as <Tab>, <Up> ... because the device, not this server, completes a name or recalls
//     an older line);
//   - what the device prints, kept as the one line a screen would show now (the prompt and what the device echoed
//     of the line), so a line completed or recalled on the device is logged as it stands, and so that a line typed
//     where the device printed a password prompt is recognised and never logged.
type tracker struct {
	redact   func(string) string
	maxLines int
	lines    int

	typed   []rune
	marked  bool // the line holds a <Tab>, <Up> ...: the device edited it
	esc     int  // 0 none, 1 after ESC, 2 inside a CSI sequence
	csi     []byte
	pending []byte // an incomplete UTF-8 rune
	scr     screen
}

func newTracker(maxLines int, redact func(string) string) *tracker {
	if redact == nil {
		redact = func(s string) string { return s }
	}
	return &tracker{maxLines: maxLines, redact: redact}
}

func (t *tracker) feedOutput(b []byte) { t.scr.feed(b) }

// maxLogLine bounds one logged line, maxTyped the line being typed (a client that sends bytes and never a Return).
const (
	maxLogLine = 1000
	maxTyped   = 4 * maxLogLine
)

var pwPrompt = regexp.MustCompile(`(?i)(pass(word|phrase|code)?|secret|pin)\s*(for [^:]{0,40})?\s*[:?>]?\s*$`)

// atPasswordPrompt reports whether the device's last line asks for a secret.
func (t *tracker) atPasswordPrompt() bool { return pwPrompt.MatchString(t.scr.text()) }

// feedInput takes the bytes the person typed. It returns the lines they completed, ready to log, and over when the
// line limit is passed (the line that passes it is not returned: the session ends before it reaches the device).
func (t *tracker) feedInput(b []byte) (committed []string, over bool) {
	for _, c := range b {
		switch t.esc {
		case 1:
			if c == '[' || c == 'O' {
				t.esc, t.csi = 2, t.csi[:0]
				continue
			}
			t.esc = 0
			t.mark("Esc")
			// fall through: c is an ordinary byte (Alt+key)
		case 2:
			t.csi = append(t.csi, c)
			if c >= 0x40 && c <= 0x7e {
				t.esc = 0
				t.mark(csiName(t.csi))
			} else if len(t.csi) > 16 {
				t.esc = 0
			}
			continue
		}
		switch {
		case c == 0x1b:
			t.esc = 1
		case c == '\r' || c == '\n':
			t.flushRune()
			if l, ok := t.commit(); ok {
				if t.lines >= t.maxLines {
					return committed, true
				}
				t.lines++
				committed = append(committed, l)
			}
		case c == 0x7f || c == 0x08:
			t.flushRune()
			if n := len(t.typed); n > 0 {
				t.typed = t.typed[:n-1]
			}
		case c == 0x03: // Ctrl+C: the line is dropped, and says so
			t.flushRune()
			t.typed = append(t.typed[:0], []rune("^C")...)
			if t.lines >= t.maxLines {
				return committed, true
			}
			t.lines++
			committed = append(committed, "^C")
			t.typed, t.marked = t.typed[:0], false
		case c == 0x15: // Ctrl+U
			t.typed, t.marked = t.typed[:0], false
		case c == '\t':
			t.mark("Tab")
		case c < 0x20: // another control key
			t.mark("^" + string(rune('@'+c)))
		default:
			t.pending = append(t.pending, c)
			if utf8.FullRune(t.pending) {
				r, _ := utf8.DecodeRune(t.pending)
				if len(t.typed) < maxTyped { // a client that never sends Enter must not grow this without bound
					t.typed = append(t.typed, r)
				}
				t.pending = t.pending[:0]
			} else if len(t.pending) > 4 {
				t.pending = t.pending[:0]
			}
		}
	}
	return committed, false
}

func (t *tracker) flushRune() { t.pending = t.pending[:0] }

func (t *tracker) mark(name string) {
	if len(t.typed) < maxTyped {
		t.typed = append(t.typed, []rune("<"+name+">")...)
	}
	t.marked = true
}

func csiName(seq []byte) string {
	s := string(seq)
	switch s {
	case "A":
		return "Up"
	case "B":
		return "Down"
	case "C":
		return "Right"
	case "D":
		return "Left"
	case "H", "1~":
		return "Home"
	case "F", "4~":
		return "End"
	case "3~":
		return "Del"
	}
	return "Key"
}

// commit turns the typed line into the text that is logged, and clears it.
func (t *tracker) commit() (string, bool) {
	typed := string(t.typed)
	marked := t.marked
	t.typed, t.marked = t.typed[:0], false
	screen := strings.TrimSpace(t.scr.text())
	// A password prompt is a prompt the device did NOT echo: when the screen shows what was typed, the device echoed
	// it, so this is an ordinary command that merely ends in a word like "password" or "pin" — log it as it was typed.
	hidden := t.atPasswordPrompt() && !(typed != "" && strings.Contains(screen, typed))
	if typed == "" && !hidden {
		return "", false // an empty Enter
	}
	if hidden {
		return "[hidden: typed at a password prompt]", true
	}
	line := typed
	if marked && screen != "" {
		line = typed + "   [on screen: " + screen + "]"
	}
	line = t.redact(line)
	if r := []rune(line); len(r) > maxLogLine {
		line = string(r[:maxLogLine]) + "..."
	}
	return line, true
}

// screen is the single line a terminal would show after the device's output so far: printable text at a cursor,
// CR, backspace, erase to the end of the line and cursor moves left and right. A new line starts it again.
type screen struct {
	line []rune
	col  int
	st   int // 0 text, 1 ESC, 2 CSI, 3 OSC
	csi  []byte
	pend []byte
}

const maxCols = 1024

func (s *screen) text() string { return strings.TrimRight(string(s.line), " ") }

func (s *screen) put(r rune) {
	if s.col >= maxCols {
		return
	}
	for len(s.line) < s.col {
		s.line = append(s.line, ' ')
	}
	if s.col < len(s.line) {
		s.line[s.col] = r
	} else {
		s.line = append(s.line, r)
	}
	s.col++
}

func (s *screen) feed(b []byte) {
	for _, c := range b {
		switch s.st {
		case 1:
			switch c {
			case '[':
				s.st, s.csi = 2, s.csi[:0]
			case ']':
				s.st = 3
			default:
				s.st = 0
			}
			continue
		case 2:
			s.csi = append(s.csi, c)
			if c >= 0x40 && c <= 0x7e {
				s.st = 0
				s.doCSI(c)
			} else if len(s.csi) > 24 {
				s.st = 0
			}
			continue
		case 3:
			if c == 7 || c == 0x1b {
				s.st = 0
			}
			continue
		}
		switch {
		case c == 0x1b:
			s.st = 1
		case c == '\n':
			s.line, s.col = s.line[:0], 0
		case c == '\r':
			s.col = 0
		case c == 8 || c == 0x7f:
			if s.col > 0 {
				s.col--
			}
		case c < 0x20:
		default:
			s.pend = append(s.pend, c)
			if utf8.FullRune(s.pend) {
				r, _ := utf8.DecodeRune(s.pend)
				s.pend = s.pend[:0]
				s.put(r)
			} else if len(s.pend) > 4 {
				s.pend = s.pend[:0]
			}
		}
	}
}

func (s *screen) doCSI(final byte) {
	n := 1
	arg := strings.TrimRight(string(s.csi[:len(s.csi)-1]), ";")
	if arg != "" {
		v := 0
		for _, d := range arg {
			if d < '0' || d > '9' {
				v = -1
				break
			}
			v = v*10 + int(d-'0')
			if v > 5000 {
				v = 5000
			}
		}
		if v >= 0 {
			n = v
		}
	}
	switch final {
	case 'C':
		s.col = min(s.col+max(n, 1), maxCols)
	case 'D':
		s.col = max(s.col-max(n, 1), 0)
	case 'G':
		s.col = min(max(n-1, 0), maxCols)
	case 'K':
		switch arg {
		case "", "0":
			if s.col < len(s.line) {
				s.line = s.line[:s.col]
			}
		case "1":
			for i := 0; i < s.col && i < len(s.line); i++ {
				s.line[i] = ' '
			}
		case "2":
			s.line = s.line[:0]
		}
	case 'J':
		if arg == "2" || arg == "3" {
			s.line, s.col = s.line[:0], 0
		}
	}
}
