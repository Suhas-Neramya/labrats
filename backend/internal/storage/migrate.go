package storage

import (
	"context"
	"database/sql"
	"fmt"
)

const migrationLock = "7240001"

type migration struct {
	version int
	name    string
	sql     string
}

var migrations = []migration{
	{1, "sessions", sessionsMigration},
	{2, "chats", chatsMigration},
	{3, "documents", documentsMigration},
	{4, "credentials", credentialsMigration},
	{5, "pii_placeholders", placeholdersMigration},
	{6, "jobs", jobsMigration},
}

// migrate applies migrations that have not run yet, under an advisory lock so
// several backend instances can start together.
func migrate(ctx context.Context, db *sql.DB) error {
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	if _, err = conn.ExecContext(ctx, `SELECT pg_advisory_lock(`+migrationLock+`)`); err != nil {
		return err
	}
	defer conn.ExecContext(context.WithoutCancel(ctx), `SELECT pg_advisory_unlock(`+migrationLock+`)`)
	if _, err = conn.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
		version INTEGER PRIMARY KEY, name TEXT NOT NULL, applied_at TIMESTAMPTZ NOT NULL DEFAULT now()
	)`); err != nil {
		return err
	}
	for _, m := range migrations {
		var applied bool
		if err = conn.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM schema_migrations WHERE version=$1)`, m.version).Scan(&applied); err != nil {
			return err
		}
		if applied {
			continue
		}
		tx, err := conn.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, m.sql); err == nil {
			_, err = tx.ExecContext(ctx, `INSERT INTO schema_migrations(version,name) VALUES($1,$2)`, m.version, m.name)
		}
		if err != nil {
			tx.Rollback()
			return fmt.Errorf("migration %d %s: %w", m.version, m.name, err)
		}
		if err = tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}
