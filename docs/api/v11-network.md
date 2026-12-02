# Fleet network series

One read-only call for the admin app: the WAN throughput and ping latency of every router in scope, added up per bucket. Role: viewer (any signed-in user). Bearer token as for the rest of `/api/v1`. The route is registered in `internal/web/api_network.go`.

It replaces the app's own aggregate (one QoE request per router per minute, then the intersection of their buckets and the mean of the router means) with the figures the web Overview draws in its Network group, computed on the server by the same code (`metrics.SumNet`).

## Where the numbers come from

Nothing new is stored. Each router's metrics collector already keeps its WAN port counters and its ping results per bucket (the series behind `GET /api/v1/sites/{id}/qoe` and the Usage and quality page). For each router in scope the server reads that series for the period (`metrics.NetSeries`), and then for each bucket:

- **Throughput** (`down_bps`, `up_bps`): the sum of the routers' WAN rates. A router with no reading in the bucket adds nothing. The bucket is `null` only when no router has a reading. The rate is the bytes moved in the bucket divided by its length, in bit/s: the average, not the peak. "Down" is the WAN's receive side (from the internet to the customers).
- **Latency** (`latency_ms`): the average round trip over **every ping reply** in the bucket, from all routers and all ping targets. A router that got many replies weighs more than one that got few. This is not the mean of the router averages. `null` when no reply came back in the bucket. Two decimals.
- **Buckets** are the same bucket grid for every router: the whole window, whether or not a router has data in it. `t` lists every bucket start, oldest first, RFC 3339 UTC; `down_bps`, `up_bps` and `latency_ms` always have the same length as `t`.

`now` holds the readings of right now, by the same rules: the sum of the live WAN rates of the routers sampled in the last 5 minutes, and the average of the latest round trip of every ping target that answered in the last 5 minutes. Each field is `null` when there is no such reading.

`routers_total` counts the routers in scope (every router that is not removed, or the one named by `?site=`). `routers_included` counts the ones that contributed at least one throughput or ping sample to the period. A router that is not collecting (paused, not joined) or has no sample yet is in the total and not included. Removed routers are never in scope.

## Period

`?period=` takes the same values as `GET /api/v1/availability`: `today` (also `24h` or empty: since midnight EAT, 5-minute buckets), `7d` (hourly buckets from 7 days ago) or `30d` (daily buckets, the last 30 EAT days, today included). Anything else answers 400 `validation_failed` with `fields.period`. `bucket_s` is 300, 3600 or 86400.

## `GET /api/v1/network/series?period=&site=`

`?site=` narrows it to one router. An unknown or removed router answers 404 `not_found`. Without a token: 401.

```json
{
  "period": "7d",
  "from": "2026-11-25T09:00:00Z",
  "to": "2026-12-02T09:14:03Z",
  "bucket_s": 3600,
  "t": ["2026-11-25T09:00:00Z", "2026-11-25T10:00:00Z", "..."],
  "down_bps": [41250000, null, "..."],
  "up_bps": [5120000, null, "..."],
  "latency_ms": [18.42, null, "..."],
  "routers_total": 3,
  "routers_included": 2,
  "now": {"down_bps": 63500000, "up_bps": 8200000, "latency_ms": 17.9}
}
```

Rates are whole bit/s, rounded to the nearest. The response is never cached by the server: each call reads the collectors' current series.
