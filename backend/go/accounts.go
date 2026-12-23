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
	email = normalizeAccountEmail(email)
	tx, err := a.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return fmt.Errorf("begin registration: %w", err)
	}
	defer tx.Rollback(ctx)

	// Serialize Go registrations that match Java's case-insensitive lookup.
	// The existing lower(email) index remains the backstop for other writers.
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended(upper($1), 0))`, email); err != nil {
		return fmt.Errorf("lock registration: %w", err)
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO users (email, password_hash, default_currency, created_at)
		SELECT $1, $2, $3, $4
		WHERE NOT EXISTS (SELECT 1 FROM users WHERE upper(email) = upper($1))
		ON CONFLICT (lower(email)) DO NOTHING`,
		email, string(hash), currency, time.Now().UTC().Format(time.RFC3339Nano))
	if err != nil {
		return fmt.Errorf("register account: %w", err)
	}
	return tx.Commit(ctx)
}

func (a *accounts) authenticate(ctx context.Context, email, password string) (int64, error) {
	var id int64
	var hash string
	err := a.pool.QueryRow(ctx, `
		SELECT id, password_hash FROM users WHERE lower(email) = lower($1) AND id <> 0`,
		normalizeAccountEmail(email)).Scan(&id, &hash)
	if errors.Is(err, pgx.ErrNoRows) {
		hash = dummyPasswordHash
	} else if err != nil {
		return 0, fmt.Errorf("look up credentials: %w", err)
	}

	err = bcrypt.CompareHashAndPassword([]byte(hash), bcryptPassword(password))
	if id == 0 || errors.Is(err, bcrypt.ErrMismatchedHashAndPassword) {
		return 0, errInvalidCredentials
	}
	if err != nil {
		return 0, fmt.Errorf("verify stored password hash: %w", err)
	}
	return id, nil
}

func (a *accounts) session(ctx context.Context, userID int64) (accountSession, error) {
	if userID == 0 {
		return accountSession{}, errAccountNotFound
	}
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

func normalizeAccountEmail(email string) string {
	// Java's String.trim removes only characters U+0000 through U+0020.
	email = strings.TrimFunc(email, func(r rune) bool { return r <= ' ' })
	return cases.Lower(language.Und).String(email)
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
