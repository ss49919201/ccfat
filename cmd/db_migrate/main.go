package main

import (
	"context"
	"errors"
	"flag"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/ss49919201/ccfat/internal/store"
)

func main() {
	if err := run(); err != nil {
		slog.Error("migration failed", "error", err)
		os.Exit(1)
	}
}

func run() error {
	dsn := flag.String("dsn", "", "MySQL DSN (required)")
	flag.Parse()

	if *dsn == "" {
		return errors.New("-dsn is required")
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := store.Migrate(ctx, *dsn); err != nil {
		return err
	}
	slog.Info("migration completed")
	return nil
}
