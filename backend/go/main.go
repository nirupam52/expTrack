package main

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"os"
	"os/signal"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	listenAddr = ":8080"
	healthPath = "/healthz"
)

//go:embed all:web
var assets embed.FS

func main() {
	var err error
	if len(os.Args) == 2 && os.Args[1] == "healthcheck" {
		err = healthcheck()
	} else {
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		err = run(ctx)
		stop()
	}
	if err != nil {
		slog.Error("exptrack", "error", err)
		os.Exit(1)
	}
}

func healthcheck() error {
	client := http.Client{Timeout: 2 * time.Second}
	res, err := client.Get("http://127.0.0.1" + listenAddr + healthPath)
	if err != nil {
		return fmt.Errorf("health check: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusNoContent {
		return fmt.Errorf("health check: %s", res.Status)
	}
	return nil
}

func run(ctx context.Context) error {
	dsn := os.Getenv("EXPTRACK_GO_DATABASE_URL")
	if dsn == "" && os.Getenv("PGHOST") == "" {
		return errors.New("set EXPTRACK_GO_DATABASE_URL or PostgreSQL connection environment variables including PGHOST")
	}
	secure := true
	if value := os.Getenv("EXPTRACK_SESSION_COOKIE_SECURE"); value != "" {
		var err error
		secure, err = strconv.ParseBool(value)
		if err != nil {
			return errors.New("EXPTRACK_SESSION_COOKIE_SECURE must be true or false")
		}
	}

	trustedProxies, err := parseTrustedProxies(os.Getenv("EXPTRACK_TRUSTED_PROXY_CIDRS"))
	if err != nil {
		return err
	}

	startup, cancel := context.WithTimeout(ctx, 15*time.Second)
	pool, err := openDatabase(startup, dsn)
	cancel()
	if err != nil {
		if ctx.Err() != nil {
			return nil
		}
		return err
	}
	defer pool.Close()

	listener, err := net.Listen("tcp", listenAddr)
	if err != nil {
		return fmt.Errorf("listen: %w", err)
	}
	server := &http.Server{
		Handler:           routes(pool, secure, trustedProxies),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	slog.Info("listening", "addr", listener.Addr())
	return serve(ctx, server, listener)
}

func openDatabase(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
	config, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		// A parse error can contain credentials from the connection string.
		return nil, errors.New("invalid PostgreSQL connection configuration")
	}
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		return nil, fmt.Errorf("open PostgreSQL pool: %s", errorKind(err))
	}
	if err := prepareSchema(ctx, pool); err != nil {
		pool.Close()
		return nil, fmt.Errorf("initialize PostgreSQL schema: %s", errorKind(err))
	}
	return pool, nil
}

func serve(ctx context.Context, server *http.Server, listener net.Listener) error {
	done := make(chan error, 1)
	go func() { done <- server.Serve(listener) }()

	select {
	case err := <-done:
		if !errors.Is(err, http.ErrServerClosed) {
			return fmt.Errorf("serve HTTP: %w", err)
		}
		return nil
	case <-ctx.Done():
		// The signal context is already canceled. Let active requests finish.
		shutdown, cancel := context.WithTimeout(context.WithoutCancel(ctx), 8*time.Second)
		defer cancel()
		err := server.Shutdown(shutdown)
		if err != nil {
			err = errors.Join(err, server.Close())
		}
		if serveErr := <-done; !errors.Is(serveErr, http.ErrServerClosed) {
			err = errors.Join(err, serveErr)
		}
		if err != nil {
			return fmt.Errorf("shut down HTTP: %w", err)
		}
		return nil
	}
}

func routes(pool *pgxpool.Pool, secure bool, trustedProxies []netip.Prefix) http.Handler {
	// The embed directive requires the web directory at build time.
	site, _ := fs.Sub(assets, "web")
	mux := http.NewServeMux()
	sessions := newSessions(secure)
	auth := authAPI{
		accounts: accounts{pool: pool}, sessions: sessions, limiter: newAuthLimiter(trustedProxies),
		passwordWork: make(chan struct{}, min(runtime.GOMAXPROCS(0), 4)),
	}
	auth.routes(mux)
	(expenseAPI{pool: pool, sessions: sessions}).routes(mux)
	mux.HandleFunc("GET /api/", http.NotFound)
	mux.HandleFunc("GET "+healthPath, func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), time.Second)
		defer cancel()
		if err := pool.Ping(ctx); err != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	mux.Handle("GET /", http.FileServerFS(staticFiles{site}))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		headers := w.Header()
		switch {
		case strings.HasPrefix(r.URL.Path, "/api/"), r.URL.Path == healthPath:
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
