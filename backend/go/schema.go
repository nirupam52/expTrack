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
		// Serialize first startup and keep the version and DDL in one transaction.
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(7974718153550169361)`); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `CREATE TABLE IF NOT EXISTS exptrack_schema (version INTEGER PRIMARY KEY)`); err != nil {
			return err
		}
		var version int
		if err := tx.QueryRow(ctx, `SELECT coalesce(max(version), 0) FROM exptrack_schema`).Scan(&version); err != nil {
			return err
		}
		switch version {
		case schemaVersion:
			return nil
		case 0:
			if _, err := tx.Exec(ctx, initialSchema); err != nil {
				return err
			}
			_, err := tx.Exec(ctx, `INSERT INTO exptrack_schema (version) VALUES ($1)`, schemaVersion)
			return err
		default:
			return schemaVersionError(version)
		}
	})
}
