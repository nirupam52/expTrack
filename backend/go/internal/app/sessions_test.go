package app

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestBrowserSessionConcurrentRotationAndIdleExpiry(t *testing.T) {
	clock := time.Unix(0, 0)
	store := newSessions(true)
	store.now = func() time.Time { return clock }
	csrfResponse := httptest.NewRecorder()
	token := store.csrf(csrfResponse, httptest.NewRequest(http.MethodGet, "/api/auth/csrf", nil))
	cookie := browserSessionCookie(t, csrfResponse)
	if !cookie.Secure || !cookie.HttpOnly || cookie.SameSite != http.SameSiteLaxMode || cookie.Path != "/" {
		t.Fatalf("session cookie has unsafe attributes: %v", cookie)
	}

	var login [2]*http.Request
	for i := range login {
		login[i] = httptest.NewRequest(http.MethodPost, "/api/auth/login", nil)
		login[i].AddCookie(cookie)
		login[i].Header.Set("X-CSRF-TOKEN", token)
		if !store.acceptsCSRF(login[i]) {
			t.Fatal("anonymous session did not accept its CSRF token")
		}
	}

	start := make(chan struct{})
	results := make(chan *httptest.ResponseRecorder, len(login))
	for _, request := range login {
		go func() {
			<-start
			cookie, ok := store.rotate(requestSessionProof(request), 42, "owner@example.com")
			if !ok {
				results <- nil
				return
			}
			response := httptest.NewRecorder()
			store.writeCookie(response, cookie)
			results <- response
		}()
	}
	close(start)
	var signedIn *httptest.ResponseRecorder
	for range login {
		if response := <-results; response != nil {
			if signedIn != nil {
				t.Fatal("two requests rotated the same anonymous session")
			}
			signedIn = response
		}
	}
	if signedIn == nil {
		t.Fatal("neither request rotated the anonymous session")
	}
	if store.acceptsCSRF(login[0]) {
		t.Fatal("rotated session still accepts the old cookie and token")
	}

	rotated := browserSessionCookie(t, signedIn)
	request := httptest.NewRequest(http.MethodGet, "/api/auth/session", nil)
	request.AddCookie(rotated)
	request.Header.Set("X-CSRF-TOKEN", token)
	if store.acceptsCSRF(request) {
		t.Fatal("new session accepts the old CSRF token")
	}

	clock = clock.Add(29 * time.Minute)
	if id := store.userID(sessionID(request)); id != 42 {
		t.Fatalf("session was not signed in before the idle cutoff: %d", id)
	}
	clock = clock.Add(29 * time.Minute)
	if id := store.userID(sessionID(request)); id != 42 {
		t.Fatalf("session expired despite signed-in activity: %d", id)
	}
	clock = clock.Add(30 * time.Minute)
	if id := store.userID(sessionID(request)); id != 0 {
		t.Fatalf("session was still signed in at the idle cutoff: %d", id)
	}
}

func TestAnonymousSessionLimitPreservesSignedInSessions(t *testing.T) {
	store := newSessions(true)
	store.now = func() time.Time { return time.Unix(0, 0) }
	request := func() *http.Request {
		response := httptest.NewRecorder()
		token := store.csrf(response, httptest.NewRequest(http.MethodGet, "/api/auth/csrf", nil))
		r := httptest.NewRequest(http.MethodPost, "/api/auth/login", nil)
		r.AddCookie(browserSessionCookie(t, response))
		r.Header.Set("X-CSRF-TOKEN", token)
		return r
	}

	cookie, ok := store.rotate(requestSessionProof(request()), 42, "owner@example.com")
	if !ok {
		t.Fatal("could not sign in using a new anonymous session")
	}
	login := httptest.NewRecorder()
	store.writeCookie(login, cookie)
	signedIn := httptest.NewRequest(http.MethodGet, "/api/auth/session", nil)
	signedIn.AddCookie(browserSessionCookie(t, login))

	older, recent := request(), request()
	for range maxAnonymous - 2 {
		request()
	}
	if !store.acceptsCSRF(recent) {
		t.Fatal("anonymous session was evicted below the limit")
	}
	request()
	if store.acceptsCSRF(older) {
		t.Fatal("oldest anonymous session was not evicted")
	}
	if !store.acceptsCSRF(recent) || store.userID(sessionID(signedIn)) != 42 {
		t.Fatal("anonymous cap evicted an active session")
	}
}

func TestBrowserSessionRevokesOnlyTargetAccount(t *testing.T) {
	store := newSessions(false)
	signIn := func(userID int64) *http.Request {
		t.Helper()
		csrf := httptest.NewRecorder()
		token := store.csrf(csrf, httptest.NewRequest(http.MethodGet, "/api/auth/csrf", nil))
		login := httptest.NewRequest(http.MethodPost, "/api/auth/login", nil)
		login.AddCookie(browserSessionCookie(t, csrf))
		login.Header.Set("X-CSRF-TOKEN", token)

		cookie, ok := store.rotate(requestSessionProof(login), userID, "owner@example.com")
		if !ok {
			t.Fatal("sign in failed")
		}
		rotated := httptest.NewRecorder()
		store.writeCookie(rotated, cookie)
		req := httptest.NewRequest(http.MethodGet, "/api/auth/session", nil)
		req.AddCookie(browserSessionCookie(t, rotated))
		req.Header.Set("X-CSRF-TOKEN", store.csrf(httptest.NewRecorder(), req))
		return req
	}

	first, second, unrelated := signIn(42), signIn(42), signIn(43)
	response := httptest.NewRecorder()
	store.writeCookie(response, store.revokeAccount(42))
	if cookie := browserSessionCookie(t, response); cookie.MaxAge != -1 || cookie.Value != "" {
		t.Errorf("revocation did not clear the browser's cookie: %v", cookie)
	}

	for _, req := range []*http.Request{first, second} {
		if store.userID(sessionID(req)) != 0 || store.acceptsCSRF(req) {
			t.Error("revoked browser retained authentication or CSRF access")
		}
	}
	if store.userID(sessionID(unrelated)) != 43 || !store.acceptsCSRF(unrelated) {
		t.Error("revocation invalidated an unrelated account")
	}
}

func browserSessionCookie(t *testing.T, response *httptest.ResponseRecorder) *http.Cookie {
	t.Helper()
	for _, cookie := range response.Result().Cookies() {
		if cookie.Name == "EXPTRACK_SESSION" {
			return cookie
		}
	}
	t.Fatal("missing browser session cookie")
	return nil
}
