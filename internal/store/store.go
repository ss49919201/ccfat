package store

import (
	"context"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	_ "embed"
	"errors"
	"fmt"
	"runtime"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-sql-driver/mysql"
)

var (
	ErrInvalidName        = errors.New("store: invalid name")
	ErrInvalidPassword    = errors.New("store: invalid password")
	ErrNameTaken          = errors.New("store: name already taken")
	ErrInvalidCredentials = errors.New("store: invalid credentials")
	ErrNoSession          = errors.New("store: no valid session")
)

const (
	SessionTTL = 3 * 24 * time.Hour

	pbkdf2Iterations = 600_000
	pbkdf2KeyLen     = 32
	saltLen          = 16

	mysqlErrDupEntry   = 1062
	mysqlErrDupKeyName = 1061
)

//go:embed schema.sql
var schema string

type Store struct {
	db *sql.DB
}

// Open は dsn で MySQL に接続する。
// スキーマの適用は Migrate で別途行う。
func Open(ctx context.Context, dsn string) (*Store, error) {
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		return nil, err
	}
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, err
	}
	return &Store{db: db}, nil
}

// Migrate は dsn の MySQL にスキーマの DDL を適用する。
func Migrate(ctx context.Context, dsn string) error {
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		return err
	}
	defer db.Close()

	if err := db.PingContext(ctx); err != nil {
		return err
	}

	for _, stmt := range splitStatements(schema) {
		if _, err := db.ExecContext(ctx, stmt); err != nil {
			if isMySQLError(err, mysqlErrDupKeyName) {
				continue
			}
			return fmt.Errorf("apply schema: %w", err)
		}
	}
	return nil
}

func splitStatements(sqlText string) []string {
	var stmts []string
	for _, part := range strings.Split(sqlText, ";") {
		stmt := strings.TrimSpace(part)
		if stmt != "" {
			stmts = append(stmts, stmt)
		}
	}
	return stmts
}

func isMySQLError(err error, number uint16) bool {
	var mysqlErr *mysql.MySQLError
	return errors.As(err, &mysqlErr) && mysqlErr.Number == number
}

func (s *Store) Close() error {
	return s.db.Close()
}

// ValidName は英数字・アンダースコア・ハイフンの3〜32文字。
func ValidName(name string) bool {
	if len(name) < 3 || len(name) > 32 {
		return false
	}
	for _, c := range name {
		if !('a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9' || c == '_' || c == '-') {
			return false
		}
	}
	return true
}

func ValidPassword(password string) bool {
	n := utf8.RuneCountInString(password)
	return n >= 8 && n <= 256
}

func (s *Store) CreateUser(ctx context.Context, name, password string) (int64, error) {
	if !ValidName(name) {
		return 0, ErrInvalidName
	}
	if !ValidPassword(password) {
		return 0, ErrInvalidPassword
	}

	salt := make([]byte, saltLen)
	rand.Read(salt)
	hash, err := hashPassword(ctx, password, salt, pbkdf2Iterations)
	if err != nil {
		return 0, err
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	now := time.Now().Unix()
	res, err := tx.ExecContext(ctx, `INSERT INTO users (name, created_at) VALUES (?, ?)`, name, now)
	if err != nil {
		if isMySQLError(err, mysqlErrDupEntry) {
			return 0, ErrNameTaken
		}
		return 0, err
	}
	userID, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO user_passwords (user_id, hash, salt, iterations, updated_at) VALUES (?, ?, ?, ?, ?)`,
		userID, hash, salt, pbkdf2Iterations, now,
	); err != nil {
		return 0, err
	}
	return userID, tx.Commit()
}

// Authenticate はユーザー名とパスワードを検証し、ユーザーIDを返す。
func (s *Store) Authenticate(ctx context.Context, name, password string) (int64, error) {
	var (
		userID     int64
		hash, salt []byte
		iterations int
	)
	err := s.db.QueryRowContext(ctx, `
		SELECT u.id, p.hash, p.salt, p.iterations
		FROM users u JOIN user_passwords p ON p.user_id = u.id
		WHERE u.name = ?`, name,
	).Scan(&userID, &hash, &salt, &iterations)
	if errors.Is(err, sql.ErrNoRows) {
		// ユーザーの存在有無で応答時間に差が出ないようにハッシュ計算だけ行う
		if _, err := hashPassword(ctx, password, make([]byte, saltLen), pbkdf2Iterations); err != nil {
			return 0, err
		}
		return 0, ErrInvalidCredentials
	}
	if err != nil {
		return 0, err
	}

	got, err := hashPassword(ctx, password, salt, iterations)
	if err != nil {
		return 0, err
	}
	if subtle.ConstantTimeCompare(got, hash) != 1 {
		return 0, ErrInvalidCredentials
	}
	return userID, nil
}

// CreateSession はログインセッションを作成し、Cookie に載せるトークンを返す。
// DB にはトークンのハッシュのみ保存する。
func (s *Store) CreateSession(ctx context.Context, userID int64) (string, time.Time, error) {
	token := rand.Text()
	now := time.Now()
	expiresAt := now.Add(SessionTTL)
	if _, err := s.db.ExecContext(ctx,
		`INSERT INTO password_login_sessions (token_hash, user_id, expires_at, created_at) VALUES (?, ?, ?, ?)`,
		hashToken(token), userID, expiresAt.Unix(), now.Unix(),
	); err != nil {
		return "", time.Time{}, err
	}
	return token, expiresAt, nil
}

func (s *Store) UserIDBySession(ctx context.Context, token string) (int64, error) {
	var userID int64
	err := s.db.QueryRowContext(ctx,
		`SELECT user_id FROM password_login_sessions WHERE token_hash = ? AND expires_at > ?`,
		hashToken(token), time.Now().Unix(),
	).Scan(&userID)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrNoSession
	}
	return userID, err
}

func (s *Store) DeleteSession(ctx context.Context, token string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM password_login_sessions WHERE token_hash = ?`, hashToken(token))
	return err
}

