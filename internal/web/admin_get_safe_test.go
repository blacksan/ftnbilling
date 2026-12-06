package web_test

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"

	"ispbill/internal/store"
)

// waitFor polls f until it is true (3 seconds at most).
func waitFor(t *testing.T, f func() bool) {
	t.Helper()
	for i := 0; i < 300; i++ {
		if f() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("timed out")
}

// Nothing a browser can be sent to with a plain link (a GET) may change state:
// the admin's cookies are SameSite=Strict, but a link or an image on any page
// the signed-in admin opens must still never be able to change anything.
func TestAdminGETsDoNotChangeState(t *testing.T) {
	r := newApp(t, true)
	files, _ := filepath.Glob("*.go")
	re := regexp.MustCompile(`(?:\bget\(|"GET )"?(/admin[^" ?]*)`)
	paths := map[string]bool{"/admin/logout": true}
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		b, _ := os.ReadFile(f)
		for _, m := range re.FindAllStringSubmatch(string(b), -1) {
			paths[m[1]] = true
		}
	}
	if len(paths) < 40 {
		t.Fatalf("only %d admin GET routes found: the scan is broken", len(paths))
	}
	snap := func(skipAudit bool) string {
		var out string
		r.st.View(func(d *store.Data) {
			cp := *d
			cp.AdminSessions = nil // last-seen times move on every request
			if skipAudit {
				// A voucher sheet print is read-only but writes its audit line (security-fixes M-3).
				cp.Events, cp.EventSeq = nil, 0
			}
			b, _ := json.Marshal(cp)
			out = string(b)
		})
		return out
	}
	var list []string
	for p := range paths {
		list = append(list, p)
	}
	sort.Strings(list)
	t.Logf("%d admin GET routes: %s", len(list), strings.Join(list, " "))
	for _, p := range list {
		if p == "/admin/logout" || strings.Contains(p, "{") {
			continue
		}
		skip := p == "/admin/vouchers/print"
		before := snap(skip)
		resp := r.admin("GET", p+"?id="+r.site, nil)
		io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
		if after := snap(skip); after != before {
			t.Errorf("GET %s changed stored data", p)
		}
	}
	// logout by GET only redirects
	resp := r.admin("GET", "/admin/logout", nil)
	resp.Body.Close()
	if _, _, ok := r.srv.Auth().Session(r.br.Cookie.Value); !ok {
		t.Error("GET /admin/logout ended the session")
	}
}
