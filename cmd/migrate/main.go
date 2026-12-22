// Command migrate applies the pending database migrations and exits.
package main

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/nickbg321/project-tracker-api/db"
	"github.com/nickbg321/project-tracker-api/internal/config"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	context.AfterFunc(ctx, stop) // a second signal ends the process at once

	if err := run(ctx, os.Args[1:]); err != nil {
		log.Error("exiting", "error", err)
		os.Exit(1)
	}
	log.Info("database is up to date")
}

func run(ctx context.Context, args []string) error {
	if len(args) > 0 {
		return errors.New("migrate takes no arguments")
	}
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	return db.Migrate(ctx, cfg.DatabaseURL)
}
