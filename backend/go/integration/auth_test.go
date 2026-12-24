package integration

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

const (
	csrfPath     = "/api/auth/csrf"
	sessionPath  = "/api/auth/session"
	registerPath = "/api/auth/register"
	loginPath    = "/api/auth/login"
	logoutPath   = "/api/auth/logout"

	// Generated using the app's Java PreHashingBCryptEncoder and Spring Security's BCryptPasswordEncoder.
	legacyPassword     = "Spring legacy passphrase"
	legacyPasswordHash = "$2a$10$uWhCrNNx7QIj5KFoelg5fush6KiAMFbZgKYqarRy0LfgBWy3Dj.gi"
	legacyLongHash     = "$2a$10$fO.GJKz.ffu3fkLC2N595OKrWFwAk/QfhuHhZicFAXdMzGNTO69i6"
)

func TestBrowserAuth(t *testing.T) {
	baseURL := os.Getenv("EXPTRACK_TEST_URL")
	if baseURL == "" {
		t.Skip("set EXPTRACK_TEST_URL to run against a Go preview")
	}
	baseURL = strings.TrimRight(baseURL, "/")
	base, err := url.Parse(baseURL)
	if err != nil || base.Host == "" || (base.Scheme != "http" && base.Scheme != "https") {
		t.Fatalf("EXPTRACK_TEST_URL must be an absolute HTTP(S) URL")
	}
	api := authClient{baseURL: baseURL, attempts: make(map[string]int), attemptsMu: new(sync.Mutex)}
	suffix := strings.ToLower(rand.Text()) + "@example.com"
	email, legacyEmail, legacyLongEmail := "preview-"+suffix, "spring-"+suffix, "spring-long-"+suffix
	legacyLongPassword := strings.Repeat("🌱", 20) + "-legacy"
	db := seedLegacyUsers(t, email, legacyEmail, legacyLongEmail)

	t.Run("registration and browser session", func(t *testing.T) {
		browser := newBrowser(t)
		noCookies := newHTTPClient()
		api.getSession(t, browser, nil, http.StatusUnauthorized)
		token, cookies := api.csrf(t, browser)
		if len(cookies) != 1 {
			t.Fatalf("first CSRF response set %d cookies, want 1 session cookie", len(cookies))
		}
		anonymousCookie := cookies[0]
		if anonymousCookie.Value == "" || !anonymousCookie.HttpOnly || anonymousCookie.Path != "/" {
			t.Fatal("CSRF response did not set a site-wide HttpOnly session cookie")
		}
		if base.Scheme == "http" && anonymousCookie.Secure {
			t.Fatal("the preview's session cookie is Secure; set EXPTRACK_SESSION_COOKIE_SECURE=false when testing over HTTP")
		}
		api.getSession(t, browser, nil, http.StatusUnauthorized)

		// The suffix differs beyond bcrypt's 72-byte boundary; it must still matter.
		prefix := strings.Repeat("🌱", 20)
		password := prefix + " + &%first"
		wrongPassword := prefix + " + &%other"
		api.register(t, browser, "", email, password, "EUR", http.StatusForbidden)
		api.register(t, noCookies, token, email, password, "EUR", http.StatusForbidden)
		api.register(t, browser, token, "not-an-email", password, "EUR", http.StatusBadRequest)
		api.register(t, browser, token, email, password, "ZZZ", http.StatusBadRequest)
		api.register(t, browser, token, email, strings.Repeat("🌱", 14), "EUR", http.StatusBadRequest)
		api.register(t, browser, token, strings.ToUpper(email), password, "EUR", http.StatusCreated)
		api.register(t, browser, token, email, wrongPassword, "GBP", http.StatusCreated)

		// Java probes upper(email), even when the PostgreSQL lower(email) index
		// treats two spellings as distinct. Do not create a second account.
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		variant := strings.Replace(email, "i", "ı", 1)
		var foldsDifferently bool
		if err := db.QueryRow(ctx, `SELECT upper($1) = upper($2) AND lower($1) <> lower($2)`, email, variant).
			Scan(&foldsDifferently); err != nil {
			t.Fatal(err)
		}
		if foldsDifferently {
			api.register(t, browser, token, variant, wrongPassword, "GBP", http.StatusCreated)
			var count int
			if err := db.QueryRow(ctx, `SELECT count(*) FROM users WHERE upper(email) = upper($1)`, email).Scan(&count); err != nil {
				t.Fatal(err)
			}
			if count != 1 {
				t.Fatalf("Java's email lookup found %d accounts after duplicate registration", count)
			}
		}
		api.getSession(t, browser, nil, http.StatusUnauthorized)

		otherToken, _ := api.csrf(t, newBrowser(t))
		api.login(t, browser, nil, otherToken, email, password, http.StatusForbidden)
		wrong := api.login(t, browser, nil, token, email, wrongPassword, http.StatusUnauthorized)
		unknown := api.login(t, browser, nil, token, "missing-"+suffix, wrongPassword, http.StatusUnauthorized)
		if !bytes.Equal(wrong.body, unknown.body) || wrong.header.Get("WWW-Authenticate") != unknown.header.Get("WWW-Authenticate") {
			t.Error("failed login distinguishes an unknown account from a wrong password")
		}
		api.getSession(t, browser, nil, http.StatusUnauthorized)

		loginEmail := strings.ToUpper(email)
		if foldsDifferently {
			loginEmail = variant
		}
		login := api.login(t, browser, nil, token, loginEmail, password, http.StatusNoContent)
		authenticatedCookie := login.cookie(t, anonymousCookie.Name)
		if authenticatedCookie.Value == "" || authenticatedCookie.Value == anonymousCookie.Value {
			t.Fatal("successful login did not rotate the session cookie")
		}
		if !authenticatedCookie.HttpOnly {
			t.Error("authenticated session cookie is not HttpOnly")
		}
		account := api.getSession(t, browser, nil, http.StatusOK)
		account.check(t, email, "EUR")
		var createdAt time.Time
		if err := json.Unmarshal(account.CreatedAt, &createdAt); err != nil || createdAt.IsZero() {
			t.Fatalf("registered account createdAt = %s, want a nonzero RFC 3339 timestamp", account.CreatedAt)
		}

		api.getSession(t, noCookies, anonymousCookie, http.StatusUnauthorized)
		api.login(t, noCookies, anonymousCookie, token, email, password, http.StatusForbidden)
		api.send(t, browser, http.MethodPost, logoutPath, http.StatusForbidden, request{csrf: token})
		api.getSession(t, browser, nil, http.StatusOK)
		newToken, _ := api.csrf(t, browser)
		if newToken == token {
			t.Fatal("successful login did not rotate the CSRF token")
		}

		logout := api.send(t, browser, http.MethodPost, logoutPath, http.StatusNoContent, request{csrf: newToken})
		expired := logout.cookie(t, authenticatedCookie.Name)
		if expired.MaxAge >= 0 && (expired.Expires.IsZero() || expired.Expires.After(time.Now())) {
			t.Error("logout did not expire the session cookie")
		}
		api.getSession(t, browser, nil, http.StatusUnauthorized)
		api.getSession(t, noCookies, authenticatedCookie, http.StatusUnauthorized)
		api.send(t, noCookies, http.MethodPost, logoutPath, http.StatusForbidden, request{csrf: newToken, cookie: authenticatedCookie})
	})

	t.Run("Spring bcrypt and removed account", func(t *testing.T) {
		browser := newBrowser(t)
		token, _ := api.csrf(t, browser)
		api.login(t, browser, nil, token, legacyEmail, legacyPassword, http.StatusNoContent)
		account := api.getSession(t, browser, nil, http.StatusOK)
		account.check(t, legacyEmail, "USD")
		account.checkNullDate(t)

		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if _, err := db.Exec(ctx, "DELETE FROM users WHERE email = $1", legacyEmail); err != nil {
			t.Fatalf("delete signed-in account: %v", err)
		}
		api.getSession(t, browser, nil, http.StatusUnauthorized)
	})

	t.Run("Spring bcrypt with long Unicode password", func(t *testing.T) {
		browser := newBrowser(t)
		token, _ := api.csrf(t, browser)
		api.login(t, browser, nil, token, legacyLongEmail, legacyLongPassword, http.StatusNoContent)
		account := api.getSession(t, browser, nil, http.StatusOK)
		account.check(t, legacyLongEmail, "JPY")
		account.checkNullDate(t)
	})

	t.Run("overlapping sign-ins both succeed", func(t *testing.T) {
		for _, user := range []struct{ email, password string }{
			{legacyLongEmail, legacyLongPassword},
			{email, strings.Repeat("🌱", 20) + " + &%first"},
		} {
			t.Run(user.email, func(t *testing.T) {
				browser := newBrowser(t)
				token, _ := api.csrf(t, browser)
				t.Parallel()
				api.login(t, browser, nil, token, user.email, user.password, http.StatusNoContent)
				api.getSession(t, browser, nil, http.StatusOK)
			})
		}
	})

	t.Run("per-IP endpoint rate limits precede CSRF", func(t *testing.T) {
		// Earlier subtests account for real POSTs from this same IP. Keep all the
		// remaining attempts cheap by deliberately omitting the CSRF header.
		const limit = 10
		client := newHTTPClient()
		for api.attempts[loginPath] < limit {
			api.send(t, client, http.MethodPost, loginPath, http.StatusForbidden, request{})
		}
		api.send(t, client, http.MethodPost, loginPath, http.StatusTooManyRequests, request{})
		spoof := http.Header{
			"Forwarded":       {"for=198.51.100.42"},
			"X-Forwarded-For": {"198.51.100.42"},
			"X-Real-Ip":       {"198.51.100.42"},
		}
		api.send(t, client, http.MethodPost, loginPath, http.StatusTooManyRequests, request{headers: spoof})
		if api.attempts[registerPath] >= limit {
			t.Fatal("no registration attempts left to verify an independent rate-limit bucket")
		}
		for api.attempts[registerPath] < limit {
			api.send(t, client, http.MethodPost, registerPath, http.StatusForbidden, request{})
		}
		api.send(t, client, http.MethodPost, registerPath, http.StatusTooManyRequests, request{})
		api.getSession(t, client, nil, http.StatusUnauthorized)
	})
}

