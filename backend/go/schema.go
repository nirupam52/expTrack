package main

import (
	"context"
	_ "embed"
	"fmt"
	"slices"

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

type schemaShapeError string

func (e schemaShapeError) Error() string { return string(e) }

func prepareSchema(ctx context.Context, pool *pgxpool.Pool) error {
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		// Serialize startup and commit the version marker with the schema changes.
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(7974718153550169361)`); err != nil {
			return err
		}

		var relations int
		var tables []string
		var hasVersion, hasFlyway bool
		err := tx.QueryRow(ctx, `
			SELECT count(*),
			       coalesce(array_agg(relname::text ORDER BY relname)
			           FILTER (WHERE relkind IN ('r', 'p', 'v', 'm', 'f')), '{}'),
			       coalesce(bool_or(relkind = 'r' AND relname = 'exptrack_schema'), false),
			       coalesce(bool_or(relkind = 'r' AND relname = 'flyway_schema_history'), false)
			FROM pg_class
			WHERE relnamespace = current_schema()::regnamespace
		`).Scan(&relations, &tables, &hasVersion, &hasFlyway)
		if err != nil {
			return err
		}

		if hasFlyway {
			if err := checkSpringHistory(ctx, tx); err != nil {
				return err
			}
		}
		switch {
		case hasVersion:
			if !hasFlyway && slices.Contains(tables, "flyway_schema_history") {
				return schemaShapeError("unsupported Flyway history relation")
			}
			return checkGoVersion(ctx, tx)
		case relations == 0:
			if _, err := tx.Exec(ctx, initialSchema); err != nil {
				return err
			}
		case hasFlyway && slices.Equal(tables, []string{"expenses", "flyway_schema_history", "users"}):
			if err := adoptSpringSchema(ctx, tx); err != nil {
				return err
			}
		default:
			return schemaShapeError("unsupported database schema")
		}

		if _, err := tx.Exec(ctx, `CREATE TABLE exptrack_schema (version INTEGER PRIMARY KEY)`); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO exptrack_schema (version) VALUES ($1)`, schemaVersion)
		return err
	})
}

func checkGoVersion(ctx context.Context, tx pgx.Tx) error {
	var count, version int
	if err := tx.QueryRow(ctx, `SELECT count(*), coalesce(max(version), 0) FROM exptrack_schema`).Scan(&count, &version); err != nil {
		return err
	}
	if version != schemaVersion {
		return schemaVersionError(version)
	}
	if count != 1 {
		return schemaShapeError("invalid Go schema version marker")
	}
	return nil
}

func checkSpringHistory(ctx context.Context, tx pgx.Tx) error {
	// Keep Flyway from changing the history between validation and adoption.
	if _, err := tx.Exec(ctx, `LOCK TABLE flyway_schema_history IN SHARE MODE`); err != nil {
		return err
	}

	// Flyway records CRC32 values over the UTF-8 migration lines without newlines.
	var supported bool
	err := tx.QueryRow(ctx, `
		SELECT count(*) = 5 AND count(DISTINCT installed_rank) = 5
		   AND count(*) FILTER (WHERE success AND (installed_rank, version, description, type, script, checksum) IN (
		       (1, '1', 'create users', 'SQL', 'V1__create_users.sql', 131476996),
		       (2, '2', 'create expenses', 'SQL', 'V2__create_expenses.sql', 1158451702),
		       (3, '3', 'add expense indexes', 'SQL', 'V3__add_expense_indexes.sql', 831868260),
		       (4, '4', 'add expense search', 'SQL', 'V4__add_expense_search.sql', -617418364),
		       (5, '10', 'add account created at', 'SQL', 'V10__add_account_created_at.sql', 1081414842)
		   )) = 5
		FROM flyway_schema_history
	`).Scan(&supported)
	if err != nil {
		return err
	}
	if !supported {
		return schemaShapeError("unsupported Flyway migration history")
	}
	return nil
}

