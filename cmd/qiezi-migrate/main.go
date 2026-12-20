// Command qiezi-migrate imports a stopped legacy service or verifies its import.
package main

import (
	"context"
	"database/sql"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/go-sql-driver/mysql"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"qiezi/internal/database"
)

func main() {
	verify := flag.Bool("verify", false, "仅核验已迁移的数据，两个数据库均只读")
	flag.Parse()
	if flag.NArg() != 0 {
		flag.Usage()
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Getenv("MYSQL_DSN"), os.Getenv("DATABASE_URL"), *verify, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "失败：", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, dsn, url string, verify bool, out io.Writer) error {
	if dsn == "" || url == "" {
		return errors.New("必须显式设置 MYSQL_DSN 和 DATABASE_URL")
	}
	cfg, err := mysql.ParseDSN(dsn)
	if err != nil || cfg.DBName == "" {
		return errors.New("MYSQL_DSN 无效或缺少数据库名")
	}
	// A lossy client charset would also corrupt the verification snapshot.
	if err := cfg.Apply(mysql.Charset("utf8mb4", "")); err != nil {
		return err
	}
	cfg.MultiStatements = false
	connector, err := mysql.NewConnector(cfg)
	if err != nil {
		return errors.New("MYSQL_DSN 配置无效")
	}
	source := sql.OpenDB(connector)
	defer source.Close()
	src, err := source.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return fmt.Errorf("MySQL: %w", err)
	}
	defer src.Rollback()
	if err := validateRelations(ctx, src); err != nil {
		return err
	}

	if _, err := fmt.Fprintln(out, "MySQL 关联检查：detail_page→host、host_day→host、detail_page_day→detail_page 无孤立记录，同站点无重复路径"); err != nil {
		return err
	}

	db, err := pgxpool.New(ctx, url)
	if err != nil {
		return errors.New("DATABASE_URL 无效")
	}
	defer db.Close()
	var version int
	if err := db.QueryRow(ctx, "SELECT current_setting('server_version_num')::int / 10000").Scan(&version); err != nil {
		return fmt.Errorf("PostgreSQL: %w", err)
	}
	if version != 18 {
		return fmt.Errorf("需要 PostgreSQL 18，当前版本 %d", version)
	}
	opts := pgx.TxOptions{IsoLevel: pgx.RepeatableRead}
	if verify {
		opts.AccessMode = pgx.ReadOnly
	} else if err := database.Migrate(ctx, db); err != nil {
		return err
	}

	err = pgx.BeginTxFunc(ctx, db, opts, func(dst pgx.Tx) error {
		if !verify {
			if err := importAll(ctx, src, dst); err != nil {
				return err
			}
		}
		return compareAll(ctx, src, dst, out)
	})
	if err != nil {
		return err
	}
	if verify {
		_, err = fmt.Fprintln(out, "核验成功")
	} else {
		_, err = fmt.Fprintln(out, "迁移成功，数据已提交")
	}
	return err
}

func importAll(ctx context.Context, src *sql.Tx, dst pgx.Tx) error {
	if _, err := dst.Exec(ctx, `LOCK TABLE sites, pages, site_daily, page_daily,
		page_visitors, statistics_checkpoint IN ACCESS EXCLUSIVE MODE NOWAIT`); err != nil {
		return err
	}
	var empty bool
	if err := dst.QueryRow(ctx, `SELECT NOT EXISTS (SELECT FROM sites)
		AND NOT EXISTS (SELECT FROM pages) AND NOT EXISTS (SELECT FROM site_daily)
		AND NOT EXISTS (SELECT FROM page_daily) AND NOT EXISTS (SELECT FROM page_visitors)
		AND EXISTS (SELECT FROM statistics_checkpoint WHERE singleton AND batch='')`).Scan(&empty); err != nil {
		return err
	}
	if !empty {
		return errors.New("目标非空或服务已写入，拒绝导入，请使用新库或 -verify")
	}
	for _, table := range tables {
		if err := table.copy(ctx, src, dst); err != nil {
			return fmt.Errorf("%s: %w", table.name, err)
		}
	}
	// RESTART, unlike setval, rolls back with the imported rows.
	var next int64
	if err := dst.QueryRow(ctx, "SELECT coalesce(max(id),0)+1 FROM sites").Scan(&next); err != nil {
		return err
	}
	_, err := dst.Exec(ctx, fmt.Sprintf("ALTER TABLE sites ALTER COLUMN id RESTART WITH %d", next))
	return err
}
