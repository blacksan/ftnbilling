package store

import (
	"context"
	"time"
)

// PPPoESession is the current RADIUS session state of one subscriber, keyed by
// the PPPoE username (= account Code), read from FreeRADIUS accounting (radacct).
// It is the pppoe data plane's answer to "is this subscriber online, and since
// when" -- the equivalent of the DHCP lease + queue counters for ipoe. Available
// only on a backend that has the radacct table (Postgres); the file backend
// reports none.
type PPPoESession struct {
	Online    bool      // a RADIUS session is currently open (Acct-Stop not yet seen)
	LastSeen  time.Time // most recent Interim-Update / Start / Stop for this username
	InOctets  int64     // bytes received by the subscriber in the latest session
	OutOctets int64     // bytes sent by the subscriber in the latest session
	FramedIP  string    // the address the session holds ("" if none)
}

// PPPoESessions returns the latest RADIUS session per PPPoE username (= account
// Code). On a backend without RADIUS accounting (the JSON file backend, or a
// test backend) it returns (nil, nil), so callers treat "no data" as "unknown".
func (s *Store) PPPoESessions(ctx context.Context) (map[string]PPPoESession, error) {
	if q, ok := s.b.(interface {
		PPPoESessions(context.Context) (map[string]PPPoESession, error)
	}); ok {
		return q.PPPoESessions(ctx)
	}
	return nil, nil
}
