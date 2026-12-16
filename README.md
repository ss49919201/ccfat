# ccfat

## ローカル開発

MySQL を Docker Compose で起動する。

```sh
docker compose up -d
```

準備ができたらマイグレーションとサーバー起動:

```sh
go run ./cmd/db_migrate
go run ./cmd/http_server
```

デフォルトの DSN は `ccfat:ccfat@tcp(127.0.0.1:3306)/ccfat?...`。
別の接続先を使う場合は `-dsn` を渡す。

ユーザー作成:

```sh
go run ./cmd/signup -name alice
```
