//go:build integration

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
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

const (
	csrfPath           = "/api/auth/csrf"
	sessionPath        = "/api/auth/session"
	registerPath       = "/api/auth/register"
	loginPath          = "/api/auth/login"
	logoutPath         = "/api/auth/logout"
	changeCurrencyPath = "/api/account/default-currency"
	changePasswordPath = "/api/account/password"
)

func TestBrowserAuth(t *testing.T) {
	baseURL := os.Getenv("EXPTRACK_TEST_URL")
	if baseURL == "" {
		t.Fatal("set EXPTRACK_TEST_URL to run against a Go preview")
	}
	baseURL = strings.TrimRight(baseURL, "/")
	base, err := url.Parse(baseURL)
	if err != nil || base.Host == "" || (base.Scheme != "http" && base.Scheme != "https") {
		t.Fatalf("EXPTRACK_TEST_URL must be an absolute HTTP(S) URL")
	}
	api := authClient{baseURL: baseURL}
	suffix := strings.ToLower(rand.Text()) + "@example.com"
	email := "preview+" + suffix
	cleanUpAuthAccount(t, email)

	t.Run("registration, account settings, and browser sessions", func(t *testing.T) {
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

		// A 64-rune password may span many more bytes. The suffix still matters.
		prefix := strings.Repeat("🌱", 54)
		password := prefix + " + &%first"
		wrongPassword := prefix + " + &%other"
		api.register(t, browser, "", email, password, "EUR", http.StatusForbidden)
		api.register(t, noCookies, token, email, password, "EUR", http.StatusForbidden)
		api.register(t, browser, token, "valid-in-rfc!but-not-browser@example.com", password, "EUR", http.StatusBadRequest)
		api.register(t, browser, token, email, password, "ZZZ", http.StatusBadRequest)
		api.register(t, browser, token, email, strings.Repeat("🌱", 14), "EUR", http.StatusBadRequest)
		api.register(t, browser, token, strings.ToUpper(email), password, "EUR", http.StatusCreated)
		api.register(t, browser, token, email, wrongPassword, "GBP", http.StatusCreated)

		api.getSession(t, browser, nil, http.StatusUnauthorized)
		otherBrowser := newBrowser(t)
		otherToken, _ := api.csrf(t, otherBrowser)
		api.accountMutation(t, otherBrowser, http.MethodPut, changeCurrencyPath, otherToken, http.StatusUnauthorized,
			map[string]string{"defaultCurrency": "GBP"})
		api.accountMutation(t, otherBrowser, http.MethodPost, changePasswordPath, otherToken, http.StatusUnauthorized, nil)
		api.login(t, browser, nil, otherToken, email, password, http.StatusForbidden)
		wrong := api.login(t, browser, nil, token, email, wrongPassword, http.StatusUnauthorized)
		unknown := api.login(t, browser, nil, token, "missing-"+suffix, wrongPassword, http.StatusUnauthorized)
		if !bytes.Equal(wrong.body, unknown.body) || wrong.header.Get("WWW-Authenticate") != unknown.header.Get("WWW-Authenticate") {
			t.Error("failed login distinguishes an unknown account from a wrong password")
		}
		api.getSession(t, browser, nil, http.StatusUnauthorized)

		var login, otherLogin response
		t.Run("overlapping sign-ins both succeed", func(t *testing.T) {
			t.Run("first browser", func(t *testing.T) {
				t.Parallel()
				login = api.login(t, browser, nil, token, strings.ToUpper(email), password, http.StatusNoContent)
			})
			t.Run("second browser", func(t *testing.T) {
				t.Parallel()
				otherLogin = api.login(t, otherBrowser, nil, otherToken, email, password, http.StatusNoContent)
			})
		})
		authenticatedCookie := login.cookie(t, anonymousCookie.Name)
		if authenticatedCookie.Value == "" || authenticatedCookie.Value == anonymousCookie.Value {
			t.Fatal("successful login did not rotate the session cookie")
		}
		if !authenticatedCookie.HttpOnly {
			t.Error("authenticated session cookie is not HttpOnly")
		}
		account := api.getSession(t, browser, nil, http.StatusOK)
		account.check(t, email, "EUR")
		if account.CreatedAt.IsZero() {
			t.Fatal("registered account did not include a creation timestamp")
		}

		api.getSession(t, noCookies, anonymousCookie, http.StatusUnauthorized)
		api.send(t, browser, http.MethodPost, logoutPath, http.StatusForbidden, request{csrf: token})
		api.getSession(t, browser, nil, http.StatusOK)
		newToken, _ := api.csrf(t, browser)
		if newToken == token {
			t.Fatal("successful login did not rotate the CSRF token")
		}

		api.accountMutation(t, browser, http.MethodPut, changeCurrencyPath, "", http.StatusForbidden,
			map[string]string{"defaultCurrency": "GBP"})
		invalidCurrency := api.accountMutation(t, browser, http.MethodPut, changeCurrencyPath, newToken, http.StatusBadRequest,
			map[string]string{"defaultCurrency": "ZZZ"})
		invalidCurrency.checkDetail(t, "Currency is invalid")
		saved := api.accountMutation(t, browser, http.MethodPut, changeCurrencyPath, newToken, http.StatusOK,
			map[string]string{"defaultCurrency": "GBP"}).sessionAccount(t)
		saved.check(t, email, "GBP")
		if !saved.CreatedAt.Equal(account.CreatedAt) {
			t.Error("updating default currency changed the account's creation timestamp")
		}
		api.getSession(t, browser, nil, http.StatusOK).check(t, email, "GBP")

		otherCookie := otherLogin.cookie(t, authenticatedCookie.Name)
		otherToken, _ = api.csrf(t, otherBrowser)
		api.getSession(t, otherBrowser, nil, http.StatusOK).check(t, email, "GBP")

		// A password may consist entirely of spaces; the bytes must be preserved.
		newPassword := strings.Repeat(" ", 15)
		change := func(token, current, password, confirmation string, want int) response {
			t.Helper()
			return api.accountMutation(t, browser, http.MethodPost, changePasswordPath, token, want, map[string]string{
				"currentPassword": current, "newPassword": password, "newPasswordConfirmation": confirmation,
			})
		}
		change("", password, newPassword, newPassword, http.StatusForbidden)
		change(newToken, wrongPassword, newPassword, newPassword, http.StatusBadRequest).checkDetail(t, "Current password is incorrect")
		change(newToken, password, newPassword, "does not match password", http.StatusBadRequest).checkDetail(t, "New password and confirmation do not match")
		for _, length := range []int{14, 65} {
			invalidPassword := strings.Repeat("🌱", length)
			change(newToken, password, invalidPassword, invalidPassword, http.StatusBadRequest).
				checkDetail(t, "New password must be between 15 and 64 characters")
		}
		changed := change(newToken, password, newPassword, newPassword, http.StatusNoContent)
		if changed.cookie(t, authenticatedCookie.Name).MaxAge >= 0 {
			t.Error("password change did not expire the initiating browser's cookie")
		}
		api.getSession(t, browser, nil, http.StatusUnauthorized)
		api.getSession(t, noCookies, authenticatedCookie, http.StatusUnauthorized)
		api.getSession(t, otherBrowser, nil, http.StatusUnauthorized)
		api.send(t, noCookies, http.MethodPost, logoutPath, http.StatusForbidden, request{csrf: otherToken, cookie: otherCookie})

		token, _ = api.csrf(t, browser)
		api.login(t, browser, nil, token, email, password, http.StatusUnauthorized)
		login = api.login(t, browser, nil, token, email, newPassword, http.StatusNoContent)
		authenticatedCookie = login.cookie(t, authenticatedCookie.Name)
		api.getSession(t, browser, nil, http.StatusOK).check(t, email, "GBP")
		newToken, _ = api.csrf(t, browser)
		logout := api.send(t, browser, http.MethodPost, logoutPath, http.StatusNoContent, request{csrf: newToken})
		expired := logout.cookie(t, authenticatedCookie.Name)
		if expired.MaxAge >= 0 && (expired.Expires.IsZero() || expired.Expires.After(time.Now())) {
			t.Error("logout did not expire the session cookie")
		}
		api.getSession(t, browser, nil, http.StatusUnauthorized)
		api.getSession(t, noCookies, authenticatedCookie, http.StatusUnauthorized)
		api.send(t, noCookies, http.MethodPost, logoutPath, http.StatusForbidden, request{csrf: newToken, cookie: authenticatedCookie})
	})
}

