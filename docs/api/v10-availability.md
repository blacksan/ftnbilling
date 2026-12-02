# Router availability over time

Two read-only calls for the admin app. Role: viewer (any signed-in user; every user may see every router, as on `GET /routers`). Bearer token as for the rest of `/api/v1`. Routes are registered in `internal/web/api_availability.go`.

## Where the numbers come from

Nothing new is stored and there is no migration. The fleet monitor (`internal/fleet`) already probes every joined router's API through its tunnel every 30 s and adds each probe to that router's series in `DATA/fleet.json` (`N` probes, `Loss` += 100 for a probe that failed) at three resolutions: 5-minute buckets kept 48 hours, hourly kept 14 days, daily (EAT midnight) kept 400 days. A bucket's availability is the share of probes the router answered, `100 - Loss / N`. This is the same rule as `uptime_30d_pct` on `GET /routers/{id}` and the Uptime page, so chart and figure always agree.

- **Per router:** percent up per bucket; `null` where the router was not probed (not joined yet, paused, the server was down).
- **Aggregate:** per bucket, the average of the per-router figures over the routers probed in that bucket, which is the share of routers up. A router that did not exist yet, or was paused, is left out of that bucket; it is not counted as down. `null` when no router was probed.
- **Overall:** for the whole window, each router's share of all its probes that answered; the aggregate overall is the average over the routers with probes.

## Period

`?period=` takes `today` (also `24h` or empty: since midnight EAT, 5-minute buckets), `7d` (hourly buckets from 7 days ago) or `30d` (daily buckets, the last 30 EAT days, today included). Anything else answers 400 `validation_failed` with `fields.period`. These are the windows of the Usage and quality page (`metrics.Window`). EAT has no daylight saving: a daily bucket is always 86,400 s and starts at 00:00 EAT.

`t` lists **every** bucket start of the window, oldest first, as RFC 3339 UTC. `pct` is parallel to it. `bucket_s` is 300, 3600 or 86400. Percentages have at most two decimals.

When the fleet monitor is not running (`monitor: false`), `t` and `pct` are empty, overall figures are null and every status is `unknown`.

## `GET /api/v1/availability?period=&site=`

The aggregate for every router that is not removed, or for one router with `?site=` (or `?router=`). An unknown or removed router answers 404 `not_found`.

```json
{
  "period": "7d",
  "from": "2026-11-25T09:00:00Z",
  "to": "2026-12-02T09:14:03Z",
  "bucket_s": 3600,
  "monitor": true,
  "t": ["2026-11-25T09:00:00Z", "2026-11-25T10:00:00Z", "..."],
  "pct": [100, 99.17, null, "..."],
  "overall_pct": 99.62,
  "up_now": 2,
  "total": 3,
  "routers": [
    {"id": "s_ab12", "name": "Lavington Heights", "status": "up", "overall_pct": 99.95},
    {"id": "s_cd34", "name": "Riverside Court", "status": "down", "overall_pct": 98.1},
    {"id": "s_ef56", "name": "New block", "status": "unknown", "overall_pct": null}
  ]
}
```

`up_now` counts the routers whose monitor status is `up` now (three failed probes make a router `down`, two good ones `up` again); `total` is the number of routers in scope. `status` is `up`, `down` or `unknown`.

## `GET /api/v1/routers/{id}/availability?period=`

Also served at `/api/v1/sites/{id}/availability`. 404 `not_found` for an unknown or removed router.

```json
{
  "router_id": "s_ab12",
  "name": "Lavington Heights",
  "period": "today",
  "from": "2026-12-01T21:00:00Z",
  "to": "2026-12-02T09:14:03Z",
  "bucket_s": 300,
  "monitor": true,
  "t": ["2026-12-01T21:00:00Z", "2026-12-01T21:05:00Z", "..."],
  "pct": [100, 100, 80, null, "..."],
  "overall_pct": 99.8,
  "status": "up",
  "up_now": 1,
  "total": 1
}
```

## Web

The same figures draw the "Routers up" chart in the Network group of the Overview (last 7 days, for the routers in the header's scope) and the Availability panel on a router's page and on the Uptime page (Today, 7 days, 30 days): a stepped line on a 0 to 100 % axis, 24-hour HH:mm EAT labels.
