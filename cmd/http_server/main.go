package main

import (
	"context"
	"errors"
	"flag"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"golang.org/x/crypto/acme/autocert"

	apphttp "github.com/ss49919201/ccfat/internal/http"
	"github.com/ss49919201/ccfat/internal/otelx"
	"github.com/ss49919201/ccfat/internal/store"
)

func main() {
	if err := run(); err != nil {
		slog.Error("server exited", "error", err)
		os.Exit(1)
	}
}

func run() error {
	addr := flag.String("addr", ":8080", "listen address (used when -domain is empty)")
	dsn := flag.String("dsn", "", "MySQL DSN (required)")
	domains := flag.String("domain", "", "comma-separated domains to serve over HTTPS with autocert (Let's Encrypt)")
	httpAddr := flag.String("http-addr", ":80", "listen address for ACME HTTP-01 challenge and HTTPS redirect (autocert only)")
	httpsAddr := flag.String("https-addr", ":443", "listen address for HTTPS (autocert only)")
	certCache := flag.String("cert-cache", "certs", "directory to cache certificates (autocert only)")
	acmeEmail := flag.String("acme-email", "", "contact email for the ACME account (autocert only, optional)")
	flag.Parse()

	if *dsn == "" {
		return errors.New("-dsn is required")
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	shutdownLogs, err := otelx.SetupLogs(ctx)
	if err != nil {
		return err
	}
	defer func() {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := shutdownLogs(shutdownCtx); err != nil {
			slog.Error("otel logs shutdown failed", "error", err)
		}
	}()

	shutdownTraces, err := otelx.SetupTraces(ctx)
	if err != nil {
		return err
	}
	defer func() {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := shutdownTraces(shutdownCtx); err != nil {
			slog.Error("otel traces shutdown failed", "error", err)
		}
	}()

	st, err := store.Open(ctx, *dsn)
	if err != nil {
		return err
	}
	defer st.Close()

	handler := apphttp.NewHandler(st)

	var servers []*http.Server
	errCh := make(chan error, 2)

	if *domains == "" {
		srv := newServer(*addr, handler)
		servers = append(servers, srv)
		go func() {
			slog.Info("listening", "addr", srv.Addr)
			errCh <- srv.ListenAndServe()
		}()
	} else {
		m := &autocert.Manager{
			Prompt:     autocert.AcceptTOS,
			HostPolicy: autocert.HostWhitelist(splitDomains(*domains)...),
			Cache:      autocert.DirCache(*certCache),
			Email:      *acmeEmail,
		}

		httpsSrv := newServer(*httpsAddr, handler)
		httpsSrv.TLSConfig = m.TLSConfig()

		httpSrv := newServer(*httpAddr, m.HTTPHandler(nil))
		servers = append(servers, httpsSrv, httpSrv)

		go func() {
			slog.Info("start listening (https)", "addr", httpsSrv.Addr, "domain", *domains)
			errCh <- httpsSrv.ListenAndServeTLS("", "")
		}()
		go func() {
			slog.Info("start listening (http)", "addr", httpSrv.Addr)
			errCh <- httpSrv.ListenAndServe()
		}()
	}

	var runErr error
	select {
	case err := <-errCh:
		if !errors.Is(err, http.ErrServerClosed) {
			runErr = err
		}
	case <-ctx.Done():
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	for _, srv := range servers {
		if err := srv.Shutdown(shutdownCtx); err != nil {
			runErr = errors.Join(runErr, err)
		}
	}
	return runErr
}

func newServer(addr string, handler http.Handler) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
}

func splitDomains(s string) []string {
	var domains []string
	for d := range strings.SplitSeq(s, ",") {
		if d = strings.TrimSpace(d); d != "" {
			domains = append(domains, d)
		}
	}
	return domains
}
