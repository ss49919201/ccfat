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
	dsn := flag.String("dsn", "ccfat:ccfat@tcp(127.0.0.1:3306)/ccfat?parseTime=true&charset=utf8mb4&collation=utf8mb4_unicode_ci", "MySQL DSN")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := store.Migrate(ctx, *dsn); err != nil {
		return err
	}
	slog.Info("migration completed")
	return nil
}
