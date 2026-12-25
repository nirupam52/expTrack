package main

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	errInvalidCredentials = errors.New("invalid credentials")
	errAccountNotFound    = errors.New("account not found")
)

// Check new addresses with a practical email format. Leading and repeated
// dots are checked separately because Go regular expressions lack lookaround.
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
	Email           string     `json:"email"`
	DefaultCurrency string     `json:"defaultCurrency"`
	CreatedAt       *time.Time `json:"createdAt"`
}

func (a *accounts) register(ctx context.Context, email, hash, currency string) error {
	_, err := a.pool.Exec(ctx, `
		INSERT INTO users (email, password_hash, default_currency) VALUES ($1, $2, $3)
		ON CONFLICT (lower(email)) DO NOTHING`, email, hash, currency)
	return err
}

func (a *accounts) credentials(ctx context.Context, email string) (credentials, error) {
	// Historical accounts need not match today's registration rules.
	if email == "" || strings.IndexByte(email, 0) >= 0 || !utf8.ValidString(email) {
		return credentials{}, nil
	}
	var account credentials
	err := a.pool.QueryRow(ctx, `SELECT id, password_hash FROM users WHERE lower(email) = lower($1)`, email).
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
	if err != nil {
		return accountSession{}, accountLookupError(err)
	}
	if session.CreatedAt != nil {
		utc := session.CreatedAt.UTC()
		session.CreatedAt = &utc
	}
	return session, nil
}

func (a *accounts) passwordHash(ctx context.Context, userID int64) (string, error) {
	var hash string
	err := a.pool.QueryRow(ctx, `SELECT password_hash FROM users WHERE id = $1`, userID).Scan(&hash)
	return hash, accountLookupError(err)
}

func accountCurrency(ctx context.Context, pool *pgxpool.Pool, userID int64) (string, error) {
	var currency string
	err := pool.QueryRow(ctx, `SELECT default_currency FROM users WHERE id = $1`, userID).Scan(&currency)
	return currency, accountLookupError(err)
}

func accountLookupError(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return errAccountNotFound
	}
	return err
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