func seedLegacyUsers(t *testing.T, registered, legacy, legacyLong string) *pgx.Conn {
	t.Helper()
	databaseURL := os.Getenv("EXPTRACK_TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Fatal("EXPTRACK_TEST_DATABASE_URL must point to the preview's disposable PostgreSQL database")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	db, err := pgx.Connect(ctx, databaseURL)
	if err != nil {
		t.Fatalf("connect to integration database: %v", err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		defer db.Close(ctx)
		if _, err := db.Exec(ctx, "DELETE FROM users WHERE lower(email) IN ($1, $2, $3)", registered, legacy, legacyLong); err != nil {
			t.Errorf("clean up integration users: %v", err)
		}
	})
	if _, err := db.Exec(ctx, `
		INSERT INTO users (email, password_hash, default_currency, created_at)
		VALUES ($1, $2, 'USD', NULL), ($3, $4, 'JPY', NULL)
	`, legacy, legacyPasswordHash, legacyLong, legacyLongHash); err != nil {
		t.Fatalf("insert legacy users: %v", err)
	}
	return db
}

type authClient struct {
	baseURL    string
	attempts   map[string]int
	attemptsMu *sync.Mutex
}

type request struct {
	contentType string
	body        string
	csrf        string
	cookie      *http.Cookie
	headers     http.Header
}

type response struct {
	body    []byte
	header  http.Header
	cookies []*http.Cookie
}

func (r response) cookie(t *testing.T, name string) *http.Cookie {
	t.Helper()
	for _, cookie := range r.cookies {
		if cookie.Name == name {
			return cookie
		}
	}
	t.Fatalf("response did not set cookie %q", name)
	return nil
}

func newHTTPClient() *http.Client {
	return &http.Client{
		Timeout:       5 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

func newBrowser(t *testing.T) *http.Client {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatalf("create cookie jar: %v", err)
	}
	client := newHTTPClient()
	client.Jar = jar
	return client
}

func (a authClient) send(t *testing.T, client *http.Client, method, path string, want int, input request) response {
	t.Helper()
	req, err := http.NewRequest(method, a.baseURL+path, strings.NewReader(input.body))
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	for name, values := range input.headers {
		req.Header[name] = values
	}
	if input.contentType != "" {
		req.Header.Set("Content-Type", input.contentType)
	}
	if input.csrf != "" {
		req.Header.Set("X-CSRF-TOKEN", input.csrf)
	}
	if input.cookie != nil {
		req.AddCookie(input.cookie)
	}
	if method == http.MethodPost && (path == loginPath || path == registerPath) {
		a.attemptsMu.Lock()
		a.attempts[path]++
		a.attemptsMu.Unlock()
	}
	res, err := client.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, 64<<10))
	if err != nil {
		t.Fatalf("read %s %s: %v", method, path, err)
	}
	if res.StatusCode != want {
		t.Fatalf("%s %s: got %d, want %d (body %q)", method, path, res.StatusCode, want, data)
	}
	if !strings.Contains(res.Header.Get("Cache-Control"), "no-store") ||
		res.Header.Get("X-Frame-Options") != "DENY" || res.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Errorf("%s %s: auth response lacks cache, frame, or MIME protections", method, path)
	}
	return response{body: data, header: res.Header, cookies: res.Cookies()}
}

