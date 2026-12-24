package main

import (
	"errors"
	"net/http"
	"net/mail"
	"unicode/utf8"
)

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
		apiFailure(w, "read session account", err)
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
	if !decodeJSON(w, r, &input) {
		return
	}
	address, err := mail.ParseAddress(input.Email)
	if err != nil || address.Address != input.Email || utf16Length(input.Email) > 254 {
		badRequest(w, "Email is invalid")
		return
	}
	if !validCurrency(input.DefaultCurrency) {
		badRequest(w, "Currency is invalid")
		return
	}
	length := utf8.RuneCountInString(input.Password)
	if length < 15 || length > 64 || javaBlank(input.Password) {
		badRequest(w, "Password must be between 15 and 64 characters")
		return
	}
	if !api.startPasswordWork(w) {
		return
	}
	defer func() { <-api.passwordWork }()
	if err := api.accounts.register(r.Context(), input.Email, input.Password, input.DefaultCurrency); err != nil {
		apiFailure(w, "register account", err)
		return
	}
	w.WriteHeader(http.StatusCreated)
}

func (api authAPI) login(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxRequestBody)
	if err := r.ParseForm(); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	if !api.startPasswordWork(w) {
		return
	}
	defer func() { <-api.passwordWork }()
	userID, err := api.accounts.authenticate(r.Context(), r.PostForm.Get("username"), r.PostForm.Get("password"))
	if errors.Is(err, errInvalidCredentials) {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	if err != nil {
		apiFailure(w, "authenticate account", err)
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

// Do not queue unbounded password hashing work when all workers are busy.
func (api authAPI) startPasswordWork(w http.ResponseWriter) bool {
	select {
	case api.passwordWork <- struct{}{}:
		return true
	default:
		w.WriteHeader(http.StatusServiceUnavailable)
		return false
	}
}
