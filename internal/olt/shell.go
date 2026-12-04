package olt

import (
	"context"
	"errors"
	"io"
	"sync"
	"time"
)

// Shell is a live, interactive CLI session with an OLT for a person at a terminal (the Tools page's live terminal).
// The server logs in with the stored login and enable passwords, exactly as the scripted sessions do, raises to the
// privileged prompt and then hands the raw byte stream over: what the OLT prints is what the person sees, and every
// key they type goes straight to the OLT. While the shell is open it holds the OLT's one session slot (nothing else
// logs in to that OLT meanwhile) and one of the server's OLT sessions.
type Shell struct {
	mu      sync.Mutex
	sess    *Session
	pending []byte
	done    chan struct{}
	once    sync.Once
	fin     chan struct{} // closed when the session has been released
}

// ShellOpenTimeout bounds waiting for the OLT's slot, the login and the enable step.
var ShellOpenTimeout = 45 * time.Second

// OpenShell logs in to the OLT and returns the open shell; by names the person, for the notice that the OLT is held.
// Only one shell can be open at a time over all OLTs. Close it to release the OLT.
func (s *Service) OpenShell(ctx context.Context, id string, cols, rows int, by string) (*Shell, error) {
	sh := &Shell{done: make(chan struct{}), fin: make(chan struct{})}
	ready := make(chan error, 1)
	octx, cancel := context.WithTimeout(ctx, ShellOpenTimeout)
	defer cancel()
	go func() {
		defer close(sh.fin)
		err := s.withSession(octx, id, true, func(o *opened) error {
			if err := s.takeShell(id, by); err != nil {
				return err
			}
			defer s.dropShell(id)
			if err := o.sess.Raise(octx, ModePriv); err != nil {
				return err
			}
			o.sess.resizeTerm(cols, rows)
			sh.mu.Lock()
			sh.sess = o.sess
			sh.mu.Unlock()
			// what the login left in the buffer is not shown; a Return makes the OLT print a fresh prompt
			_ = o.sess.write("")
			ready <- nil
			<-sh.done
			return nil
		})
		if err != nil {
			select {
			case ready <- err:
			default:
			}
		}
	}()
	select {
	case err := <-ready:
		if err != nil {
			return nil, err
		}
		return sh, nil
	case <-octx.Done():
		sh.Close()
		return nil, errors.New("the OLT did not log in in time")
	}
}

// Read returns what the OLT printed.
func (sh *Shell) Read(p []byte) (int, error) {
	if len(sh.pending) > 0 {
		n := copy(p, sh.pending)
		sh.pending = sh.pending[n:]
		return n, nil
	}
	c, ok := <-sh.sess.in
	if !ok {
		sh.sess.mu.Lock()
		err := sh.sess.rerr
		sh.sess.mu.Unlock()
		if err == nil {
			err = io.EOF
		}
		return 0, err
	}
	n := copy(p, c)
	sh.pending = c[n:]
	return n, nil
}

// Write sends what the person typed to the OLT, unchanged.
func (sh *Shell) Write(p []byte) (int, error) { return sh.sess.rw.Write(p) }

// Resize tells the OLT the terminal's size.
func (sh *Shell) Resize(cols, rows int) { sh.sess.resizeTerm(cols, rows) }

// Close ends the session and releases the OLT.
func (sh *Shell) Close() error {
	sh.once.Do(func() {
		close(sh.done)
		sh.mu.Lock()
		sess := sh.sess
		sh.mu.Unlock()
		if sess != nil {
			sess.Close()
		}
	})
	<-sh.fin
	return nil
}

func (s *Session) resizeTerm(cols, rows int) {
	if r, ok := s.rw.(interface{ Resize(cols, rows int) error }); ok && cols > 0 && rows > 0 {
		_ = r.Resize(cols, rows)
	}
}