func cleanUpAuthAccount(t *testing.T, email string) {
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
		if _, err := db.Exec(ctx, "DELETE FROM users WHERE email = $1", email); err != nil {
			t.Errorf("clean up integration user: %v", err)
		}
	})
}

type authClient struct {
	baseURL string
}

type request struct {
	contentType string
	body        string
	csrf        string
	cookie      *http.Cookie
	account     string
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
	if input.contentType != "" {
		req.Header.Set("Content-Type", input.contentType)
	}
	if input.csrf != "" {
		req.Header.Set("X-CSRF-TOKEN", input.csrf)
	}
	if input.cookie != nil {
		req.AddCookie(input.cookie)
	}
	if input.account != "" {
		req.Header.Set("X-ExpTrack-Account", input.account)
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

func (a authClient) accountMutation(t *testing.T, client *http.Client, method, path, csrf string, want int, fields map[string]string) response {
	t.Helper()
	body, err := json.Marshal(fields)
	if err != nil {
		t.Fatal(err)
	}
	return a.send(t, client, method, path, want, request{contentType: "application/json", body: string(body), csrf: csrf})
}

func (r response) checkDetail(t *testing.T, want string) {
	t.Helper()
	var data struct {
		Detail string `json:"detail"`
	}
	if err := json.Unmarshal(r.body, &data); err != nil || data.Detail != want {
		t.Fatalf("error body = %s, want detail %q", r.body, want)
	}
}

type sessionAccount struct {
	Email           string    `json:"email"`
	DefaultCurrency string    `json:"defaultCurrency"`
	CreatedAt       time.Time `json:"createdAt"`
}

func (r response) sessionAccount(t *testing.T) sessionAccount {
	t.Helper()
	var account sessionAccount
	if err := json.Unmarshal(r.body, &account); err != nil {
		t.Fatalf("decode session JSON: %v", err)
	}
	return account
}

func (a authClient) getSession(t *testing.T, client *http.Client, cookie *http.Cookie, want int) sessionAccount {
	t.Helper()
	res := a.send(t, client, http.MethodGet, sessionPath, want, request{cookie: cookie})
	if want == http.StatusOK {
		return res.sessionAccount(t)
	}
	return sessionAccount{}
}

func (a sessionAccount) check(t *testing.T, email, currency string) {
	t.Helper()
	if a.Email != email || a.DefaultCurrency != currency {
		t.Errorf("session account = (%q, %q), want (%q, %q)", a.Email, a.DefaultCurrency, email, currency)
	}
}
