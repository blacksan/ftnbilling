package web_test

import (
	"testing"

	"ispbill/internal/store"
)

// GET /api/v1/availability and /api/v1/routers/{id}/availability: sign-in required, any role may read,
// one bucket grid for the period, null where a router was not probed, the routers up now of all.
func TestAPIAvailability(t *testing.T) {
	r := newOpsRig(t)
	a := r.joined(t, "Alpha Court", "10.99.0.2", true)
	b := r.joined(t, "Beta Heights", "10.99.0.3", false)
	r.probe(4)
	vw := seedUser(t, r.srv, r.st, "vic", store.RoleViewer, longPW)
	tok := r.apiLogin(t, vw, "install-view").Access

	if got := r.call("", "GET", "/availability", nil, nil); got.Status != 401 {
		t.Fatalf("no token: %d", got.Status)
	}
	if got := r.call(tok, "GET", "/availability?period=1y", nil, nil); got.Status != 422 && got.Status != 400 {
		t.Fatalf("bad period: %d %s", got.Status, got.Raw)
	}
	if got := r.call(tok, "GET", "/availability?site=nope", nil, nil); got.Status != 404 {
		t.Fatalf("unknown site: %d", got.Status)
	}
	if got := r.call(tok, "GET", "/routers/nope/availability", nil, nil); got.Status != 404 {
		t.Fatalf("unknown router: %d", got.Status)
	}

	for _, period := range []string{"", "today", "7d", "30d"} {
		j := r.call(tok, "GET", "/availability?period="+period, nil, nil).JSON(t)
		ts, pct := j["t"].([]any), j["pct"].([]any)
		if len(ts) == 0 || len(ts) != len(pct) || j["monitor"] != true {
			t.Fatalf("%q: %d buckets, %d values, monitor %v", period, len(ts), len(pct), j["monitor"])
		}
		if j["total"].(float64) != 2 || j["up_now"].(float64) > 2 || len(j["routers"].([]any)) != 2 {
			t.Errorf("%q: up %v of %v", period, j["up_now"], j["total"])
		}
		last := pct[len(pct)-1]
		if last == nil || last.(float64) != 50 {
			t.Errorf("%q: the current bucket should read 50%% (one router answers, one does not): %v", period, last)
		}
	}
	j := r.call(tok, "GET", "/availability?site="+a.ID, nil, nil).JSON(t)
	if j["total"].(float64) != 1 {
		t.Errorf("scoped to one router: total %v", j["total"])
	}
	one := r.call(tok, "GET", "/routers/"+b.ID+"/availability?period=7d", nil, nil)
	if one.Status != 200 {
		t.Fatalf("router: %d %s", one.Status, one.Raw)
	}
	jb := one.JSON(t)
	pb := jb["pct"].([]any)
	if jb["router_id"] != b.ID || jb["name"] != "Beta Heights" || jb["bucket_s"].(float64) != 3600 || len(pb) != len(jb["t"].([]any)) {
		t.Fatalf("router shape: %s", one.Raw)
	}
	if v := pb[len(pb)-1]; v == nil || v.(float64) != 0 {
		t.Errorf("Beta never answered: %v", v)
	}
	for _, k := range []string{"status", "overall_pct", "up_now", "total", "from", "to", "period"} {
		if _, ok := jb[k]; !ok {
			t.Errorf("router reply lacks %q", k)
		}
	}
	// the /sites alias answers the same
	if got := r.call(tok, "GET", "/sites/"+a.ID+"/availability", nil, nil); got.Status != 200 {
		t.Errorf("sites alias: %d", got.Status)
	}
	// a removed router is not counted and cannot be asked for
	r.st.Update(func(d *store.Data) error { s := d.Sites[b.ID]; s.Removed = true; d.Sites[b.ID] = s; return nil })
	if j := r.call(tok, "GET", "/availability", nil, nil).JSON(t); j["total"].(float64) != 1 {
		t.Errorf("removed router still counted: %v", j["total"])
	}
	if got := r.call(tok, "GET", "/routers/"+b.ID+"/availability", nil, nil); got.Status != 404 {
		t.Errorf("removed router: %d", got.Status)
	}
}
