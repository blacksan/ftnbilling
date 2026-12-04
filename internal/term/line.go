package term

import (
	"context"
	"errors"
	"io"
	"strings"
	"sync"
	"unicode/utf8"
)

// LineExec runs one command line on the device and returns what it printed.
type LineExec func(ctx context.Context, line string) (string, error)

// LineConn gives a command-at-a-time device (the router, through its REST call) a terminal's feel: it edits the
// line the person types (cursor keys, history, Ctrl+U/K/A/E/L), echoes it, runs each line through exec as soon as
// Enter is pressed and prints the answer. It is NOT a shell on the device: each line is one separate call, so
// there is no state between lines (no "cd", no running program to interact with), and Ctrl+C abandons the wait for
// the answer (the router may still finish the command). Lines typed while a command runs wait their turn.
type LineConn struct {
	prompt string
	exec   LineExec

	mu     sync.Mutex
	cond   *sync.Cond
	out    []byte // bytes waiting for Read
	closed bool
	line   []rune
	cur    int
	hist   []string
	hpos   int // index into hist while browsing; len(hist) = the line being typed
	saved  []rune
	busy   bool
	queue  []queued
	cancel context.CancelFunc
	esc    int
	csi    []byte
	pend   []byte
	ctx    context.Context
	stop   context.CancelFunc
	cols   int // terminal width, for redrawing a line that wraps
	row    int // the row of the line the cursor is on (0 = the prompt row)
}

type queued struct {
	line   string
	echoed bool
}

const (
	maxHist     = 100
	maxQueue    = 50
	maxLineRune = 4096
	maxResult   = 1 << 20 // one command's output
	// maxPending bounds what waits for Read. Every editing key redraws the whole line, so a frame full of cursor
	// keys on a long line would otherwise make the server build hundreds of megabytes before the reader drains it.
	maxPending = 2 << 20
)

// NewLineConn starts a line session. prompt is printed before each line.
func NewLineConn(prompt string, exec LineExec) *LineConn {
	c := &LineConn{prompt: prompt, exec: exec, cols: 80}
	c.cond = sync.NewCond(&c.mu)
	c.ctx, c.stop = context.WithCancel(context.Background())
	c.hpos = 0
	c.emit(prompt)
	go c.worker()
	return c
}

// Resize records the width, so that a line longer than the terminal is redrawn over all the rows it uses.
func (c *LineConn) Resize(cols, rows int) {
	if cols < 10 {
		return
	}
	c.mu.Lock()
	c.cols = cols
	c.mu.Unlock()
}

func (c *LineConn) emit(s string) { c.out = append(c.out, s...); c.cond.Broadcast() }

// Read returns what the session printed.
func (c *LineConn) Read(p []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for len(c.out) == 0 && !c.closed {
		c.cond.Wait()
	}
	if len(c.out) == 0 {
		return 0, io.EOF
	}
	n := copy(p, c.out)
	c.out = c.out[n:]
	return n, nil
}

// Close ends the session.
func (c *LineConn) Close() error {
	c.mu.Lock()
	c.closed = true
	if c.cancel != nil {
		c.cancel()
	}
	c.cond.Broadcast()
	c.mu.Unlock()
	c.stop()
	return nil
}

// Write takes what the person typed.
func (c *LineConn) Write(b []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return 0, io.ErrClosedPipe
	}
	for _, x := range b {
		c.key(x)
	}
	c.cond.Broadcast()
	return len(b), nil
}

