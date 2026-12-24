package main

import (
	"context"
	"embed"
	"io/fs"
	"log"
	"net/http"
	"os"
	"runtime"
	"strconv"
	"time"
)

//go:embed all:web
var assets embed.FS

func main() {
	dsn := os.Getenv("EXPTRACK_GO_DATABASE_URL")
	if dsn == "" {
		log.Fatal("EXPTRACK_GO_DATABASE_URL must point to the existing PostgreSQL database")
	}
	secure := true
	if value := os.Getenv("EXPTRACK_SESSION_COOKIE_SECURE"); value != "" {
		var err error
		secure, err = strconv.ParseBool(value)
		if err != nil {
			log.Fatal("EXPTRACK_SESSION_COOKIE_SECURE must be true or false")
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	db, err := openAccounts(ctx, dsn)
	cancel()
	if err != nil {
		log.Fatal(err)
	}

	server := &http.Server{
		Addr:              ":8080",
		Handler:           routes(db, secure),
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

func routes(db *accounts, secure bool) http.Handler {
	// The embed directive requires the web directory at build time.
	site, _ := fs.Sub(assets, "web")
	mux := http.NewServeMux()
	sessions := newSessions(secure)
	auth := authAPI{
		accounts: db, sessions: sessions, limiter: newAuthLimiter(),
		passwordWork: make(chan struct{}, runtime.GOMAXPROCS(0)),
	}
	auth.routes(mux)
	(expenseAPI{pool: db.pool}).routes(mux, sessions)
	mux.HandleFunc("GET /api/", http.NotFound)
	mux.HandleFunc("GET /actuator/health", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		status := http.StatusOK
		state := "UP"
		if err := db.ping(ctx); err != nil {
			status = http.StatusServiceUnavailable
			state = "DOWN"
		}
		writeJSON(w, status, struct {
			Status string `json:"status"`
		}{Status: state})
	})
	mux.Handle("GET /", http.FileServerFS(site))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		headers := w.Header()
		headers.Set("Cache-Control", "no-cache, no-store, max-age=0, must-revalidate")
		headers.Set("Pragma", "no-cache")
		headers.Set("Expires", "0")
		headers.Set("X-Content-Type-Options", "nosniff")
		headers.Set("X-Frame-Options", "DENY")
		headers.Set("X-XSS-Protection", "0")
		if r.TLS != nil {
			headers.Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}
		mux.ServeHTTP(w, r)
	})
}
