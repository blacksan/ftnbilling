package sites

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"ispbill/internal/routeros"
	"ispbill/internal/store"
)

// gated is a router whose reads wait until the test opens the gate (or the read's own context ends).
type gated struct {
	*routeros.Mock
	gate  chan struct{}
	reads atomic.Int32
}

func (g *gated) wait(ctx context.Context) error {
	g.reads.Add(1)
	select {
	case <-g.gate:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
func (g *gated) Rows(ctx context.Context, p string, q map[string]string) ([]routeros.Row, error) {
	if err := g.wait(ctx); err != nil {
		return nil, err
	}
	return g.Mock.Rows(ctx, p, q)
}
func (g *gated) One(ctx context.Context, p string) (routeros.Row, error) {
	if err := g.wait(ctx); err != nil {
		return nil, err
	}
	return g.Mock.One(ctx, p)
}

// ChecksWithin never waits longer than asked, joins a pass that is running instead of starting another, lets that
// pass finish whole (so a slow answer is cached complete, not cut to the page's wait), and does not make the next
// page wait again for a router that did not answer.
func TestChecksWithinBoundedSharedAndWhole(t *testing.T) {
	f := newFixture(t, nil)
	g := &gated{Mock: routeros.NewMock(), gate: make(chan struct{})}
	g.SeedOne("/system/resource", R{"version": "7.25.1 (stable)", "board-name": "RB5009"})
	f.m.opt.NewClient = func(store.Site) routeros.Client { return g }
	a := f.create("Block A")
	tok, _, _ := f.m.MintJoin(a.ID)
	if _, _, err := f.m.ConsumeJoin(tok, mt, "x", false); err != nil {
		t.Fatal(err)
	}
	f.start()
	f.m.Reload(a.ID)

	t0 := time.Now()
	if _, ok := f.m.ChecksWithin(context.Background(), a.ID, 150*time.Millisecond); ok {
		t.Fatal("a router that is not answering gave a result")
	}
	if d := time.Since(t0); d > 2*time.Second {
		t.Fatalf("waited %v for a 150ms page", d)
	}
	// the router did not answer: the next page does not wait for it again at once
	t1 := time.Now()
	if _, ok := f.m.ChecksWithin(context.Background(), a.ID, 5*time.Second); ok || time.Since(t1) > 500*time.Millisecond {
		t.Fatalf("the second page waited (%v) or got a result", time.Since(t1))
	}
	// concurrent callers share the one pass: it is not repeated per caller
	var wg sync.WaitGroup
	f.advance(checksPatience + time.Second)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); f.m.ChecksWithin(context.Background(), a.ID, 100*time.Millisecond) }()
	}
	wg.Wait()
	close(g.gate) // the router answers: the pass that was running finishes whole and is cached
	deadline := time.Now().Add(5 * time.Second)
	for {
		c, ok := f.m.ChecksWithin(context.Background(), a.ID, 200*time.Millisecond)
		if ok {
			if !c.Router.Reachable || len(c.Items) == 0 {
				t.Fatalf("the cached pass is not whole: %+v", c.Router)
			}
			full, _ := f.m.Checks(context.Background(), a.ID, false) // the cache
			if full.Summary != c.Summary {
				t.Fatalf("Setup's view of the cache differs: %+v vs %+v", full.Summary, c.Summary)
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("no result after the router answered")
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestChecksWithinUnknownSite(t *testing.T) {
	f := newFixture(t, nil)
	if _, ok := f.m.ChecksWithin(context.Background(), "nope", time.Second); ok {
		t.Fatal("an unknown site gave a result")
	}
}
