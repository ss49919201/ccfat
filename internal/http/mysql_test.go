package http_test

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"fmt"
	"os"
	"testing"

	"github.com/go-sql-driver/mysql"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	tcmysql "github.com/testcontainers/testcontainers-go/modules/mysql"
)

// mysqlAdminConfig は TestMain で起動した MySQL コンテナへの接続設定。
// テストごとの論理データベースを作成・削除するために使う。
var mysqlAdminConfig *mysql.Config

func TestMain(m *testing.M) {
	os.Exit(runTests(m))
}

func runTests(m *testing.M) (code int) {
	ctx := context.Background()

	ctr, err := tcmysql.Run(ctx, "mysql:8.4",
		tcmysql.WithUsername("root"),
		tcmysql.WithPassword("root"),
	)
	if ctr != nil {
		defer func() {
			if err := testcontainers.TerminateContainer(ctr); err != nil {
				fmt.Fprintf(os.Stderr, "terminate mysql container: %v\n", err)
				if code == 0 {
					code = 1
				}
			}
		}()
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "start mysql container: %v\n", err)
		return 1
	}

	dsn, err := ctr.ConnectionString(ctx)
	if err != nil {
		fmt.Fprintf(os.Stderr, "mysql connection string: %v\n", err)
		return 1
	}
	cfg, err := mysql.ParseDSN(dsn)
	if err != nil {
		fmt.Fprintf(os.Stderr, "parse mysql dsn: %v\n", err)
		return 1
	}
	cfg.DBName = ""
	mysqlAdminConfig = cfg

	db, err := sql.Open("mysql", cfg.FormatDSN())
	if err != nil {
		fmt.Fprintf(os.Stderr, "open mysql: %v\n", err)
		return 1
	}
	defer db.Close()
	if err := db.PingContext(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "connect mysql: %v\n", err)
		return 1
	}

	return m.Run()
}

// createTestDatabase は、このテスト専用の論理データベースを作成し、その DSN を返す。
// テスト終了時にデータベースを削除する。
func createTestDatabase(t *testing.T) string {
	t.Helper()

	var suffix [8]byte
	_, err := rand.Read(suffix[:])
	require.NoError(t, err)
	name := "test_" + hex.EncodeToString(suffix[:])

	admin, err := sql.Open("mysql", mysqlAdminConfig.FormatDSN())
	require.NoError(t, err)
	t.Cleanup(func() { admin.Close() })

	ctx := context.Background()
	_, err = admin.ExecContext(ctx, "CREATE DATABASE `"+name+"` CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci")
	require.NoError(t, err)
	t.Cleanup(func() {
		_, err := admin.ExecContext(context.Background(), "DROP DATABASE `"+name+"`")
		require.NoError(t, err)
	})

	cfg := mysqlAdminConfig.Clone()
	cfg.DBName = name
	return cfg.FormatDSN()
}
