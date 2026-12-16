package api

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ss49919201/ccfat/internal/http/ratelimit"
	"github.com/ss49919201/ccfat/internal/http/session"
	"github.com/ss49919201/ccfat/internal/store"
)

// ページに対応したAPI
// ページのフォームから POST され、処理後にページへリダイレクトする。
// エラー時は ?error=<code> を付けて元のページへ戻す。

// 永続化はsqlite
// users, user_password, password_login_session, brews, beans

const maxFormBytes = 64 << 10

// SignInページに対応するAPI
// 総当たり対策として、リクエスト元ごと・ユーザー名ごとに試行回数を制限する。
func SignInHandler(st *store.Store, clientLimiter, nameLimiter *ratelimit.Limiter) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !clientLimiter.Allow(ratelimit.ClientKey(r)) {
			redirectError(w, r, "/signin", "too_many_requests")
			return
		}

		r.Body = http.MaxBytesReader(w, r.Body, maxFormBytes)
		name := r.PostFormValue("name")
		password := r.PostFormValue("password")

		// 登録できない形式のユーザー名は存在し得ないので、ハッシュ計算せずに弾く
		if !store.ValidName(name) {
			redirectError(w, r, "/signin", "invalid_credentials")
			return
		}
		if !nameLimiter.Allow(name) {
			redirectError(w, r, "/signin", "too_many_requests")
			return
		}

		userID, err := st.Authenticate(r.Context(), name, password)
		if errors.Is(err, store.ErrInvalidCredentials) {
			redirectError(w, r, "/signin", "invalid_credentials")
			return
		}
		if err != nil {
			internalError(w, r, "/signin", err)
			return
		}
		if err := startSession(w, r, st, userID); err != nil {
			internalError(w, r, "/signin", err)
			return
		}
		http.Redirect(w, r, "/brews", http.StatusSeeOther)
	})
}

func SignOutHandler(st *store.Store) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if token, ok := session.Token(r); ok {
			if err := st.DeleteSession(r.Context(), token); err != nil {
				slog.ErrorContext(r.Context(), "delete session failed", "error", err)
			}
		}
		session.ClearCookie(w, r)
		http.Redirect(w, r, "/signin", http.StatusSeeOther)
	})
}

// 抽出記録一覧ページに対応するAPI (抽出記録の追加)
func CreateBrewHandler(st *store.Store) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		userID, ok := session.UserID(r, st)
		if !ok {
			http.Redirect(w, r, "/signin", http.StatusSeeOther)
			return
		}

		r.Body = http.MaxBytesReader(w, r.Body, maxFormBytes)
		nb, ok := parseNewBrew(r)
		if !ok {
			redirectError(w, r, "/brews", "invalid_brew")
			return
		}
		if err := st.CreateBrew(r.Context(), userID, nb); err != nil {
			internalError(w, r, "/brews", err)
			return
		}
		http.Redirect(w, r, "/brews", http.StatusSeeOther)
	})
}

func parseNewBrew(r *http.Request) (store.NewBrew, bool) {
	var nb store.NewBrew

	nb.BeanName = strings.TrimSpace(r.PostFormValue("bean_name"))
	if nb.BeanName == "" || utf8.RuneCountInString(nb.BeanName) > 100 {
		return nb, false
	}
	nb.BeanRoast = store.Roast(r.PostFormValue("bean_roast"))
	if !nb.BeanRoast.Valid() {
		return nb, false
	}

	brewedAt, err := time.ParseInLocation("2006-01-02T15:04", r.PostFormValue("brewed_at"), time.Local)
	if err != nil {
		return nb, false
	}
	nb.BrewedAt = brewedAt

	if nb.DoseG, err = strconv.ParseFloat(r.PostFormValue("dose_g"), 64); err != nil || nb.DoseG <= 0 {
		return nb, false
	}
	if nb.WaterG, err = strconv.ParseFloat(r.PostFormValue("water_g"), 64); err != nil || nb.WaterG <= 0 {
		return nb, false
	}

	if v := r.PostFormValue("water_temp_c"); v != "" {
		temp, err := strconv.ParseFloat(v, 64)
		if err != nil || temp < 0 || temp > 100 {
			return nb, false
		}
		nb.WaterTempC = &temp
	}
	if v := r.PostFormValue("brew_time_sec"); v != "" {
		sec, err := strconv.ParseInt(v, 10, 64)
		if err != nil || sec < 0 {
			return nb, false
		}
		nb.BrewTimeSec = &sec
	}

	nb.Grind = strings.TrimSpace(r.PostFormValue("grind"))
	nb.Note = strings.TrimSpace(r.PostFormValue("note"))
	if utf8.RuneCountInString(nb.Grind) > 100 || utf8.RuneCountInString(nb.Note) > 1000 {
		return nb, false
	}
	return nb, true
}

// startSession は新しいセッションを発行して Cookie に設定する。
// 既存のセッションがあれば、置き換えた後も有効なまま残らないよう削除する。
func startSession(w http.ResponseWriter, r *http.Request, st *store.Store, userID int64) error {
	if token, ok := session.Token(r); ok {
		if err := st.DeleteSession(r.Context(), token); err != nil {
			return err
		}
	}
	token, expiresAt, err := st.CreateSession(r.Context(), userID)
	if err != nil {
		return err
	}
	session.SetCookie(w, r, token, expiresAt)
	return nil
}

func redirectError(w http.ResponseWriter, r *http.Request, page, code string) {
	http.Redirect(w, r, page+"?error="+code, http.StatusSeeOther)
}

func internalError(w http.ResponseWriter, r *http.Request, page string, err error) {
	slog.ErrorContext(r.Context(), "api handler failed", "path", r.URL.Path, "error", err)
	redirectError(w, r, page, "internal")
}
