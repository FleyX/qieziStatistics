package main

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

func (t table) label(row []any) string {
	s := fmt.Sprintf("%s=%d", t.columns[0], row[0])
	if t.keys == 2 {
		s += " day=" + row[1].(time.Time).Format(time.DateOnly)
	}
	return s
}

type totals struct{ rows, pv, uv int64 }

func (s *totals) add(row []any) {
	s.rows++
	s.pv += row[len(row)-2].(int64)
	s.uv += row[len(row)-1].(int64)
}

func compareAll(ctx context.Context, src *sql.Tx, dst pgx.Tx, out io.Writer) error {
	var failures []error
	for _, t := range tables {
		if err := t.compare(ctx, src, dst, out); err != nil {
			failures = append(failures, fmt.Errorf("%s: %w", t.name, err))
		}
	}
	return errors.Join(failures...)
}

// Read the same MySQL snapshot again, independently of COPY's affected-row
// count. A merge by key also detects counter swaps that leave all sums equal.
func (t table) compare(ctx context.Context, src *sql.Tx, dst pgx.Tx, out io.Writer) error {
	left, err := src.QueryContext(ctx, t.query)
	if err != nil {
		return err
	}
	defer left.Close()
	right, err := dst.Query(ctx, "SELECT "+strings.Join(t.columns, ",")+" FROM "+t.name+" ORDER BY "+strings.Join(t.columns[:t.keys], ","))
	if err != nil {
		return err
	}
	defer right.Close()

	var a, b []any
	var source, target totals
	var first string
	var differences int
	for {
		if a == nil {
			a, err = t.read(left)
			if err != nil {
				return err
			}
			if a != nil {
				source.add(a)
			}
		}
		if b == nil && right.Next() {
			b, err = right.Values()
			if err != nil {
				return err
			}
			// A manually altered schema or a non-finite PG date must fail
			// verification without panicking or exposing any row contents.
			for i, col := range t.columns {
				var valid bool
				switch col {
				case "key", "secret", "name", "host", "path":
					_, valid = b[i].(string)
				case "day":
					_, valid = b[i].(time.Time)
				default:
					_, valid = b[i].(int64)
				}
				if !valid {
					return fmt.Errorf("目标第 %d 行 %s 类型或值无效", target.rows+1, col)
				}
			}
			target.add(b)
		}
		if a == nil && b == nil {
			break
		}
		var diff string
		switch t.order(a, b) {
		case -1:
			diff = t.label(a) + " 目标缺失"
			a = nil
		case 1:
			diff = t.label(b) + " 目标多余"
			b = nil
		default:
			diff = t.difference(a, b)
			a, b = nil, nil
		}
		if diff != "" {
			differences++
			if first == "" {
				first = diff
			}
		}
	}
	if err := right.Err(); err != nil {
		return err
	}
	if _, err := fmt.Fprintf(out, "%s MySQL(记录=%d PV=%d UV=%d) PG(记录=%d PV=%d UV=%d) 逐行核对 %s 差异=%d\n",
		t.name, source.rows, source.pv, source.uv, target.rows, target.pv, target.uv, strings.Join(t.columns, ","), differences); err != nil {
		return err
	}
	if differences > 0 {
		return fmt.Errorf("%d 条差异，首条 %s", differences, first)
	}
	return nil
}

func (t table) order(a, b []any) int {
	if a == nil {
		return 1
	}
	if b == nil {
		return -1
	}
	if c := cmp.Compare(a[0].(int64), b[0].(int64)); c != 0 || t.keys == 1 {
		return c
	}
	return a[1].(time.Time).Compare(b[1].(time.Time))
}

func (t table) difference(a, b []any) string {
	var fields []string
	for i, col := range t.columns {
		if a[i] == b[i] {
			continue
		}
		// Never print credentials or site metadata.
		if col == "pv" || col == "uv" || col == "site_id" {
			col = fmt.Sprintf("%s(MySQL=%d PG=%d)", col, a[i], b[i])
		}
		fields = append(fields, col)
	}
	if len(fields) == 0 {
		return ""
	}
	return t.label(a) + " 不一致 " + strings.Join(fields, ", ")
}
