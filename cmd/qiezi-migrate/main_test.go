package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"qiezi/internal/database"
	"qiezi/internal/testdb"
)

func TestNoImplicitDatabase(t *testing.T) {
	var out bytes.Buffer
	for _, args := range [][2]string{{"", "url"}, {"dsn", ""}} {
		if err := run(t.Context(), args[0], args[1], false, &out); err == nil || out.Len() != 0 {
			t.Fatal("accepted missing database")
		}
	}
}

// Never accept a mysql server from the environment. Only the freshly launched
// container can receive the fixture or the deliberately broken source rows.
func legacy(t *testing.T) (string, *sql.DB) {
	t.Helper()
	if os.Getenv("QIEZI_MYSQL_TEST") != "1" {
		t.Skip("set QIEZI_MYSQL_TEST=1 to start a disposable mysql:8.0 container")
	}
	password := rand.Text()
	cmd := exec.CommandContext(t.Context(), "docker", "run", "--rm", "--tmpfs", "/var/lib/mysql", "-d", "-p", "127.0.0.1::3306", "-e", "MYSQL_DATABASE=qiezi", "-e", "MYSQL_ROOT_PASSWORD", "mysql:8.0")
	cmd.Env = append(os.Environ(), "MYSQL_ROOT_PASSWORD="+password)
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	id := strings.TrimSpace(string(out))
	t.Cleanup(func() {
		if out, err := exec.Command("docker", "rm", "-f", id).CombinedOutput(); err != nil {
			t.Errorf("docker rm: %s %v", out, err)
		}
	})
	out, err = exec.CommandContext(t.Context(), "docker", "port", id, "3306/tcp").Output()
	if err != nil {
		t.Fatal(err)
	}
	addr := strings.TrimSpace(string(out))
	if !strings.HasPrefix(addr, "127.0.0.1:") {
		t.Fatal(addr)
	}
	dsn := "root:" + password + "@tcp(" + addr + ")/qiezi?charset=utf8mb4&timeout=2s"
	db, err := sql.Open("mysql", dsn+"&multiStatements=true")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()
	for db.PingContext(ctx) != nil {
		select {
		case <-ctx.Done():
			t.Fatal("MySQL startup timeout")
		case <-time.After(500 * time.Millisecond):
		}
	}
	fixture, err := os.ReadFile("testdata/legacy.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, string(fixture)); err != nil {
		t.Fatal(err)
	}
	return dsn, db
}

func TestMigration(t *testing.T) {
	dsn, mysql := legacy(t)
	ctx := t.Context()
	db := testdb.Open(t)
	cfg := db.Config()
	url := cfg.ConnString() + "&search_path=" + cfg.ConnConfig.RuntimeParams["search_path"]
	pgExec := func(q string) {
		t.Helper()
		if _, err := db.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	attempt := func(verify bool, want ...string) {
		t.Helper()
		var out bytes.Buffer
		err := run(ctx, dsn, url, verify, &out)
		if len(want) == 0 {
			if err != nil || strings.Count(out.String(), "差异=0") != 4 || !strings.Contains(out.String(), "成功") {
				t.Fatalf("%s %v", out.String(), err)
			}
			return
		}
		if err == nil || strings.Contains(out.String(), "成功") {
			t.Fatalf("unexpected success %s", out.String())
		}
		for _, part := range want {
			if !strings.Contains(err.Error(), part) {
				t.Fatalf("want %q in %v", part, err)
			}
		}
		if strings.Contains(out.String()+err.Error(), oldSecret) {
			t.Error("secret exposed")
		}
	}

	for _, tc := range []struct{ inject, problem, undo string }{
		{"INSERT INTO detail_page VALUES(99,7,'/a',1,1)", "重复 id=42 和 id=99", "DELETE FROM detail_page WHERE id=99"},
		{"UPDATE detail_page SET path='/a?x=1' WHERE id=42", "detail_page id=42 路径", "UPDATE detail_page SET path='/a' WHERE id=42"},
		{"UPDATE host_day SET uv=-1 WHERE id=1", "site_id=7 day=2024-02-28 非法", "UPDATE host_day SET uv=3 WHERE id=1"},
		{"UPDATE detail_page SET hostId=111 WHERE id=42", "detail_page id=42 缺少 host id=111", "UPDATE detail_page SET hostId=7 WHERE id=42"},
		{"UPDATE host_day SET hostId=111 WHERE hostId=7", "缺少 host id=111", "UPDATE host_day SET hostId=7 WHERE hostId=111"},
		{"UPDATE detail_page_day SET detailPageId=111 WHERE detailPageId=42", "缺少 detail_page id=111", "UPDATE detail_page_day SET detailPageId=42 WHERE detailPageId=111"},
		{"UPDATE detail_page_day SET dayNum=20240230 WHERE id=1", "page_id=42 无效 dayNum=20240230", "UPDATE detail_page_day SET dayNum=20240228 WHERE id=1"},
	} {
		if _, err := mysql.ExecContext(ctx, tc.inject); err != nil {
			t.Fatal(err)
		}
		attempt(false, tc.problem)
		if _, err := mysql.ExecContext(ctx, tc.undo); err != nil {
			t.Fatal(err)
		}
	}

	// Inject corruption during COPY. No imported records may be committed.
	if err := database.Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	pgExec(`CREATE FUNCTION corrupt() RETURNS trigger LANGUAGE plpgsql AS $$
	BEGIN NEW.uv:=0; RETURN NEW; END $$;
	CREATE TRIGGER corrupt BEFORE INSERT ON page_daily FOR EACH ROW EXECUTE FUNCTION corrupt()`)
	attempt(false, "page_daily", "page_id=42 day=2024-02-28", "uv(MySQL=2 PG=0)")
	pgExec("DROP TRIGGER corrupt ON page_daily")
	attempt(false)
	attempt(true)
	attempt(false, "目标非空")

	// Read-only verification catches a row swap even when all sums agree.
	pgExec(`UPDATE sites SET secret='broken' WHERE id=7;
	UPDATE pages SET site_id=32 WHERE id=45;
	UPDATE site_daily SET pv=12-pv WHERE site_id=7;
	DELETE FROM page_daily WHERE page_id=42 AND day='2024-02-29';
	INSERT INTO page_daily VALUES (73,'2024-02-29',4,3)`)
	attempt(true, "id=7 不一致 secret", "id=45 不一致 site_id", "site_id=7 day=2024-02-28 不一致 pv", "page_daily: 2 条差异", "page_id=42 day=2024-02-29 目标缺失")

	pgExec("UPDATE site_daily SET day='infinity' WHERE site_id=32")
	attempt(true, "day 类型或值无效")

	// Exercise initial schema creation on a separate, untouched target.
	db = testdb.Open(t)
	cfg = db.Config()
	url = cfg.ConnString() + "&search_path=" + cfg.ConnConfig.RuntimeParams["search_path"]
	attempt(false)
	checkService(t, db)
}
