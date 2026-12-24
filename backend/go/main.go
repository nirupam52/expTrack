package main

import (
	"context"
	"embed"
	"io/fs"
	"log"
	"net/http"
	"net/netip"
	"os"
	"runtime"
	"strconv"
	"strings"
	"time"
)

//go:embed all:web
var assets embed.FS

func main() {
	if len(os.Args) == 2 && os.Args[1] == "healthcheck" {
		client := http.Client{Timeout: 2 * time.Second}
		response, err := client.Get("http://127.0.0.1:8080/healthz")
		if err != nil {
			log.Fatal(err)
		}
		response.Body.Close()
		if response.StatusCode != http.StatusNoContent {
			log.Fatalf("health check: %s", response.Status)
		}
		return
	}

	dsn := os.Getenv("EXPTRACK_GO_DATABASE_URL")
	if dsn == "" && os.Getenv("PGHOST") == "" {
		log.Fatal("set EXPTRACK_GO_DATABASE_URL or PostgreSQL connection environment variables including PGHOST")
	}
	secure := true
	if value := os.Getenv("EXPTRACK_SESSION_COOKIE_SECURE"); value != "" {
		var err error
		secure, err = strconv.ParseBool(value)
		if err != nil {
			log.Fatal("EXPTRACK_SESSION_COOKIE_SECURE must be true or false")
		}
	}

	trustedProxies, err := parseTrustedProxies(os.Getenv("EXPTRACK_TRUSTED_PROXY_CIDRS"))
	if err != nil {
		log.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	db, err := openAccounts(ctx, dsn)
	if err == nil {
		err = prepareSchema(ctx, db.pool)
	}
	cancel()
	if err != nil {
		if db != nil {
			db.close()
		}
		log.Fatalf("initialize PostgreSQL: %v", err)
	}

	server := &http.Server{
		Addr:              ":8080",
		Handler:           routes(db, secure, trustedProxies),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	log.Printf("Listening on %s", server.Addr)
	err = server.ListenAndServe()
	db.close()
	log.Fatal(err)
}

func routes(db *accounts, secure bool, trustedProxies []netip.Prefix) http.Handler {
	// The embed directive requires the web directory at build time.
	site, _ := fs.Sub(assets, "web")
	mux := http.NewServeMux()
	sessions := newSessions(secure)
	auth := authAPI{
		accounts: db, sessions: sessions, limiter: newAuthLimiter(trustedProxies),
		passwordWork: make(chan struct{}, min(runtime.GOMAXPROCS(0), 4)),
	}
	auth.routes(mux)
	(expenseAPI{pool: db.pool, sessions: sessions}).routes(mux)
	mux.HandleFunc("GET /api/", http.NotFound)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), time.Second)
		defer cancel()
		if err := db.ping(ctx); err != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	mux.Handle("GET /", http.FileServerFS(staticFiles{site}))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		headers := w.Header()
		switch {
		case strings.HasPrefix(r.URL.Path, "/api/"), r.URL.Path == "/healthz":
			headers.Set("Cache-Control", "no-store")
		case strings.HasPrefix(r.URL.Path, "/_app/immutable/"):
			headers.Set("Cache-Control", "public, max-age=31536000, immutable")
		default:
			headers.Set("Cache-Control", "no-cache")
		}
		headers.Set("X-Content-Type-Options", "nosniff")
		headers.Set("X-Frame-Options", "DENY")
		if r.TLS != nil {
			headers.Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}
		mux.ServeHTTP(w, r)
	})
}
