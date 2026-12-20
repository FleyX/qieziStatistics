package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"qiezi/internal/statistics"
)

// The legacy schema has neither foreign keys nor a unique (hostId, path) constraint.
// Compare paths byte-for-byte as in the Go service, independent of MySQL collation.
func validateRelations(ctx context.Context, src *sql.Tx) error {
	for _, check := range []struct{ query, message string }{
		{`SELECT p.id,p.hostId FROM detail_page p LEFT JOIN host h ON h.id=p.hostId WHERE h.id IS NULL LIMIT 1`,
			"detail_page id=%d 缺少 host id=%d"},
		{`SELECT d.id,d.hostId FROM host_day d LEFT JOIN host h ON h.id=d.hostId WHERE h.id IS NULL LIMIT 1`,
			"host_day id=%d 缺少 host id=%d"},
		{`SELECT d.id,d.detailPageId FROM detail_page_day d LEFT JOIN detail_page p ON p.id=d.detailPageId WHERE p.id IS NULL LIMIT 1`,
			"detail_page_day id=%d 缺少 detail_page id=%d"},
		{`SELECT min(id),max(id) FROM detail_page GROUP BY hostId,CAST(path AS BINARY) HAVING count(*)>1 LIMIT 1`,
			"detail_page 同站点路径重复 id=%d 和 id=%d"},
	} {
		var a, b int64
		err := src.QueryRowContext(ctx, check.query).Scan(&a, &b)
		if err == nil {
			return fmt.Errorf(check.message, a, b)
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("MySQL 关联检查: %w", err)
		}
	}
	return nil
}

type table struct {
	name    string
	query   string
	columns []string
	keys    int
}

// Both sides stream in primary key order. Daily surrogate IDs have no references.
var tables = []table{
	{"sites", "SELECT id,`key`,secret,name,host,pv,uv FROM host ORDER BY id",
		[]string{"id", "key", "secret", "name", "host", "pv", "uv"}, 1},
	{"pages", "SELECT id,hostId,path,pv,uv FROM detail_page ORDER BY id",
		[]string{"id", "site_id", "path", "pv", "uv"}, 1},
	{"site_daily", "SELECT hostId,dayNum,pv,uv FROM host_day ORDER BY hostId,dayNum",
		[]string{"site_id", "day", "pv", "uv"}, 2},
	{"page_daily", "SELECT detailPageId,dayNum,pv,uv FROM detail_page_day ORDER BY detailPageId,dayNum",
		[]string{"page_id", "day", "pv", "uv"}, 2},
}

func (t table) read(rows *sql.Rows) ([]any, error) {
	if !rows.Next() {
		return nil, rows.Err()
	}
	var id, pv, uv int64
	var values []any
	switch t.name {
	case "sites":
		var key, secret, name, host string
		if err := rows.Scan(&id, &key, &secret, &name, &host, &pv, &uv); err != nil {
			return nil, err
		}
		if strings.TrimSpace(key) == "" || strings.TrimSpace(secret) == "" {
			return nil, fmt.Errorf("host id=%d 凭证为空", id)
		}
		values = []any{id, key, secret, name, host, pv, uv}
	case "pages":
		var site int64
		var path string
		if err := rows.Scan(&id, &site, &path, &pv, &uv); err != nil {
			return nil, err
		}
		if strings.TrimSpace(path) == "" || path != statistics.Pathname(path) {
			return nil, fmt.Errorf("detail_page id=%d 路径不是有效 pathname", id)
		}
		values = []any{id, site, path, pv, uv}
	default:
		var dayNum int
		if err := rows.Scan(&id, &dayNum, &pv, &uv); err != nil {
			return nil, err
		}
		day, err := time.Parse("20060102", strconv.Itoa(dayNum))
		if err != nil {
			return nil, fmt.Errorf("%s=%d 无效 dayNum=%d", t.columns[0], id, dayNum)
		}
		values = []any{id, day, pv, uv}
	}
	if id <= 0 || pv < 0 || uv < 0 || uv > pv {
		return nil, fmt.Errorf("%s 非法 ID 或计数 PV=%d UV=%d", t.label(values), pv, uv)
	}
	return values, nil
}

func (t table) copy(ctx context.Context, src *sql.Tx, dst pgx.Tx) error {
	rows, err := src.QueryContext(ctx, t.query)
	if err != nil {
		return err
	}
	defer rows.Close()
	_, err = dst.CopyFrom(ctx, pgx.Identifier{t.name}, t.columns, pgx.CopyFromFunc(func() ([]any, error) {
		return t.read(rows)
	}))
	return err
}
