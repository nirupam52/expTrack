package main

import (
	"context"
	"errors"
	"net/http"
	"time"
)

type authAPI struct {
	accounts     accounts
	sessions     *sessions
	limiter      *authLimiter
	passwordWork chan struct{}
}

func (api authAPI) routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/auth/csrf", api.csrf)
	mux.HandleFunc("GET /api/auth/session", api.sessions.requireUser(api.session))
	mux.HandleFunc("POST /api/auth/register", api.limitAttempts(api.sessions.requireCSRF(api.register)))
	mux.HandleFunc("POST /api/auth/login", api.limitAttempts(api.sessions.requireCSRF(api.login)))
	mux.HandleFunc("POST /api/auth/logout", api.sessions.requireCSRF(api.logout))
	mux.HandleFunc("PUT /api/account/default-currency", api.sessions.requireCSRF(api.sessions.requireUser(api.updateDefaultCurrency)))
	mux.HandleFunc("POST /api/account/password", api.sessions.requireCSRF(api.sessions.requireUser(api.changePassword)))
}

func (api authAPI) limitAttempts(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !api.limiter.accepts(r) {
			w.WriteHeader(http.StatusTooManyRequests)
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

func (api authAPI) session(w http.ResponseWriter, r *http.Request, userID int64) {
	account, err := api.accounts.session(r.Context(), userID)
	if err != nil {
		accountFailure(w, r, api.sessions, err)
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
	if err := readJSON(w, r, &input); err != nil {
		inputFailure(w, err)
		return
	}
	email := canonicalEmail(input.Email)
	if email == "" {
		badRequest(w, "Email is invalid")
		return
	}
	if !validCurrency(input.DefaultCurrency) {
		badRequest(w, "Currency is invalid")
		return
	}
	if !validPassword(input.Password) {
		badRequest(w, "Password must be between 15 and 64 characters")
		return
	}
	var hash string
	if !api.runPasswordWork(w, r, func() { hash = hashPassword(input.Password) }) {
		return
	}
	if err := api.accounts.register(r.Context(), email, hash, input.DefaultCurrency); err != nil {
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
	account, err := api.accounts.credentials(r.Context(), r.PostForm.Get("username"))
	if err != nil {
		apiFailure(w, "look up credentials", err)
		return
	}
	password := r.PostForm.Get("password")
	var matches bool
	var replacement string
	if !api.runPasswordWork(w, r, func() {
		var upgrade bool
		matches, upgrade = verifyPassword(account.Hash, password)
		if upgrade {
			replacement = hashPassword(password)
		}
	}) {
		return
	}
	if !matches {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	signedIn, err := api.signIn(w, r, account, replacement)
	switch {
	case errors.Is(err, errInvalidCredentials):
		w.WriteHeader(http.StatusUnauthorized)
	case err != nil:
		apiFailure(w, "authenticate account", err)
	case !signedIn:
		w.WriteHeader(http.StatusForbidden)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

func (api authAPI) signIn(w http.ResponseWriter, r *http.Request, account credentials, replacement string) (bool, error) {
	lock := api.sessions.credentialLock(account.ID)
	lock.Lock()
	defer lock.Unlock()
	var err error
	if replacement != "" {
		// Upgrade the hash only if it is still the one verified by login.
		_, err = api.accounts.replacePassword(r.Context(), account.ID, account.Hash, replacement)
	} else {
		err = api.accounts.currentCredentials(r.Context(), account)
	}
	if err != nil {
		return false, err
	}
	return api.sessions.signIn(w, r, account.ID), nil
}

func (api authAPI) updateDefaultCurrency(w http.ResponseWriter, r *http.Request, userID int64) {
	var input struct {
		DefaultCurrency string `json:"defaultCurrency"`
	}
	if err := readJSON(w, r, &input); err != nil {
		inputFailure(w, err)
		return
	}
	if !validCurrency(input.DefaultCurrency) {
		badRequest(w, "Currency is invalid")
		return
	}
	account, err := api.accounts.updateDefaultCurrency(r.Context(), userID, input.DefaultCurrency)
	if err != nil {
		accountFailure(w, r, api.sessions, err)
		return
	}
	writeJSON(w, http.StatusOK, account)
}

func (api authAPI) changePassword(w http.ResponseWriter, r *http.Request, userID int64) {
	var input struct {
		CurrentPassword         string `json:"currentPassword"`
		NewPassword             string `json:"newPassword"`
		NewPasswordConfirmation string `json:"newPasswordConfirmation"`
	}
	if err := readJSON(w, r, &input); err != nil {
		inputFailure(w, err)
		return
	}
	if !validPassword(input.NewPassword) {
		badRequest(w, "New password must be between 15 and 64 characters")
		return
	}
	if input.NewPassword != input.NewPasswordConfirmation {
		badRequest(w, "New password and confirmation do not match")
		return
	}
	hash, err := api.accounts.passwordHash(r.Context(), userID)
	if err != nil {
		accountFailure(w, r, api.sessions, err)
		return
	}
	var replacement string
	if !api.runPasswordWork(w, r, func() {
		if matches, _ := verifyPassword(hash, input.CurrentPassword); matches {
			replacement = hashPassword(input.NewPassword)
		}
	}) {
		return
	}
	if replacement == "" {
		badRequest(w, "Current password is incorrect")
		return
	}

	lock := api.sessions.credentialLock(userID)
	lock.Lock()
	defer lock.Unlock()
	if api.sessions.userID(r) != userID {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	updated, err := api.accounts.replacePassword(r.Context(), userID, hash, replacement)
	if updated {
		api.sessions.revokeAccount(userID)
		api.sessions.setCookie(w, "", -1)
	}
	if errors.Is(err, errInvalidCredentials) {
		badRequest(w, "Current password is incorrect")
		return
	}
	if err != nil {
		apiFailure(w, "change password", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (api authAPI) logout(w http.ResponseWriter, r *http.Request) {
	api.sessions.signOut(w, r)
	w.WriteHeader(http.StatusNoContent)
}

func (api authAPI) runPasswordWork(w http.ResponseWriter, r *http.Request, work func()) bool {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	select {
	case api.passwordWork <- struct{}{}:
		defer func() { <-api.passwordWork }()
	case <-ctx.Done():
		w.WriteHeader(http.StatusServiceUnavailable)
		return false
	}
	if ctx.Err() != nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		return false
	}
	work()
	return true
}
