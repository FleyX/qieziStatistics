package statistics

import (
	"net/netip"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"qiezi/internal/database"
	"qiezi/internal/testdb"
)

var ip = netip.MustParseAddr("192.0.2.1")

func fixture(t *testing.T, zone string, now func() time.Time) (*Store, *pgxpool.Pool) {
	t.Helper()
	db := testdb.Open(t)
	if err := database.Migrate(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	execSQL(t, db, `INSERT INTO sites(key,secret,name,host) VALUES ('abc','s','one','example.org'),('def','s','two','example.org')`)
	loc, err := time.LoadLocation(zone)
	if err != nil {
		t.Fatal(err)
	}
	s, err := Restore(t.Context(), db, loc, now)
	if err != nil {
		t.Fatal(err)
	}
	return s, db
}

func execSQL(t *testing.T, db *pgxpool.Pool, sql string) {
	t.Helper()
	if _, err := db.Exec(t.Context(), sql); err != nil {
		t.Fatal(err)
	}
}

func checkSQL(t *testing.T, db *pgxpool.Pool, sql string) {
	t.Helper()
	var ok bool
	if err := db.QueryRow(t.Context(), sql).Scan(&ok); err != nil || !ok {
		t.Fatalf("assertion failed: %s (%v)", sql, err)
	}
}

func visit(t *testing.T, s *Store, path string, readOnly bool, want Result) {
	t.Helper()
	if got, ok := s.Visit("ABC", path, ip, readOnly); !ok || got != want {
		t.Fatalf("visit %s: got %+v want %+v", path, got, want)
	}
}

func flush(t *testing.T, s *Store) {
	t.Helper()
	if err := s.Flush(t.Context()); err != nil {
		t.Fatal(err)
	}
}

func TestDisconnectedAcrossMidnight(t *testing.T) {
	for _, tc := range []struct {
		zone string
		hour int
	}{{"Asia/Shanghai", -8}, {"America/New_York", 5}} {
		t.Run(tc.zone, func(t *testing.T) {
			midnight := time.Date(2026, 1, 2, tc.hour, 0, 0, 0, time.UTC)
			now := midnight.Add(-time.Second)
			s, db := fixture(t, tc.zone, func() time.Time { return now })
			visit(t, s, "/a?x=1", false, Result{1, 1, 1, 1})
			visit(t, s, "/a#section", false, Result{2, 1, 2, 1})
			visit(t, s, "/b", false, Result{3, 1, 1, 1})
			visit(t, s, "https://example.org/a?x=2#toc", true, Result{3, 1, 2, 1})
			checkSQL(t, db, "SELECT pv=0 AND uv=0 FROM sites WHERE key='abc'")

			// Disconnect only the current test writer during COPY, after all counter updates.
			execSQL(t, db, `CREATE FUNCTION disconnect_writer() RETURNS trigger LANGUAGE plpgsql AS $$
                BEGIN PERFORM pg_terminate_backend(pg_backend_pid()); RETURN NEW; END $$;
                CREATE TRIGGER disconnect BEFORE INSERT ON page_visitors
                FOR EACH ROW EXECUTE FUNCTION disconnect_writer()`)
			if err := s.Flush(t.Context()); err == nil {
				t.Fatal("expected disconnect")
			}
			checkSQL(t, db, "SELECT pv=0 AND uv=0 AND NOT EXISTS(SELECT FROM pages) FROM sites WHERE key='abc'")
			visit(t, s, "/a", false, Result{4, 1, 3, 1})
			now = midnight
			visit(t, s, "/a", false, Result{5, 2, 4, 2})
			if err := s.Flush(t.Context()); err == nil {
				t.Fatal("expected repeated disconnect")
			}
			execSQL(t, db, "DROP TRIGGER disconnect ON page_visitors")

			// Simulate the server committing successfully but the client missing the acknowledgement.
			if err := s.save(t.Context(), s.retry); err != nil {
				t.Fatal(err)
			}
			flush(t, s)
			flush(t, s)
			checkSQL(t, db, `SELECT pv=5 AND uv=2 FROM sites WHERE key='abc'`)
			checkSQL(t, db, `SELECT count(*)=2 AND bool_and(uv=1 AND pv=CASE day WHEN DATE '2026-01-01' THEN 4 WHEN DATE '2026-01-02' THEN 1 ELSE -1 END) FROM site_daily`)
			checkSQL(t, db, `SELECT count(*)=3 AND bool_and(d.uv=1 AND d.pv=CASE WHEN path='/a' AND day='2026-01-01' THEN 3 ELSE 1 END) FROM page_daily d JOIN pages p ON p.id=d.page_id`)
			checkSQL(t, db, `SELECT count(*)=1 AND min(day)='2026-01-02' FROM page_visitors`)
			s, err := Restore(t.Context(), db, s.zone, s.now)
			if err != nil {
				t.Fatal(err)
			}
			visit(t, s, "/a", false, Result{6, 2, 5, 2})
			visit(t, s, "/b", false, Result{7, 2, 2, 2})
			flush(t, s)
			checkSQL(t, db, `SELECT pv=3 AND uv=1 FROM site_daily WHERE day='2026-01-02'`)
			now = now.Add(24 * time.Hour)
			flush(t, s)
			checkSQL(t, db, "SELECT NOT EXISTS(SELECT FROM page_visitors)")
		})
	}
}

func TestConcurrentVisitsAndFlush(t *testing.T) {
	s, db := fixture(t, "UTC", time.Now)
	const n = 150
	var wg sync.WaitGroup
	results := make(chan Result, n)
	start := make(chan struct{})
	for i := range n {
		wg.Go(func() {
			<-start
			got, _ := s.Visit("abc", "/a", ip, false)
			results <- got
			if i%15 == 0 {
				if err := s.Flush(t.Context()); err != nil {
					t.Error(err)
				}
			}
		})
	}
	close(start)
	wg.Wait()
	close(results)
	seen := map[int64]bool{}
	for got := range results {
		if got.TotalPV != got.PagePV || got.TotalUV != 1 || got.PageUV != 1 || seen[got.PagePV] {
			t.Fatalf("non-atomic result %+v", got)
		}
		seen[got.PagePV] = true
	}
	if got, _ := s.Visit("abc", "/a", netip.MustParseAddr("2001:db8::1"), false); got != (Result{n + 1, 2, n + 1, 2}) {
		t.Fatal(got)
	}
	if got, _ := s.Visit("def", "/a", ip, false); got != (Result{1, 1, 1, 1}) {
		t.Fatal(got)
	}
	flush(t, s)
	restored, err := Restore(t.Context(), db, s.zone, s.now)
	if err != nil {
		t.Fatal(err)
	}
	visit(t, restored, "/a", false, Result{n + 2, 2, n + 2, 2})
	checkSQL(t, db, "SELECT count(*)=3 FROM page_visitors")
}

func TestHistoricalTotalsAndExportBarrier(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	_, db := fixture(t, "UTC", func() time.Time { return now })
	execSQL(t, db, `
        UPDATE sites SET pv=4000000000,uv=10 WHERE id=1;
        INSERT INTO pages VALUES (75,1,'/a',3000000000,9);
        INSERT INTO site_daily VALUES (1,'2026-01-01',20,2);
        INSERT INTO page_daily VALUES (75,'2026-01-01',15,1)`)
	s, err := Restore(t.Context(), db, time.UTC, func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	visit(t, s, "/a", false, Result{4000000001, 11, 3000000001, 10})
	visit(t, s, "/new", false, Result{4000000002, 11, 1, 1})
	flush(t, s)
	checkSQL(t, db, `SELECT s.pv=4000000002 AND s.uv=11 AND sd.pv=22 AND sd.uv=3
        AND p.pv=3000000001 AND p.uv=10 AND pd.pv=16 AND pd.uv=2
        FROM sites s JOIN site_daily sd ON sd.site_id=s.id
        JOIN pages p ON p.site_id=s.id JOIN page_daily pd ON pd.page_id=p.id
        WHERE p.path='/a'`)
	checkSQL(t, db, "SELECT pv=1 AND uv=1 FROM pages WHERE path='/new'")
}
