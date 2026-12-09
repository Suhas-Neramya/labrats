package storage

const sessionsMigration = `CREATE TABLE sessions (
	token_hash BYTEA PRIMARY KEY, owner TEXT NOT NULL, expires_at BIGINT NOT NULL
);
CREATE INDEX sessions_expiry ON sessions(expires_at);`
