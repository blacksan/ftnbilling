package pgstore

import (
	"context"
	"slices"
	"strings"
	"testing"
)

// shape lists every table, view, column, constraint and index of the schema.
func shape(t *testing.T, b *Backend, schema string) []string {
	t.Helper()
	rows, err := b.pool.Query(context.Background(), `
		SELECT 'column '||table_name||'.'||column_name||' '||data_type||' '||is_nullable||' '||coalesce(column_default,'') FROM information_schema.columns WHERE table_schema = $1
		UNION ALL SELECT 'relation '||table_name||' '||table_type FROM information_schema.tables WHERE table_schema = $1
		UNION ALL SELECT 'constraint '||conrelid::regclass::text||' '||conname||' '||pg_get_constraintdef(c.oid) FROM pg_constraint c JOIN pg_namespace n ON n.oid = c.connamespace WHERE n.nspname = $1
		UNION ALL SELECT 'index '||indexdef FROM pg_indexes WHERE schemaname = $1`, schema)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		out = append(out, strings.ReplaceAll(s, schema+".", ""))
	}
	slices.Sort(out)
	return out
}

// The bench server's way: 0027-0029 ran there with data in place. 0030 leaves the schema of 0026 and every row.
func TestMigration0030TakesOutPPPoE(t *testing.T) {
	ctx := context.Background()
	url, plain := newTestSchema(t)
	at := func(schema string, v int) *Backend {
		b, err := Open(ctx, url, Options{Schema: schema, maxVersion: v})
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	b26 := at(plain, 26)
	want := shape(t, b26, plain)
	b26.Close()

	_, schema := newTestSchema(t)
	b29 := at(schema, 29)
	if len(shape(t, b29, schema)) <= len(want) {
		t.Fatal("setup: 0027-0029 added nothing")
	}
	for _, q := range []string{
		`INSERT INTO sites (id, name, mode, created_at, access_mode) VALUES ('s1','A','env',now(),'ipoe')`,
		`INSERT INTO packages (id,name,slug,duration_min,speed_mbps,price_kes) VALUES ('p1','1 Day','1-day',1440,10,50)`,
		`INSERT INTO accounts (id,site_id,code,flat,mac,created_at,ppp_secret) VALUES ('a1','s1','AAA111','907','AA:BB:CC:DD:EE:01',now(),'x')`,
		`INSERT INTO radacct (acctsessionid, acctuniqueid, nasipaddress) VALUES ('1','1','10.0.0.1')`,
	} {
		if _, err := b29.pool.Exec(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	b29.Close()

	b30 := at(schema, 30)
	defer b30.Close()
	if got := shape(t, b30, schema); !slices.Equal(got, want) {
		for _, x := range got {
			if !slices.Contains(want, x) {
				t.Errorf("left over: %s", x)
			}
		}
		for _, x := range want {
			if !slices.Contains(got, x) {
				t.Errorf("missing: %s", x)
			}
		}
	}
	for _, tb := range []string{"sites", "packages", "accounts"} {
		var n int
		if err := b30.pool.QueryRow(ctx, "SELECT count(*) FROM "+tb).Scan(&n); err != nil || n == 0 {
			t.Errorf("%s: %d rows, %v", tb, n, err)
		}
	}
}

// A router set to PPPoE by hand stops the upgrade before anything is dropped.
func TestMigration0030RefusesAPPPoERouter(t *testing.T) {
	ctx := context.Background()
	url, schema := newTestSchema(t)
	b, err := Open(ctx, url, Options{Schema: schema, maxVersion: 29})
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	if _, err := b.pool.Exec(ctx, `INSERT INTO sites (id, name, mode, created_at, access_mode) VALUES ('s1','A','env',now(),'pppoe')`); err != nil {
		t.Fatal(err)
	}
	b.opt.maxVersion = 30
	if err := b.Migrate(ctx); err == nil || !strings.Contains(err.Error(), "access_mode pppoe") {
		t.Fatalf("want a refusal, got %v", err)
	}
	if v, _ := b.AppliedVersion(ctx); v != 29 {
		t.Fatalf("schema at %d", v)
	}
}
