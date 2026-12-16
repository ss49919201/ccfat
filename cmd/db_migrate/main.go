package main

import (
	"context"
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
	dbPath := flag.String("db", "ccfat.db", "sqlite database file path")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := store.Migrate(ctx, *dbPath); err != nil {
		return err
	}
	slog.Info("migration completed", "db", *dbPath)
	return nil
}
