package main

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"
)

func TestAuthRoutesRateLimitBeforeCSRF(t *testing.T) {
	mux := http.NewServeMux()
	api := authAPI{sessions: newSessions(false), limiter: newAuthLimiter()}
	api.routes(mux)
	server := httptest.NewServer(mux)
	defer server.Close()

	post := func(path string, forwarded bool, want int) {
		t.Helper()
		req, err := http.NewRequest(http.MethodPost, server.URL+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		if forwarded {
			req.Header.Set("Forwarded", "for=198.51.100.42")
			req.Header.Set("X-Forwarded-For", "198.51.100.42")
			req.Header.Set("X-Real-Ip", "198.51.100.42")
		}
		res, err := server.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != want {
			t.Fatalf("POST %s: status = %d, want %d", path, res.StatusCode, want)
		}
	}
	for _, path := range []string{"/api/auth/login", "/api/auth/register"} {
		for range 10 {
			post(path, false, http.StatusForbidden)
		}
		post(path, false, http.StatusTooManyRequests)
		post(path, true, http.StatusTooManyRequests)
	}
}

func TestAuthLimiterUsesIPAndRouteForFixedWindow(t *testing.T) {
	clock := time.Unix(0, 0)
	limiter := newAuthLimiter()
	limiter.now = func() time.Time { return clock }
	request := authRateRequest("/api/auth/login", "[::ffff:192.0.2.1]:80")
	for i := range 10 {
		if !limiter.accepts(request) {
			t.Fatalf("attempt %d was rejected", i+1)
		}
	}

	clock = clock.Add(59 * time.Second)
	request.RemoteAddr = "192.0.2.1:81"
	request.Header.Set("X-Forwarded-For", "192.0.2.2")
	if limiter.accepts(request) {
		t.Fatal("changing source port and forwarded IP bypassed the limit")
	}
	if !limiter.accepts(authRateRequest("/api/auth/register", request.RemoteAddr)) {
		t.Fatal("login limit also blocked registration")
	}
	if !limiter.accepts(authRateRequest("/api/auth/login", "192.0.2.2:80")) {
		t.Fatal("login limit also blocked another IP")
	}
	clock = clock.Add(time.Second)
	if !limiter.accepts(request) {
		t.Fatal("window did not reset 60 seconds after its first attempt")
	}
}

func TestAuthLimiterEvictsLeastRecentlyUsedClient(t *testing.T) {
	limiter := newAuthLimiter()
	limiter.now = func() time.Time { return time.Unix(0, 0) }
	oldest := authRateRequest("/api/auth/login", "192.0.2.1:80")
	used := authRateRequest("/api/auth/login", "192.0.2.2:80")
	for range 10 {
		limiter.accepts(oldest)
		limiter.accepts(used)
	}
	other := authRateRequest("/api/auth/login", "")
	for i := range 9998 {
		other.RemoteAddr = "[2001:db8::" + strconv.FormatInt(int64(i), 16) + "]:80"
		limiter.accepts(other)
	}
	if limiter.accepts(used) {
		t.Fatal("client was evicted before reaching the 10,000-key ceiling")
	}
	other.RemoteAddr = "[2001:db8::ffff]:80"
	limiter.accepts(other)
	if !limiter.accepts(oldest) {
		t.Fatal("least-recently-used client was not evicted")
	}
	if limiter.accepts(used) {
		t.Fatal("most recently rejected client was evicted instead")
	}
}

func authRateRequest(route, remote string) *http.Request {
	request := httptest.NewRequest(http.MethodPost, route, nil)
	request.RemoteAddr = remote
	return request
}
