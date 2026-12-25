//go:build integration

package app

import (
	"context"
	"crypto/rand"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestPrepareSchema(t *testing.T) {
	dsn := os.Getenv("EXPTRACK_TEST_DATABASE_URL")
	if dsn == "" {
		t.Fatal("set EXPTRACK_TEST_DATABASE_URL to a disposable PostgreSQL database")
	}

	t.Run("restarts without changing account data and rejects an unsupported version", func(t *testing.T) {
		pool := newSchemaTestPool(t, dsn)
		ctx := t.Context()
		if err := prepareSchema(ctx, pool); err != nil {
			t.Fatal(err)
		}

		store := accounts{pool: pool}
		const email = "fresh@example.com"
		if err := store.register(ctx, email, "hash", "JPY"); err != nil {
			t.Fatal(err)
		}
		creds, err := store.credentials(ctx, "FRESH@example.com")
		if err != nil || creds.ID == 0 || creds.Hash != "hash" {
			t.Fatalf("registered credentials = %+v, %v", creds, err)
		}
		before, err := store.session(ctx, creds.ID)
		if err != nil || before.Email != email || before.DefaultCurrency != "JPY" || before.CreatedAt.IsZero() {
			t.Fatalf("registered account = %+v, %v; want %q in JPY with a creation timestamp", before, err, email)
		}

		if err := prepareSchema(ctx, pool); err != nil {
			t.Fatal(err)
		}
		after, err := store.session(ctx, creds.ID)
		if err != nil || after != before {
			t.Fatalf("account after restart = %+v, %v; want %+v", after, err, before)
		}

		const unsupported = schemaVersion + 1
		if _, err := pool.Exec(ctx, `UPDATE exptrack_schema SET version = $1`, unsupported); err != nil {
			t.Fatal(err)
		}
		if err := prepareSchema(ctx, pool); !errors.Is(err, schemaVersionError(unsupported)) {
			t.Fatalf("startup error = %v; want unsupported version %d", err, unsupported)
		}
	})

	t.Run("rolls back on a table name collision", func(t *testing.T) {
		pool := newSchemaTestPool(t, dsn)
		schemaTestExec(t, pool, `
			CREATE TABLE expenses (original TEXT);
			INSERT INTO expenses VALUES ('keep me');
		`)

		var postgres *pgconn.PgError
		if err := prepareSchema(t.Context(), pool); !errors.As(err, &postgres) || postgres.Code != "42P07" {
			t.Fatalf("startup error = %v; want duplicate table", err)
		}

		var original string
		var rolledBack bool
		err := pool.QueryRow(t.Context(), `
			SELECT original, to_regclass('users') IS NULL AND to_regclass('exptrack_schema') IS NULL
			FROM expenses
		`).Scan(&original, &rolledBack)
		if err != nil || original != "keep me" || !rolledBack {
			t.Fatalf("original data = %q, bootstrap rolled back = %t, query error = %v", original, rolledBack, err)
		}
	})
}

func newSchemaTestPool(t *testing.T, dsn string) *pgxpool.Pool {
	t.Helper()
	admin, err := pgxpool.New(t.Context(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(admin.Close)
	schema := pgx.Identifier{"schema_test_" + strings.ToLower(rand.Text())}.Sanitize()
	schemaTestExec(t, admin, "CREATE SCHEMA "+schema)
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if _, err := admin.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE"); err != nil {
			t.Error(err)
		}
	})
	config := admin.Config()
	config.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(t.Context(), config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func schemaTestExec(t *testing.T, pool *pgxpool.Pool, sql string) {
	t.Helper()
	if _, err := pool.Exec(t.Context(), sql); err != nil {
		t.Fatal(err)
	}
}