// redraw rewrites the prompt and the line, and puts the cursor back where it was. Callers hold mu and are idle.
// A line that wraps takes several rows: the cursor first goes up to the prompt's row, and everything from there down
// is erased and drawn again.
func (c *LineConn) redraw() {
	if c.busy || len(c.out) > maxPending {
		return // a redraw is a full rewrite of the line, so dropping one while the reader is behind is safe
	}
	s := ""
	if c.row > 0 {
		s += "\x1b[" + itoa(c.row) + "A"
	}
	s += "\r\x1b[J" + c.prompt + string(c.line)
	total := utf8.RuneCountInString(c.prompt) + len(c.line)
	end := 0
	if total > 0 {
		end = (total - 1) / c.cols
	}
	c.row = end
	if c.cur < len(c.line) {
		t := utf8.RuneCountInString(c.prompt) + c.cur
		tr := t / c.cols
		if up := end - tr; up > 0 {
			s += "\x1b[" + itoa(up) + "A"
		}
		s += "\x1b[" + itoa(t%c.cols+1) + "G"
		c.row = tr
	}
	c.emit(s)
}

// appendRune echoes one typed rune at the end of the line without redrawing it.
func (c *LineConn) appendRune(r rune) {
	c.emit(string(r))
	c.row = (utf8.RuneCountInString(c.prompt) + len(c.line) - 1) / c.cols
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [12]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

func (c *LineConn) key(x byte) {
	switch c.esc {
	case 1:
		if x == '[' || x == 'O' {
			c.esc, c.csi = 2, c.csi[:0]
			return
		}
		c.esc = 0
		return
	case 2:
		c.csi = append(c.csi, x)
		if x >= 0x40 && x <= 0x7e {
			c.esc = 0
			c.csiKey(string(c.csi))
		} else if len(c.csi) > 16 {
			c.esc = 0
		}
		return
	}
	switch {
	case x == 0x1b:
		c.esc = 1
	case x == '\r' || x == '\n':
		c.pend = c.pend[:0]
		c.enter()
	case x == 0x7f || x == 0x08:
		if c.cur > 0 {
			c.line = append(c.line[:c.cur-1], c.line[c.cur:]...)
			c.cur--
			c.redraw()
		}
	case x == 0x03: // Ctrl+C
		if c.busy {
			if c.cancel != nil {
				c.cancel()
			}
			c.queue = nil
			return
		}
		c.line, c.cur, c.hpos = c.line[:0], 0, len(c.hist)
		c.emit("^C\r\n")
		c.redraw()
	case x == 0x04: // Ctrl+D on an empty line ends the session
		if !c.busy && len(c.line) == 0 {
			c.emit("logout\r\n")
			c.closed = true
		}
	case x == 0x01:
		c.cur = 0
		c.redraw()
	case x == 0x05:
		c.cur = len(c.line)
		c.redraw()
	case x == 0x15:
		c.line, c.cur = c.line[c.cur:], 0
		c.redraw()
	case x == 0x0b:
		c.line = c.line[:c.cur]
		c.redraw()
	case x == 0x0c:
		c.emit("\x1b[2J\x1b[H")
		c.redraw()
	case x < 0x20:
	default:
		c.pend = append(c.pend, x)
		if !utf8.FullRune(c.pend) {
			if len(c.pend) > 4 {
				c.pend = c.pend[:0]
			}
			return
		}
		r, _ := utf8.DecodeRune(c.pend)
		c.pend = c.pend[:0]
		if len(c.line) >= maxLineRune {
			return
		}
		atEnd := c.cur == len(c.line)
		c.line = append(c.line, 0)
		copy(c.line[c.cur+1:], c.line[c.cur:])
		c.line[c.cur] = r
		c.cur++
		if atEnd && !c.busy && len(c.line) > 1 { // the first rune redraws, so the prompt is on screen
			c.appendRune(r)
		} else {
			c.redraw()
		}
	}
}

func (c *LineConn) csiKey(seq string) {
	switch seq {
	case "A", "B":
		if c.busy || len(c.hist) == 0 {
			return
		}
		if c.hpos == len(c.hist) {
			c.saved = append(c.saved[:0], c.line...)
		}
		if seq == "A" && c.hpos > 0 {
			c.hpos--
		} else if seq == "B" && c.hpos < len(c.hist) {
			c.hpos++
		} else {
			return
		}
		if c.hpos == len(c.hist) {
			c.line = append(c.line[:0], c.saved...)
		} else {
			c.line = []rune(c.hist[c.hpos])
		}
		c.cur = len(c.line)
		c.redraw()
	case "C":
		if c.cur < len(c.line) {
			c.cur++
			c.redraw()
		}
	case "D":
		if c.cur > 0 {
			c.cur--
			c.redraw()
		}
	case "H", "1~":
		c.cur = 0
		c.redraw()
	case "F", "4~":
		c.cur = len(c.line)
		c.redraw()
	case "3~":
		if c.cur < len(c.line) {
			c.line = append(c.line[:c.cur], c.line[c.cur+1:]...)
			c.redraw()
		}
	}
}

func (c *LineConn) enter() {
	text := strings.TrimSpace(string(c.line))
	echoed := !c.busy
	if echoed {
		c.emit("\r\n")
		c.row = 0
	}
	c.line, c.cur = c.line[:0], 0
	c.hpos = len(c.hist)
	if text == "" {
		c.redraw()
		return
	}
	if n := len(c.hist); n == 0 || c.hist[n-1] != text {
		c.hist = append(c.hist, text)
		if len(c.hist) > maxHist {
			c.hist = c.hist[len(c.hist)-maxHist:]
		}
	}
	c.hpos = len(c.hist)
	if len(c.queue) >= maxQueue {
		c.emit("\r\n(too many lines waiting: the last one was dropped)\r\n")
		c.redraw()
		return
	}
	c.queue = append(c.queue, queued{text, echoed})
	c.cond.Broadcast()
}

func (c *LineConn) worker() {
	for {
		c.mu.Lock()
		for len(c.queue) == 0 && !c.closed {
			c.cond.Wait()
		}
		if c.closed {
			c.mu.Unlock()
			return
		}
		q := c.queue[0]
		c.queue = c.queue[1:]
		ctx, cancel := context.WithCancel(c.ctx)
		c.cancel, c.busy = cancel, true
		if !q.echoed {
			c.emit(c.prompt + q.line + "\r\n")
		}
		c.mu.Unlock()

		low := strings.ToLower(q.line)
		var out string
		var err error
		if low == "quit" || low == "exit" || low == "logout" {
			err = errQuit
		} else {
			out, err = c.exec(ctx, q.line)
		}
		cancelled := ctx.Err() != nil
		cancel()

		c.mu.Lock()
		c.cancel, c.busy = nil, false
		switch {
		case errors.Is(err, errQuit):
			c.emit("logout\r\n")
			c.closed = true
		case cancelled && c.ctx.Err() == nil:
			c.emit("^C\r\n\x1b[33m(stopped waiting; the router may still finish the command)\x1b[0m\r\n")
		case err != nil:
			c.emit("\x1b[31m" + crlf(clean(err.Error())) + "\x1b[0m\r\n")
		default:
			if out = strings.TrimRight(clean(out), "\r\n \t"); out != "" {
				c.emit(crlf(out) + "\r\n")
			}
		}
		if !c.closed && len(c.queue) == 0 {
			c.redraw()
		}
		c.cond.Broadcast()
		c.mu.Unlock()
	}
}

var errQuit = errors.New("quit")

// clean makes a device's text safe to print: valid UTF-8, no escape or other control characters (the line editor
// draws its own), at most maxResult bytes.
func clean(s string) string {
	if len(s) > maxResult {
		s = s[:maxResult] + "\n... (output cut at 1 MiB)"
	}
	s = strings.ToValidUTF8(s, "?")
	return strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' || r >= 0x20 && r != 0x7f && !(r >= 0x80 && r < 0xa0) {
			return r
		}
		if r == '\r' {
			return -1
		}
		return '?'
	}, s)
}

func crlf(s string) string { return strings.ReplaceAll(s, "\n", "\r\n") }
