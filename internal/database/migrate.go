package database

import (
	"context"
	"embed"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed *.sql
var migrations embed.FS

// Migrate applies the numbered scripts in filename order before serving requests.
func Migrate(ctx context.Context, db *pgxpool.Pool) error {
	files, err := migrations.ReadDir(".")
	if err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
			version integer PRIMARY KEY
		)`); err != nil {
			return err
		}
		var version int
		if err := tx.QueryRow(ctx, "SELECT coalesce(max(version),0) FROM schema_migrations").Scan(&version); err != nil {
			return err
		}
		if version < 0 || version > len(files) {
			return fmt.Errorf("unsupported database schema version %d", version)
		}
		for _, file := range files[version:] {
			script, err := migrations.ReadFile(file.Name())
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, string(script)); err != nil {
				return fmt.Errorf("%s: %w", file.Name(), err)
			}
			version++
			if _, err := tx.Exec(ctx, "INSERT INTO schema_migrations(version) VALUES ($1)", version); err != nil {
				return err
			}
		}
		return nil
	})
}
