package main

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var errInvalidCredentials = errors.New("invalid credentials")

// Keep the practical address format in sync with Zod's default email validator
// used by the browser's session schema. The checks for leading and repeated
// dots are separate because Go's regexp engine does not support lookaround.
var practicalEmail = regexp.MustCompile(`^[A-Za-z0-9_'+.-]*[A-Za-z0-9_+-]@([A-Za-z0-9][A-Za-z0-9-]*\.)+[A-Za-z]{2,}$`)

func canonicalEmail(email string) string {
	if len(email) > 254 || strings.HasPrefix(email, ".") || strings.Contains(email, "..") ||
		!practicalEmail.MatchString(email) {
		return ""
	}
	return strings.ToLower(email)
}

type accounts struct {
	pool *pgxpool.Pool
}

type credentials struct {
	ID   int64
	Hash string
}

type accountSession struct {
	Email           string    `json:"email"`
	DefaultCurrency string    `json:"defaultCurrency"`
	CreatedAt       time.Time `json:"createdAt"`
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
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("connect to account database: %w", err)
	}
	return &accounts{pool: pool}, nil
}

func (a *accounts) close() {
	a.pool.Close()
}

func (a *accounts) ping(ctx context.Context) error {
	return a.pool.Ping(ctx)
}

func (a *accounts) register(ctx context.Context, email, hash, currency string) error {
	_, err := a.pool.Exec(ctx, `
		INSERT INTO users (email, password_hash, default_currency) VALUES ($1, $2, $3)
		ON CONFLICT (lower(email)) DO NOTHING`, email, hash, currency)
	return err
}

func (a *accounts) credentials(ctx context.Context, email string) (credentials, error) {
	// An invalid address canonicalizes to an empty value, which cannot match.
	var account credentials
	err := a.pool.QueryRow(ctx, `SELECT id, password_hash FROM users WHERE lower(email) = $1`, canonicalEmail(email)).
		Scan(&account.ID, &account.Hash)
	if errors.Is(err, pgx.ErrNoRows) {
		return credentials{}, nil
	}
	return account, err
}

func (a *accounts) currentCredentials(ctx context.Context, account credentials) error {
	// Wait for a password update whose COMMIT result may have been lost before
	// deciding whether the hash verified by login is still current.
	var id int64
	err := a.pool.QueryRow(ctx, `SELECT id FROM users WHERE id = $1 AND password_hash = $2 FOR UPDATE`, account.ID, account.Hash).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return errInvalidCredentials
	}
	return err
}

func (a *accounts) session(ctx context.Context, userID int64) (accountSession, error) {
	return scanAccountSession(a.pool.QueryRow(ctx, `SELECT email, default_currency, created_at FROM users WHERE id = $1`, userID))
}

func (a *accounts) updateDefaultCurrency(ctx context.Context, userID int64, currency string) (accountSession, error) {
	return scanAccountSession(a.pool.QueryRow(ctx, `
		UPDATE users SET default_currency = $2 WHERE id = $1 RETURNING email, default_currency, created_at`, userID, currency))
}

func scanAccountSession(row pgx.Row) (accountSession, error) {
	var session accountSession
	err := row.Scan(&session.Email, &session.DefaultCurrency, &session.CreatedAt)
	session.CreatedAt = session.CreatedAt.UTC()
	return session, err
}

func (a *accounts) passwordHash(ctx context.Context, userID int64) (string, error) {
	var hash string
	err := a.pool.QueryRow(ctx, `SELECT password_hash FROM users WHERE id = $1`, userID).Scan(&hash)
	return hash, err
}

func (a *accounts) replacePassword(ctx context.Context, userID int64, current, replacement string) (bool, error) {
	var updated bool
	err := pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
		result, err := tx.Exec(ctx, `UPDATE users SET password_hash = $3 WHERE id = $1 AND password_hash = $2`,
			userID, current, replacement)
		if err != nil {
			return err
		}
		updated = result.RowsAffected() != 0
		if !updated {
			return errInvalidCredentials
		}
		return nil
	})
	// If COMMIT failed, the server might have committed anyway. The caller
	// still revokes sessions, and a login rechecks against the locked row.
	return updated, err
}
