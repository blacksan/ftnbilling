package pgstore

import (
	"context"
	"time"

	"ispbill/internal/store"
)

// PPPoESessions reads the latest FreeRADIUS session per username from radacct
// (one row per username: the most recently updated session). "online" is that
// session still being open. It is the pppoe equivalent of the DHCP lease view.
func (b *Backend) PPPoESessions(ctx context.Context) (map[string]store.PPPoESession, error) {
	rows, err := b.pool.Query(ctx, `
		SELECT DISTINCT ON (username)
		       username,
		       acctstoptime IS NULL                                  AS online,
		       coalesce(acctupdatetime, acctstoptime, acctstarttime) AS last_seen,
		       coalesce(acctinputoctets, 0)                          AS in_octets,
		       coalesce(acctoutputoctets, 0)                         AS out_octets,
		       coalesce(host(framedipaddress), '')                   AS framed_ip
		FROM   radacct
		WHERE  username <> ''
		ORDER  BY username, coalesce(acctupdatetime, acctstarttime) DESC NULLS LAST`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]store.PPPoESession{}
	for rows.Next() {
		var u string
		var se store.PPPoESession
		var ls *time.Time
		if err := rows.Scan(&u, &se.Online, &ls, &se.InOctets, &se.OutOctets, &se.FramedIP); err != nil {
			return nil, err
		}
		if ls != nil {
			se.LastSeen = *ls
		}
		out[u] = se
	}
	return out, rows.Err()
}
