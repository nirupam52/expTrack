package main

import (
	"context"
	_ "embed"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed schema.sql
var initialSchema string

const schemaVersion = 1

type schemaVersionError int

func (v schemaVersionError) Error() string {
	return fmt.Sprintf("database schema version %d is not supported (expected %d)", int(v), schemaVersion)
}

func prepareSchema(ctx context.Context, pool *pgxpool.Pool) error {
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		// Serialize startup and commit the version marker with the schema changes.
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(7974718153550169361)`); err != nil {
			return err
		}

		var hasVersion bool
		if err := tx.QueryRow(ctx, `
			SELECT EXISTS (
				SELECT FROM pg_class
				WHERE relnamespace = current_schema()::regnamespace
				  AND relname = 'exptrack_schema' AND relkind = 'r'
			)`).Scan(&hasVersion); err != nil {
			return err
		}
		if hasVersion {
			var version int
			if err := tx.QueryRow(ctx, `SELECT coalesce((SELECT version FROM exptrack_schema), 0)`).Scan(&version); err != nil {
				return err
			}
			if version != schemaVersion {
				return schemaVersionError(version)
			}
			return nil
		}

		// A conflict with an existing relation must fail and roll back all DDL.
		if _, err := tx.Exec(ctx, initialSchema); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `CREATE TABLE exptrack_schema (version INTEGER PRIMARY KEY)`); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO exptrack_schema (version) VALUES ($1)`, schemaVersion)
		return err
	})
}