func adoptSpringSchema(ctx context.Context, tx pgx.Tx) error {
	if _, err := tx.Exec(ctx, `LOCK TABLE users, expenses IN ACCESS EXCLUSIVE MODE`); err != nil {
		return err
	}

	// The Flyway history does not prove that the tables were left unchanged.
	var supported bool
	err := tx.QueryRow(ctx, `
		SELECT ARRAY(
		    SELECT concat(c.relname, '.', a.attname, ' ', format_type(a.atttypid, a.atttypmod),
		                  CASE WHEN a.attnotnull THEN ' not null' END,
		                  CASE WHEN a.attidentity = 'd' THEN ' identity by default'
		                       WHEN a.attidentity = 'a' THEN ' identity always' END,
		                  CASE WHEN a.atthasdef THEN ' with default' END)
		    FROM pg_attribute a
		    JOIN pg_class c ON c.oid = a.attrelid
		    WHERE c.oid IN ('users'::regclass, 'expenses'::regclass)
		      AND a.attnum > 0 AND NOT a.attisdropped
		    ORDER BY c.relname, a.attnum
		) = ARRAY[
		    'expenses.id integer not null identity by default',
		    'expenses.user_id integer not null', 'expenses.title text not null',
		    'expenses.amount_minor bigint not null', 'expenses.category_id integer not null',
		    'expenses.expense_date date not null', 'expenses.currency text not null', 'expenses.note text',
		    'users.id integer not null identity by default', 'users.email text not null',
		    'users.password_hash text not null', 'users.default_currency text not null', 'users.created_at text'
		]
		AND ARRAY(
		    SELECT pg_get_constraintdef(oid, true)
		    FROM pg_constraint
		    WHERE conrelid IN ('users'::regclass, 'expenses'::regclass)
		    ORDER BY conname
		) = ARRAY[
		    'CHECK (amount_minor > 0)', 'PRIMARY KEY (id)',
		    'FOREIGN KEY (user_id) REFERENCES users(id)', 'PRIMARY KEY (id)'
		]
		AND EXISTS (
		    SELECT FROM pg_index
		    WHERE indrelid = 'users'::regclass AND indexrelid = to_regclass('uq_users_email_lower')
		      AND indisunique AND indisvalid AND indpred IS NULL AND pg_get_expr(indexprs, indrelid) = 'lower(email)'
		)
		AND 4 = (
		    SELECT count(*)
		    FROM pg_index
		    JOIN pg_class ON oid = indexrelid
		    WHERE indrelid = 'expenses'::regclass AND indisvalid AND relname IN (
		        'idx_expenses_user_date', 'idx_expenses_user_date_id',
		        'idx_expenses_user_category_date_id', 'idx_expenses_search'
		    )
		)
	`).Scan(&supported)
	if err != nil {
		return err
	}
	if !supported {
		return schemaShapeError("unsupported Spring table definitions")
	}

	var malformed bool
	err = tx.QueryRow(ctx, `
		SELECT EXISTS (
		    SELECT FROM users
		    WHERE created_at !~ '^[0-9]{4}-[0-9]{2}-[0-9]{2}T([01][0-9]|2[0-3]):[0-5][0-9]:[0-5][0-9](\.[0-9]{1,9})?Z$'
		)
	`).Scan(&malformed)
	if err != nil {
		return err
	}
	if malformed {
		return schemaShapeError("invalid Spring account creation timestamp")
	}

	// Java writes nanoseconds. Truncate to PostgreSQL's microsecond precision
	// so a timestamp does not round across a second or date boundary.
	_, err = tx.Exec(ctx, `
		ALTER TABLE users ALTER COLUMN created_at TYPE TIMESTAMPTZ
		    USING regexp_replace(created_at, '(\.[0-9]{6})[0-9]+Z$', '\1Z')::timestamptz;
		ALTER TABLE users ALTER COLUMN created_at SET DEFAULT now();
	`)
	return err
}
