package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"mime"
	"net/http"
	"net/mail"
	"strings"
	"time"
	"unicode/utf16"
	"unicode/utf8"
)

const maxAuthBody = 16 << 10

type authAPI struct {
	accounts     *accounts
	sessions     *sessions
	limiter      *authLimiter
	passwordWork chan struct{}
}

func (api authAPI) routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/auth/csrf", api.csrf)
	mux.HandleFunc("GET /api/auth/session", api.session)
	mux.HandleFunc("POST /api/auth/register", api.mutation(api.register, true))
	mux.HandleFunc("POST /api/auth/login", api.mutation(api.login, true))
	mux.HandleFunc("POST /api/auth/logout", api.mutation(api.logout, false))
}

func (api authAPI) mutation(next http.HandlerFunc, limit bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if limit && !api.limiter.accepts(r) {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		if !api.sessions.acceptsCSRF(r) {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		next(w, r)
	}
}

func (api authAPI) csrf(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, struct {
		Token string `json:"token"`
	}{Token: api.sessions.csrf(w, r)})
}

func (api authAPI) session(w http.ResponseWriter, r *http.Request) {
	userID := api.sessions.userID(r)
	if userID == 0 {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	account, err := api.accounts.session(r.Context(), userID)
	if errors.Is(err, errAccountNotFound) {
		api.sessions.signOut(w, r)
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	if err != nil {
		authFailure(w, "read session account", err)
		return
	}
	writeJSON(w, http.StatusOK, account)
}

func (api authAPI) register(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Email           string `json:"email"`
		Password        string `json:"password"`
		DefaultCurrency string `json:"defaultCurrency"`
	}
	kind, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if kind != "application/json" {
		w.WriteHeader(http.StatusUnsupportedMediaType)
		return
	}
	body := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxAuthBody))
	if err := body.Decode(&input); err != nil || body.Decode(&struct{}{}) != io.EOF {
		badRegistration(w, "Registration is invalid")
		return
	}
	address, err := mail.ParseAddress(input.Email)
	if err != nil || address.Address != input.Email || !validEmailLength(input.Email) {
		badRegistration(w, "Email is invalid")
		return
	}
	if !validCurrency(input.DefaultCurrency) {
		badRegistration(w, "Currency is invalid")
		return
	}
	length := utf8.RuneCountInString(input.Password)
	if length < 15 || length > 64 || strings.TrimSpace(input.Password) == "" {
		badRegistration(w, "Password must be between 15 and 64 characters")
		return
	}
	if !api.startPasswordWork(w, r) {
		return
	}
	defer func() { <-api.passwordWork }()
	if err := api.accounts.register(r.Context(), input.Email, input.Password, input.DefaultCurrency); err != nil {
		authFailure(w, "register account", err)
		return
	}
	w.WriteHeader(http.StatusCreated)
}

func (api authAPI) login(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxAuthBody)
	if err := r.ParseForm(); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	if !api.startPasswordWork(w, r) {
		return
	}
	defer func() { <-api.passwordWork }()
	userID, err := api.accounts.authenticate(r.Context(), r.PostForm.Get("username"), r.PostForm.Get("password"))
	if errors.Is(err, errInvalidCredentials) {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	if err != nil {
		authFailure(w, "authenticate account", err)
		return
	}
	if !api.sessions.signIn(w, r, userID) {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (api authAPI) logout(w http.ResponseWriter, r *http.Request) {
	api.sessions.signOut(w, r)
	w.WriteHeader(http.StatusNoContent)
}

func (api authAPI) startPasswordWork(w http.ResponseWriter, r *http.Request) bool {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	select {
	case api.passwordWork <- struct{}{}:
		if ctx.Err() == nil {
			return true
		}
		<-api.passwordWork
	case <-ctx.Done():
	}
	w.WriteHeader(http.StatusServiceUnavailable)
	return false
}

func validEmailLength(email string) bool {
	// Jakarta @Size counts UTF-16 code units.
	length := 0
	for _, r := range email {
		length += utf16.RuneLen(r)
	}
	return length <= 254
}

func badRegistration(w http.ResponseWriter, detail string) {
	writeJSON(w, http.StatusBadRequest, struct {
		Detail string `json:"detail"`
	}{Detail: detail})
}

func authFailure(w http.ResponseWriter, operation string, err error) {
	log.Printf("%s failed (%T)", operation, err)
	w.WriteHeader(http.StatusInternalServerError)
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
