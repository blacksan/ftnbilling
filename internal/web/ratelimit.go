package web

import (
	"sort"
	"sync"
	"time"
)

// limiter is a small per-key sliding-window rate limiter.
type limiter struct {
	mu   sync.Mutex
	n    int
	win  time.Duration
	hits map[string][]time.Time
}

const limiterCap = 5000

// evictLocked drops the keys that were quiet the longest (never all of them,
// which would hand every busy client a fresh allowance).
func (l *limiter) evictLocked(now time.Time) {
	type kv struct {
		k string
		t time.Time
	}
	all := make([]kv, 0, len(l.hits))
	for k, ts := range l.hits {
		last := time.Time{}
		if len(ts) > 0 {
			last = ts[len(ts)-1]
		}
		if now.Sub(last) >= l.win {
			delete(l.hits, k)
			continue
		}
		all = append(all, kv{k, last})
	}
	if len(l.hits) <= limiterCap {
		return
	}
	sort.Slice(all, func(i, j int) bool { return all[i].t.Before(all[j].t) })
	for _, x := range all[:len(all)-limiterCap*9/10] {
		delete(l.hits, x.k)
	}
}

func newLimiter(n int, win time.Duration) *limiter {
	return &limiter{n: n, win: win, hits: map[string][]time.Time{}}
}

func (l *limiter) allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	keep := l.hits[key][:0]
	for _, t := range l.hits[key] {
		if now.Sub(t) < l.win {
			keep = append(keep, t)
		}
	}
	if len(keep) >= l.n {
		l.hits[key] = keep
		return false
	}
	l.hits[key] = append(keep, now)
	if len(l.hits) > limiterCap {
		l.evictLocked(now)
	}
	return true
}
