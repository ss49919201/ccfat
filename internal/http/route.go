package http

import (
	"net/http"
	"time"

	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"

	"github.com/ss49919201/ccfat/internal/http/accesslog"
	"github.com/ss49919201/ccfat/internal/http/api"
	"github.com/ss49919201/ccfat/internal/http/page"
	"github.com/ss49919201/ccfat/internal/http/ratelimit"
	"github.com/ss49919201/ccfat/internal/store"
)

func NewHandler(st *store.Store) http.Handler {
	mux := http.NewServeMux()

	mux.Handle("GET /{$}", http.RedirectHandler("/brews", http.StatusSeeOther))
	mux.Handle("GET /brews", page.BrewListHandler(st))
	mux.Handle("GET /signin", page.SignInHandler(st))

	clientLimiter := ratelimit.New(6*time.Second, 10)

	nameLimiter := ratelimit.New(time.Minute, 5)

	mux.Handle("POST /api/signin", api.SignInHandler(st, clientLimiter, nameLimiter))
	mux.Handle("POST /api/signout", api.SignOutHandler(st))
	mux.Handle("POST /api/brews", api.CreateBrewHandler(st))

	h := http.NewCrossOriginProtection().Handler(mux)
	h = accesslog.Middleware(h)
	return otelhttp.NewHandler(h, "ccfat")
}
