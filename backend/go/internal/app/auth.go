package app

import (
	"errors"
	"net/http"
	"sync"
)

type authAPI struct {
	accounts     accounts
	sessions     *sessions
	limiter      *authLimiter
	passwordWork chan struct{}

	// Serialize credential rechecks and password updates through their
	// session changes. Acquire these locks before any session-store lock.
	credentialLocks [64]sync.Mutex
}

func (api *authAPI) routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/auth/csrf", api.csrf)
	mux.HandleFunc("GET /api/auth/session", api.sessions.requireUser(api.session))
	mux.HandleFunc("POST /api/auth/register", api.limitAttempts(api.sessions.requireCSRF(api.register)))
	mux.HandleFunc("POST /api/auth/login", api.limitAttempts(api.sessions.requireCSRF(api.login)))
	mux.HandleFunc("POST /api/auth/logout", api.sessions.requireCSRF(api.logout))
	mux.HandleFunc("PUT /api/account/default-currency", api.sessions.requireCSRF(api.sessions.requireUser(api.updateDefaultCurrency)))
	mux.HandleFunc("POST /api/account/password", api.sessions.requireCSRF(api.sessions.requireUser(api.changePassword)))
}

func (api *authAPI) limitAttempts(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !api.limiter.accepts(r) {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		next(w, r)
	}
}

func (api *authAPI) csrf(w http.ResponseWriter, r *http.Request) {
	token := api.sessions.csrf(w, r)
	if token == "" {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		Token string `json:"token"`
	}{Token: token})
}

func (api *authAPI) session(w http.ResponseWriter, r *http.Request, userID int64) {
	account, err := api.accounts.session(r.Context(), userID)
	if err != nil {
		accountFailure(w, r, api.sessions, err)
		return
	}
	writeJSON(w, http.StatusOK, account)
}

func (api *authAPI) register(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Email           string `json:"email"`
		Password        string `json:"password"`
		DefaultCurrency string `json:"defaultCurrency"`
	}
	if err := readJSON(w, r, &input); err != nil {
		inputFailure(w, err)
		return
	}
	err := api.registerAccount(r.Context(), input.Email, input.Password, input.DefaultCurrency)
	var invalid validationError
	switch {
	case errors.As(err, &invalid):
		badRequest(w, invalid.detail)
	case errors.Is(err, errPasswordWorkUnavailable):
		w.WriteHeader(http.StatusServiceUnavailable)
	case err != nil:
		apiFailure(w, "register account", err)
	default:
		w.WriteHeader(http.StatusCreated)
	}
}

func (api *authAPI) login(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxRequestBody)
	if err := r.ParseForm(); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	cookie, err := api.authenticate(r.Context(), r.PostForm.Get("username"), r.PostForm.Get("password"), requestSessionProof(r))
	switch {
	case errors.Is(err, errPasswordWorkUnavailable):
		w.WriteHeader(http.StatusServiceUnavailable)
	case errors.Is(err, errInvalidCredentials):
		w.WriteHeader(http.StatusUnauthorized)
	case errors.Is(err, errInvalidSessionProof):
		w.WriteHeader(http.StatusForbidden)
	case err != nil:
		apiFailure(w, "authenticate account", err)
	default:
		api.sessions.writeCookie(w, cookie)
		w.WriteHeader(http.StatusNoContent)
	}
}

func (api *authAPI) updateDefaultCurrency(w http.ResponseWriter, r *http.Request, userID int64) {
	var input struct {
		DefaultCurrency string `json:"defaultCurrency"`
	}
	if err := readJSON(w, r, &input); err != nil {
		inputFailure(w, err)
		return
	}
	if !validCurrency(input.DefaultCurrency) {
		badRequest(w, invalidCurrencyDetail)
		return
	}
	account, err := api.accounts.updateDefaultCurrency(r.Context(), userID, input.DefaultCurrency)
	if err != nil {
		accountFailure(w, r, api.sessions, err)
		return
	}
	writeJSON(w, http.StatusOK, account)
}

func (api *authAPI) changePassword(w http.ResponseWriter, r *http.Request, userID int64) {
	var input struct {
		CurrentPassword         string `json:"currentPassword"`
		NewPassword             string `json:"newPassword"`
		NewPasswordConfirmation string `json:"newPasswordConfirmation"`
	}
	if err := readJSON(w, r, &input); err != nil {
		inputFailure(w, err)
		return
	}
	cookie, err := api.replaceAccountPassword(r.Context(), userID, sessionID(r), input.CurrentPassword, input.NewPassword, input.NewPasswordConfirmation)
	// Clearing the cookie is required even if the COMMIT result is unknown.
	api.sessions.writeCookie(w, cookie)
	var invalid validationError
	switch {
	case errors.As(err, &invalid):
		badRequest(w, invalid.detail)
	case errors.Is(err, errPasswordWorkUnavailable):
		w.WriteHeader(http.StatusServiceUnavailable)
	case errors.Is(err, errSessionEnded):
		w.WriteHeader(http.StatusUnauthorized)
	case errors.Is(err, errAccountNotFound):
		accountFailure(w, r, api.sessions, err)
	case err != nil:
		apiFailure(w, "change password", err)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

func (api *authAPI) logout(w http.ResponseWriter, r *http.Request) {
	api.sessions.writeCookie(w, api.sessions.signOut(sessionID(r)))
	w.WriteHeader(http.StatusNoContent)
}
