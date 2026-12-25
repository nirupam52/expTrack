package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/nirupam52/expTrack/backend/go/internal/app"
)

func main() {
	var err error
	if len(os.Args) == 2 && os.Args[1] == "healthcheck" {
		err = app.Healthcheck()
	} else {
		err = run()
	}
	if err != nil {
		slog.Error("exptrack", "error", err)
		os.Exit(1)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	site, err := webFiles()
	if err != nil {
		return err
	}
	return app.Run(ctx, site)
}
