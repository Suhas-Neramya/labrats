package storage

const chatsMigration = `CREATE TABLE chats (
	owner TEXT NOT NULL, id TEXT NOT NULL, body BYTEA NOT NULL, updated_at BIGINT NOT NULL,
	PRIMARY KEY(owner,id)
);`
