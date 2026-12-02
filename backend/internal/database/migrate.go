package database

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"io/fs"
	"time"
)

//go:embed migrations/sqlite/*.sql
var migrationFS embed.FS

//go:embed migrations/postgres/*.sql
var postgresMigrationFS embed.FS

// pgMigrateLock is the advisory lock key that serializes migrations when two
// server processes start at once.
const pgMigrateLock = 7_419_001

// migratePostgres applies every embedded PostgreSQL file that schema_migrations
// does not list yet, each in its own transaction with its row.
func migratePostgres(ctx context.Context, conn *sql.DB) error {
	files, err := fs.ReadDir(postgresMigrationFS, "migrations/postgres")
	if err != nil {
		return err
	}
	for i, f := range files {
		body, err := postgresMigrationFS.ReadFile("migrations/postgres/" + f.Name())
		if err != nil {
			return err
		}
		if err := applyPostgres(ctx, conn, i+1, string(body)); err != nil {
			return fmt.Errorf("%s: %w", f.Name(), err)
		}
	}
	return nil
}

func applyPostgres(ctx context.Context, conn *sql.DB, version int, body string) error {
	return WithTx(ctx, conn, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock($1)", pgMigrateLock); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
			version INTEGER PRIMARY KEY, applied_at TEXT NOT NULL)`); err != nil {
			return err
		}
		var done bool
		if err := tx.QueryRowContext(ctx,
			"SELECT EXISTS (SELECT 1 FROM schema_migrations WHERE version = $1)", version).Scan(&done); err != nil || done {
			return err
		}
		if _, err := tx.ExecContext(ctx, body); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, "INSERT INTO schema_migrations (version, applied_at) VALUES ($1, $2)",
			version, time.Now().UTC().Format(time.RFC3339))
		return err
	})
}

func migrate(ctx context.Context, conn *sql.DB) error {
	files, err := fs.ReadDir(migrationFS, "migrations/sqlite")
	if err != nil {
		return err
	}

	var current int
	if err := conn.QueryRowContext(ctx, "PRAGMA user_version").Scan(&current); err != nil {
		return err
	}

	for i := current; i < len(files); i++ {
		body, err := migrationFS.ReadFile("migrations/sqlite/" + files[i].Name())
		if err != nil {
			return err
		}
		tx, err := conn.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, string(body)); err != nil {
			tx.Rollback()
			return fmt.Errorf("%s: %w", files[i].Name(), err)
		}
		if _, err := tx.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version = %d", i+1)); err != nil {
			tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}
