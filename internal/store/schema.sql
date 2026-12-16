CREATE TABLE IF NOT EXISTS users (
	id         BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
	name       VARCHAR(32) NOT NULL,
	created_at BIGINT NOT NULL,
	UNIQUE KEY users_name (name)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS user_passwords (
	user_id    BIGINT NOT NULL PRIMARY KEY,
	hash       BLOB NOT NULL,
	salt       BLOB NOT NULL,
	iterations INT NOT NULL,
	updated_at BIGINT NOT NULL,
	CONSTRAINT fk_user_passwords_user FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS password_login_sessions (
	token_hash VARBINARY(32) NOT NULL PRIMARY KEY,
	user_id    BIGINT NOT NULL,
	expires_at BIGINT NOT NULL,
	created_at BIGINT NOT NULL,
	CONSTRAINT fk_password_login_sessions_user FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS beans (
	id         BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
	user_id    BIGINT NOT NULL,
	name       VARCHAR(255) NOT NULL,
	roast      VARCHAR(32) NOT NULL DEFAULT '',
	created_at BIGINT NOT NULL,
	UNIQUE KEY beans_user_id_name (user_id, name),
	CONSTRAINT fk_beans_user FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE,
	CONSTRAINT beans_roast_check CHECK (roast IN ('', 'light', 'medium_light', 'medium', 'medium_dark', 'dark'))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS brews (
	id            BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
	user_id       BIGINT NOT NULL,
	bean_id       BIGINT NOT NULL,
	brewed_at     BIGINT NOT NULL,
	dose_g        DOUBLE NOT NULL,
	water_g       DOUBLE NOT NULL,
	water_temp_c  DOUBLE NULL,
	brew_time_sec BIGINT NULL,
	grind         VARCHAR(255) NOT NULL DEFAULT '',
	note          TEXT NOT NULL,
	created_at    BIGINT NOT NULL,
	CONSTRAINT fk_brews_user FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE,
	CONSTRAINT fk_brews_bean FOREIGN KEY (bean_id) REFERENCES beans(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE INDEX brews_user_id_brewed_at ON brews (user_id, brewed_at DESC);
