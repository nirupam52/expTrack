package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"
	"golang.org/x/text/cases"
	"golang.org/x/text/language"
)

var (
	errInvalidCredentials = errors.New("invalid credentials")
	errAccountNotFound    = errors.New("account not found")
)

// A cost-10 hash of a discarded random password gives unknown accounts the same
// bcrypt work as accounts using the default cost. It never grants authentication.
const dummyPasswordHash = "$2a$10$ohwdg5sjccUwpycPXMBVdOjj/gepIjroPILDQBq3xO1PMjfOYSm42"

type accounts struct {
	pool *pgxpool.Pool
}

type credentials struct {
	ID   int64
	Hash string
}

type accountSession struct {
	Email           string  `json:"email"`
	DefaultCurrency string  `json:"defaultCurrency"`
	CreatedAt       *string `json:"createdAt"`
}

func openAccounts(ctx context.Context, dsn string) (*accounts, error) {
	config, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		// Parse errors can contain the connection URL and its credentials.
		return nil, errors.New("invalid EXPTRACK_GO_DATABASE_URL")
	}
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		return nil, fmt.Errorf("open account database: %w", err)
	}
	// Confirm Flyway has already created the required schema without scanning rows.
	if _, err := pool.Exec(ctx, `SELECT id, email, password_hash, default_currency, created_at FROM users WHERE false`); err != nil {
		pool.Close()
		return nil, fmt.Errorf("check accounts schema: %w", err)
	}
	return &accounts{pool: pool}, nil
}

func (a *accounts) close() {
	a.pool.Close()
}

func (a *accounts) ping(ctx context.Context) error {
	return a.pool.Ping(ctx)
}

func (a *accounts) register(ctx context.Context, email, password, currency string) error {
	hash, err := bcrypt.GenerateFromPassword(bcryptPassword(password), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("hash password: %w", err)
	}
	email = cases.Lower(language.Und).String(trimEmail(email))
	return pgx.BeginTxFunc(ctx, a.pool, pgx.TxOptions{IsoLevel: pgx.ReadCommitted}, func(tx pgx.Tx) error {
		// Serialize Go registrations that match Java's case-insensitive lookup.
		// The existing lower(email) index remains the backstop for other writers.
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended(upper($1), 0))`, email); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO users (email, password_hash, default_currency, created_at)
			SELECT $1, $2, $3, $4
			WHERE NOT EXISTS (SELECT 1 FROM users WHERE upper(email) = upper($1))
			ON CONFLICT (lower(email)) DO NOTHING`,
			email, string(hash), currency, time.Now().UTC().Format(time.RFC3339Nano))
		return err
	})
}

func (a *accounts) authenticate(ctx context.Context, email, password string) (int64, error) {
	// Match Spring Data's IgnoreCase lookup, including database collation.
	rows, err := a.pool.Query(ctx, `
		SELECT id, password_hash FROM users WHERE upper(email) = upper($1) AND id <> 0 LIMIT 2`,
		trimEmail(email))
	if err != nil {
		return 0, fmt.Errorf("look up credentials: %w", err)
	}
	account, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[credentials])
	switch {
	case errors.Is(err, pgx.ErrNoRows), errors.Is(err, pgx.ErrTooManyRows):
		account = credentials{Hash: dummyPasswordHash}
	case err != nil:
		return 0, fmt.Errorf("look up credentials: %w", err)
	}

	err = bcrypt.CompareHashAndPassword([]byte(account.Hash), bcryptPassword(password))
	if account.ID == 0 || errors.Is(err, bcrypt.ErrMismatchedHashAndPassword) {
		return 0, errInvalidCredentials
	}
	if err != nil {
		return 0, fmt.Errorf("verify stored password hash: %w", err)
	}
	return account.ID, nil
}

func (a *accounts) session(ctx context.Context, userID int64) (accountSession, error) {
	var session accountSession
	err := a.pool.QueryRow(ctx, `SELECT email, default_currency, created_at FROM users WHERE id = $1`, userID).
		Scan(&session.Email, &session.DefaultCurrency, &session.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return accountSession{}, errAccountNotFound
	}
	if err != nil {
		return accountSession{}, fmt.Errorf("look up account session: %w", err)
	}
	return session, nil
}

func trimEmail(email string) string {
	// Java's String.trim removes only characters U+0000 through U+0020.
	return strings.TrimFunc(email, func(r rune) bool { return r <= ' ' })
}

func bcryptPassword(password string) []byte {
	// Spring prehashes passwords above bcrypt's 72-byte input limit with SHA-256,
	// then passes the lowercase hex digest (not the raw digest) to bcrypt.
	if len(password) <= 72 {
		return []byte(password)
	}
	digest := sha256.Sum256([]byte(password))
	var encoded [sha256.Size * 2]byte
	hex.Encode(encoded[:], digest[:])
	return encoded[:]
}
