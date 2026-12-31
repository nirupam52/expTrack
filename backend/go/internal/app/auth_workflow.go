package app

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"sync"
)

var (
	errPasswordWorkUnavailable = errors.New("password work unavailable")
	errInvalidSessionProof     = errors.New("invalid session proof")
	errSessionEnded            = errors.New("session ended")
)

// Leading and repeated dots are checked separately because Go regular
// expressions lack lookaround.
var practicalEmail = regexp.MustCompile(`^[A-Za-z0-9_'+.-]*[A-Za-z0-9_+-]@([A-Za-z0-9][A-Za-z0-9-]*\.)+[A-Za-z]{2,}$`)

func canonicalEmail(email string) string {
	if len(email) > 254 || strings.HasPrefix(email, ".") || strings.Contains(email, "..") ||
		!practicalEmail.MatchString(email) {
		return ""
	}
	return strings.ToLower(email)
}

func (api *authAPI) registerAccount(ctx context.Context, email, password, currency string) error {
	email = canonicalEmail(email)
	if email == "" {
		return validationError{detail: "Email is invalid"}
	}
	if !validCurrency(currency) {
		return validationError{detail: invalidCurrencyDetail}
	}
	if !validPassword(password) {
		return validationError{detail: "Password must be between 15 and 64 characters"}
	}
	var hash string
	if !runPasswordWork(ctx, api.passwordWork, func() { hash = hashPassword(password) }) {
		return errPasswordWorkUnavailable
	}
	return api.accounts.register(ctx, email, hash, currency)
}

func (api *authAPI) authenticate(ctx context.Context, email, password string, proof sessionProof) (sessionCookie, error) {
	// An invalid address canonicalizes to an empty value, which cannot match.
	email = canonicalEmail(email)
	account, err := api.accounts.lookupCredentials(ctx, email)
	if err != nil {
		return sessionCookie{}, err
	}
	var matches bool
	if !runPasswordWork(ctx, api.passwordWork, func() { matches = verifyPassword(account.Hash, password) }) {
		return sessionCookie{}, errPasswordWorkUnavailable
	}
	if !matches {
		return sessionCookie{}, errInvalidCredentials
	}

	lock := api.credentialLock(account.ID)
	lock.Lock()
	defer lock.Unlock()
	if err := api.accounts.recheckCredentials(ctx, account); err != nil {
		return sessionCookie{}, err
	}
	cookie, ok := api.sessions.rotate(proof, account.ID, email)
	if !ok {
		return sessionCookie{}, errInvalidSessionProof
	}
	return cookie, nil
}

func (api *authAPI) replaceAccountPassword(ctx context.Context, userID int64, browserID, current, next, confirmation string) (sessionCookie, error) {
	if !validPassword(next) {
		return sessionCookie{}, validationError{detail: "New password must be between 15 and 64 characters"}
	}
	if next != confirmation {
		return sessionCookie{}, validationError{detail: "New password and confirmation do not match"}
	}
	hash, err := api.accounts.passwordHash(ctx, userID)
	if err != nil {
		return sessionCookie{}, err
	}
	var replacement string
	if !runPasswordWork(ctx, api.passwordWork, func() {
		if verifyPassword(hash, current) {
			replacement = hashPassword(next)
		}
	}) {
		return sessionCookie{}, errPasswordWorkUnavailable
	}
	incorrect := validationError{detail: "Current password is incorrect"}
	if replacement == "" {
		return sessionCookie{}, incorrect
	}

	lock := api.credentialLock(userID)
	lock.Lock()
	defer lock.Unlock()
	if api.sessions.userID(browserID) != userID {
		return sessionCookie{}, errSessionEnded
	}
	updated, err := api.accounts.replacePassword(ctx, userID, hash, replacement)
	if updated {
		// The password may have changed even when COMMIT returns an error.
		return api.sessions.revokeAccount(userID), err
	}
	if errors.Is(err, errInvalidCredentials) {
		return sessionCookie{}, incorrect
	}
	return sessionCookie{}, err
}

func (api *authAPI) credentialLock(userID int64) *sync.Mutex {
	return &api.credentialLocks[uint64(userID)%uint64(len(api.credentialLocks))]
}
