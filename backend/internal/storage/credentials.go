package storage

const credentialsMigration = `CREATE TABLE credentials (
	owner TEXT NOT NULL, id TEXT NOT NULL, service_id TEXT NOT NULL, label TEXT NOT NULL,
	created_at BIGINT NOT NULL, nonce BYTEA NOT NULL, ciphertext BYTEA NOT NULL,
	PRIMARY KEY(owner,id)
);`
