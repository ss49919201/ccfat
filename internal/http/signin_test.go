package http_test

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apphttp "github.com/ss49919201/ccfat/internal/http"
	"github.com/ss49919201/ccfat/internal/store"
)

const defaultTestDSN = "ccfat:ccfat@tcp(127.0.0.1:3306)/ccfat"

// POST /api/signin が保証する振る舞い:
//   - 正しい認証情報 → 303 /brews と、そのユーザーのセッション cookie
//   - 失敗（パスワード誤り・未知ユーザー・不正な name）→ 303 /signin?error=invalid_credentials、セッションなし

func TestSignIn_ValidCredentials_StartsSessionAndRedirectsToBrews(t *testing.T) {
	st, srv := startAPIServer(t)

	name, password := uniqueName(t), "correct-password"
	userID, err := st.CreateUser(context.Background(), name, password)
	require.NoError(t, err)

	resp := postSignIn(t, srv.URL, name, password)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusSeeOther, resp.StatusCode)
	assert.Equal(t, "/brews", resp.Header.Get("Location"))

	token := sessionCookie(resp)
	require.NotEmpty(t, token)

	gotUserID, err := st.UserIDBySession(context.Background(), token)
	require.NoError(t, err)
	assert.Equal(t, userID, gotUserID)
}

func TestSignIn_WrongPassword_RejectsWithoutSession(t *testing.T) {
	st, srv := startAPIServer(t)

	name, password := uniqueName(t), "correct-password"
	_, err := st.CreateUser(context.Background(), name, password)
	require.NoError(t, err)

	resp := postSignIn(t, srv.URL, name, "wrong-password")
	defer resp.Body.Close()
	assertRejectedSignIn(t, resp)
}

func TestSignIn_UnknownUser_RejectsWithoutSession(t *testing.T) {
	_, srv := startAPIServer(t)

	resp := postSignIn(t, srv.URL, uniqueName(t), "any-password")
	defer resp.Body.Close()
	assertRejectedSignIn(t, resp)
}

func TestSignIn_InvalidName_RejectsWithoutSession(t *testing.T) {
	_, srv := startAPIServer(t)

	resp := postSignIn(t, srv.URL, "ab", "any-password")
	defer resp.Body.Close()
	assertRejectedSignIn(t, resp)
}

// assertRejectedSignIn は失敗時の共通契約を検証する:
// 303 /signin?error=invalid_credentials かつ session cookie なし。
func assertRejectedSignIn(t *testing.T, resp *http.Response) {
	t.Helper()
	assert.Equal(t, http.StatusSeeOther, resp.StatusCode)
	assert.Equal(t, "/signin?error=invalid_credentials", resp.Header.Get("Location"))
	assert.Empty(t, sessionCookie(resp))
}

func startAPIServer(t *testing.T) (*store.Store, *httptest.Server) {
	t.Helper()

	dsn := os.Getenv("CCFAT_TEST_DSN")
	if dsn == "" {
		dsn = defaultTestDSN
	}

	ctx := context.Background()
	if err := store.Migrate(ctx, dsn); err != nil {
		t.Skipf("MySQL unavailable (%v); start docker compose or set CCFAT_TEST_DSN", err)
	}
	st, err := store.Open(ctx, dsn)
	if err != nil {
		t.Skipf("MySQL unavailable (%v); start docker compose or set CCFAT_TEST_DSN", err)
	}
	t.Cleanup(func() { st.Close() })

	srv := httptest.NewServer(apphttp.NewHandler(st))
	t.Cleanup(srv.Close)
	return st, srv
}

func postSignIn(t *testing.T, baseURL, name, password string) *http.Response {
	t.Helper()

	form := url.Values{
		"name":     {name},
		"password": {password},
	}
	req, err := http.NewRequest(http.MethodPost, baseURL+"/api/signin", strings.NewReader(form.Encode()))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	client := &http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	resp, err := client.Do(req)
	require.NoError(t, err)
	return resp
}

func sessionCookie(resp *http.Response) string {
	for _, c := range resp.Cookies() {
		if c.Name == "session" && c.Value != "" {
			return c.Value
		}
	}
	return ""
}

func uniqueName(t *testing.T) string {
	t.Helper()
	var b [4]byte
	_, err := rand.Read(b[:])
	require.NoError(t, err)
	return "u" + hex.EncodeToString(b[:])
}
