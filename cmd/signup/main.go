package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"golang.org/x/term"

	"github.com/ss49919201/ccfat/internal/store"
)

func main() {
	if err := run(); err != nil {
		slog.Error("signup failed", "error", err)
		os.Exit(1)
	}
}

func run() error {
	dsn := flag.String("dsn", "ccfat:ccfat@tcp(127.0.0.1:3306)/ccfat?parseTime=true&charset=utf8mb4&collation=utf8mb4_unicode_ci", "MySQL DSN")
	name := flag.String("name", "", "user name (3-32 chars: letters, digits, _, -)")
	flag.Parse()

	if *name == "" {
		return errors.New("name is required")
	}

	password, err := readPassword()
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	st, err := store.Open(ctx, *dsn)
	if err != nil {
		return err
	}
	defer st.Close()

	userID, err := st.CreateUser(ctx, *name, password)
	if err != nil {
		return err
	}
	slog.Info("user created", "id", userID, "name", *name)
	return nil
}

func readPassword() (string, error) {
	fmt.Fprint(os.Stderr, "Password: ")
	if term.IsTerminal(int(os.Stdin.Fd())) {
		b, err := term.ReadPassword(int(os.Stdin.Fd()))
		fmt.Fprintln(os.Stderr)
		if err != nil {
			return "", err
		}
		return string(b), nil
	}
	line, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", err
	}
	return strings.TrimRight(line, "\r\n"), nil
}