func (a authClient) csrf(t *testing.T, client *http.Client) (string, []*http.Cookie) {
	t.Helper()
	res := a.send(t, client, http.MethodGet, csrfPath, http.StatusOK, request{})
	var data struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(res.body, &data); err != nil || data.Token == "" {
		t.Fatalf("GET %s: expected a JSON CSRF token, decode error: %v", csrfPath, err)
	}
	return data.Token, res.cookies
}

func (a authClient) register(t *testing.T, client *http.Client, csrf, email, password, currency string, want int) {
	t.Helper()
	body, err := json.Marshal(map[string]string{"email": email, "password": password, "defaultCurrency": currency})
	if err != nil {
		t.Fatal(err)
	}
	a.send(t, client, http.MethodPost, registerPath, want, request{contentType: "application/json", body: string(body), csrf: csrf})
}

func (a authClient) login(t *testing.T, client *http.Client, cookie *http.Cookie, csrf, email, password string, want int) response {
	t.Helper()
	form := url.Values{"username": {email}, "password": {password}}
	return a.send(t, client, http.MethodPost, loginPath, want, request{
		contentType: "application/x-www-form-urlencoded", body: form.Encode(), csrf: csrf, cookie: cookie,
	})
}

type sessionAccount struct {
	Email           string          `json:"email"`
	DefaultCurrency string          `json:"defaultCurrency"`
	CreatedAt       json.RawMessage `json:"createdAt"`
}

func (a authClient) getSession(t *testing.T, client *http.Client, cookie *http.Cookie, want int) sessionAccount {
	t.Helper()
	res := a.send(t, client, http.MethodGet, sessionPath, want, request{cookie: cookie})
	var account sessionAccount
	if want == http.StatusOK {
		if err := json.Unmarshal(res.body, &account); err != nil {
			t.Fatalf("decode session JSON: %v", err)
		}
	}
	return account
}

func (a sessionAccount) check(t *testing.T, email, currency string) {
	t.Helper()
	if a.Email != email || a.DefaultCurrency != currency {
		t.Errorf("session account = (%q, %q), want (%q, %q)", a.Email, a.DefaultCurrency, email, currency)
	}
}

func (a sessionAccount) checkNullDate(t *testing.T) {
	t.Helper()
	if string(a.CreatedAt) != "null" {
		t.Errorf("legacy account createdAt = %q, want explicit JSON null", a.CreatedAt)
	}
}
