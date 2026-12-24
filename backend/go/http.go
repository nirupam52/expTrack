package main

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"mime"
	"net/http"
	"unicode/utf16"

	"github.com/jackc/pgx/v5"
)

const maxRequestBody = 16 << 10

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
		userID := s.userID(r)
		if userID == 0 {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		next(w, r, userID)
	}
}

func (s *sessions) checkAccountLookup(w http.ResponseWriter, r *http.Request, err error) bool {
	switch {
	case err == nil:
		return true
	case errors.Is(err, pgx.ErrNoRows):
		s.signOut(w, r)
		w.WriteHeader(http.StatusUnauthorized)
	default:
		apiFailure(w, "look up signed-in account", err)
	}
	return false
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	kind, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if kind != "application/json" {
		w.WriteHeader(http.StatusUnsupportedMediaType)
		return false
	}
	body := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxRequestBody))
	if err := body.Decode(dst); err != nil || body.Decode(&struct{}{}) != io.EOF {
		badRequest(w, "Request body is invalid")
		return false
	}
	return true
}

func badRequest(w http.ResponseWriter, detail string) {
	writeJSON(w, http.StatusBadRequest, struct {
		Detail string `json:"detail"`
	}{Detail: detail})
}

func apiFailure(w http.ResponseWriter, operation string, err error) {
	log.Printf("%s failed (%T)", operation, err)
	w.WriteHeader(http.StatusInternalServerError)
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
