CREATE TABLE IF NOT EXISTS users (
	id         INTEGER PRIMARY KEY AUTOINCREMENT,
	name       TEXT    NOT NULL UNIQUE,
	created_at INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS user_passwords (
	user_id    INTEGER PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
	hash       BLOB    NOT NULL,
	salt       BLOB    NOT NULL,
	iterations INTEGER NOT NULL,
	updated_at INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS password_login_sessions (
	token_hash BLOB    PRIMARY KEY,
	user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	expires_at INTEGER NOT NULL,
	created_at INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS beans (
	id         INTEGER PRIMARY KEY AUTOINCREMENT,
	user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	name       TEXT    NOT NULL,
	roast      TEXT    NOT NULL DEFAULT '' CHECK (roast IN ('', 'light', 'medium_light', 'medium', 'medium_dark', 'dark')),
	created_at INTEGER NOT NULL,
	UNIQUE (user_id, name)
);

CREATE TABLE IF NOT EXISTS brews (
	id            INTEGER PRIMARY KEY AUTOINCREMENT,
	user_id       INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	bean_id       INTEGER NOT NULL REFERENCES beans(id),
	brewed_at     INTEGER NOT NULL,
	dose_g        REAL    NOT NULL,
	water_g       REAL    NOT NULL,
	water_temp_c  REAL,
	brew_time_sec INTEGER,
	grind         TEXT    NOT NULL DEFAULT '',
	note          TEXT    NOT NULL DEFAULT '',
	created_at    INTEGER NOT NULL
);

CREATE INDEX IF NOT EXISTS brews_user_id_brewed_at ON brews (user_id, brewed_at DESC);
