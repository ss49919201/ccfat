package http

import (
	"net/http"
	"time"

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

	// リクエスト元ごとの制限: 連続10回、以降6秒に1回
	clientLimiter := ratelimit.New(6*time.Second, 10)
	// ユーザー名ごとの制限: 連続5回、以降1分に1回 (複数IPからの総当たり対策)
	nameLimiter := ratelimit.New(time.Minute, 5)

	mux.Handle("POST /api/signin", api.SignInHandler(st, clientLimiter, nameLimiter))
	mux.Handle("POST /api/signout", api.SignOutHandler(st))
	mux.Handle("POST /api/brews", api.CreateBrewHandler(st))

	// フォーム POST に対する CSRF 対策
	h := http.NewCrossOriginProtection().Handler(mux)
	return accesslog.Middleware(h)
}
