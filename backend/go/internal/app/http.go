package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"unicode/utf16"

	"github.com/jackc/pgx/v5/pgconn"
)

const (
	maxRequestBody        = 16 << 10
	invalidCurrencyDetail = "Currency is invalid"
)

func (s *sessions) requireCSRF(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.acceptsCSRF(r) {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		next(w, r)
	}
}

func (s *sessions) requireUser(next func(http.ResponseWriter, *http.Request, int64)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID := s.userID(sessionID(r))
		if userID == 0 {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		next(w, r, userID)
	}
}

func accountFailure(w http.ResponseWriter, r *http.Request, s *sessions, err error) {
	if errors.Is(err, errAccountNotFound) {
		s.writeCookie(w, s.signOut(sessionID(r)))
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	apiFailure(w, "look up signed-in account", err)
}

var errUnsupportedMediaType = errors.New("unsupported media type")

type validationError struct {
	detail string
}

func (validationError) Error() string { return "invalid request input" }

func readJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	kind, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if kind != "application/json" {
		return errUnsupportedMediaType
	}
	body := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxRequestBody))
	if err := body.Decode(dst); err != nil || body.Decode(&struct{}{}) != io.EOF {
		return validationError{detail: "Request body is invalid"}
	}
	return nil
}

func inputFailure(w http.ResponseWriter, err error) {
	var invalid validationError
	switch {
	case errors.Is(err, errUnsupportedMediaType):
		w.WriteHeader(http.StatusUnsupportedMediaType)
	case errors.As(err, &invalid):
		badRequest(w, invalid.detail)
	default:
		apiFailure(w, "validate request input", err)
	}
}

func badRequest(w http.ResponseWriter, detail string) {
	writeJSON(w, http.StatusBadRequest, struct {
		Detail string `json:"detail"`
	}{Detail: detail})
}

func apiFailure(w http.ResponseWriter, operation string, err error) {
	level := slog.LevelError
	if errors.Is(err, context.Canceled) {
		level = slog.LevelDebug
	}
	slog.Log(context.Background(), level, "request failed", "operation", operation, "error", errorKind(err))
	w.WriteHeader(http.StatusInternalServerError)
}

// Database errors can contain connection details, queries, or user input.
func errorKind(err error) string {
	var postgres *pgconn.PgError
	var version schemaVersionError
	var currency unsupportedCurrencyError
	switch {
	case errors.As(err, &postgres):
		return "PostgreSQL SQLSTATE " + postgres.Code
	case errors.As(err, &version):
		return version.Error()
	case errors.As(err, &currency):
		return "unsupported recorded currency"
	case errors.Is(err, context.Canceled):
		return "request canceled"
	case errors.Is(err, context.DeadlineExceeded):
		return "deadline exceeded"
	default:
		return fmt.Sprintf("%T", err)
	}
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

// HTML maxlength counts UTF-16 code units rather than bytes or runes.
func utf16Length(value string) int {
	length := 0
	for _, r := range value {
		length += utf16.RuneLen(r)
	}
	return length
}
