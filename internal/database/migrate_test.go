package database

import (
	"testing"

	"qiezi/internal/testdb"
)

func TestUpgradeAndRestart(t *testing.T) {
	db := testdb.Open(t)
	ctx := t.Context()
	v1, err := migrations.ReadFile("001_sites.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, string(v1)+`
		CREATE TABLE schema_migrations(version integer PRIMARY KEY);
		INSERT INTO schema_migrations VALUES(1);
		INSERT INTO sites(key,secret,name,host) VALUES ('old-key','old-secret','旧站','example.org');
	`); err != nil {
		t.Fatal(err)
	}

	if err := Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	res, err := db.Exec(ctx, "UPDATE sites SET pv=4000000000, uv=20 WHERE pv=0 AND uv=0")
	if err != nil || res.RowsAffected() != 1 {
		t.Fatalf("upgraded site missing zero totals: %v", err)
	}
	if err := Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	var count int
	err = db.QueryRow(ctx, `SELECT count(*) FROM sites WHERE key='old-key' AND secret='old-secret'
		AND name='旧站' AND host='example.org' AND pv=4000000000 AND uv=20`).Scan(&count)
	if err != nil || count != 1 {
		t.Fatalf("restart changed site: count=%d err=%v", count, err)
	}
}