// Roast は豆の焙煎度。空文字は未設定。
type Roast string

const (
	RoastLight       Roast = "light"
	RoastMediumLight Roast = "medium_light"
	RoastMedium      Roast = "medium"
	RoastMediumDark  Roast = "medium_dark"
	RoastDark        Roast = "dark"
)

// Roasts は選択肢として表示する順の焙煎度一覧。
var Roasts = []Roast{RoastLight, RoastMediumLight, RoastMedium, RoastMediumDark, RoastDark}

func (r Roast) Valid() bool {
	return r == "" || slices.Contains(Roasts, r)
}

func (r Roast) Label() string {
	switch r {
	case RoastLight:
		return "浅煎り"
	case RoastMediumLight:
		return "中浅煎り"
	case RoastMedium:
		return "中煎り"
	case RoastMediumDark:
		return "中深煎り"
	case RoastDark:
		return "深煎り"
	}
	return ""
}

type Bean struct {
	ID    int64
	Name  string
	Roast Roast
}

func (s *Store) ListBeans(ctx context.Context, userID int64) ([]Bean, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, name, roast FROM beans WHERE user_id = ? ORDER BY name`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var beans []Bean
	for rows.Next() {
		var b Bean
		if err := rows.Scan(&b.ID, &b.Name, &b.Roast); err != nil {
			return nil, err
		}
		beans = append(beans, b)
	}
	return beans, rows.Err()
}

type Brew struct {
	ID          int64
	BeanName    string
	BeanRoast   Roast
	BrewedAt    time.Time
	DoseG       float64
	WaterG      float64
	WaterTempC  *float64
	BrewTimeSec *int64
	Grind       string
	Note        string
}

// Ratio は粉:湯の比率を "1:15.0" の形式で返す。
func (b Brew) Ratio() string {
	if b.DoseG == 0 {
		return "-"
	}
	return fmt.Sprintf("1:%.1f", b.WaterG/b.DoseG)
}

func (s *Store) ListBrews(ctx context.Context, userID int64) ([]Brew, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT b.id, bn.name, bn.roast, b.brewed_at, b.dose_g, b.water_g, b.water_temp_c, b.brew_time_sec, b.grind, b.note
		FROM brews b JOIN beans bn ON bn.id = b.bean_id
		WHERE b.user_id = ?
		ORDER BY b.brewed_at DESC, b.id DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var brews []Brew
	for rows.Next() {
		var (
			b        Brew
			brewedAt int64
		)
		if err := rows.Scan(&b.ID, &b.BeanName, &b.BeanRoast, &brewedAt, &b.DoseG, &b.WaterG, &b.WaterTempC, &b.BrewTimeSec, &b.Grind, &b.Note); err != nil {
			return nil, err
		}
		b.BrewedAt = time.Unix(brewedAt, 0)
		brews = append(brews, b)
	}
	return brews, rows.Err()
}

type NewBrew struct {
	BeanName    string
	BeanRoast   Roast
	BrewedAt    time.Time
	DoseG       float64
	WaterG      float64
	WaterTempC  *float64
	BrewTimeSec *int64
	Grind       string
	Note        string
}

// CreateBrew は抽出記録を追加する。豆が未登録なら同時に登録する。
// 登録済みの豆でも焙煎度が指定されていれば更新する。
func (s *Store) CreateBrew(ctx context.Context, userID int64, nb NewBrew) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	now := time.Now().Unix()
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO beans (user_id, name, roast, created_at) VALUES (?, ?, ?, ?) AS new
		ON DUPLICATE KEY UPDATE roast = IF(new.roast != '', new.roast, beans.roast)`,
		userID, nb.BeanName, nb.BeanRoast, now,
	); err != nil {
		return err
	}
	var beanID int64
	if err := tx.QueryRowContext(ctx,
		`SELECT id FROM beans WHERE user_id = ? AND name = ?`, userID, nb.BeanName,
	).Scan(&beanID); err != nil {
		return err
	}

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO brews (user_id, bean_id, brewed_at, dose_g, water_g, water_temp_c, brew_time_sec, grind, note, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		userID, beanID, nb.BrewedAt.Unix(), nb.DoseG, nb.WaterG, nb.WaterTempC, nb.BrewTimeSec, nb.Grind, nb.Note, now,
	); err != nil {
		return err
	}
	return tx.Commit()
}

// パスワードハッシュの計算は CPU を占有するため、同時実行数を制限して他のリクエストの処理余地を残す
var hashSem = make(chan struct{}, max(1, runtime.GOMAXPROCS(0)/2))

func hashPassword(ctx context.Context, password string, salt []byte, iterations int) ([]byte, error) {
	select {
	case hashSem <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	defer func() { <-hashSem }()
	return pbkdf2.Key(sha256.New, password, salt, iterations, pbkdf2KeyLen)
}

func hashToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}
