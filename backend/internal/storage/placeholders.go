package storage

import (
	"context"
	"database/sql"
	"errors"

	"gov-ai/backend/internal/masking"
)

func migratePlaceholders(db *sql.DB) error {
	_, err := db.Exec(`CREATE TABLE IF NOT EXISTS pii_placeholders (
		id TEXT PRIMARY KEY, owner TEXT NOT NULL, chat TEXT NOT NULL, kind TEXT NOT NULL,
		fingerprint BLOB NOT NULL, sealed BLOB NOT NULL, created_at INTEGER NOT NULL DEFAULT (unixepoch()),
		UNIQUE(owner, chat, fingerprint)
	)`)
	return err
}

// placeholderVault keeps the encrypted placeholder mappings; masking does the encryption.
type placeholderVault struct{ db *sql.DB }

func (v placeholderVault) Put(ctx context.Context, rec masking.Record) (string, error) {
	if _, err := v.db.ExecContext(ctx, `INSERT INTO pii_placeholders(id,owner,chat,kind,fingerprint,sealed) VALUES(?,?,?,?,?,?) ON CONFLICT(owner,chat,fingerprint) DO NOTHING`,
		rec.ID, rec.Scope.OwnerID, rec.Scope.ChatID, string(rec.Kind), rec.Fingerprint, rec.Sealed); err != nil {
		return "", err
	}
	var id string
	err := v.db.QueryRowContext(ctx, `SELECT id FROM pii_placeholders WHERE owner=? AND chat=? AND fingerprint=?`, rec.Scope.OwnerID, rec.Scope.ChatID, rec.Fingerprint).Scan(&id)
	return id, err
}

func (v placeholderVault) Get(ctx context.Context, id string) (masking.Record, error) {
	rec := masking.Record{ID: id}
	var kind string
	err := v.db.QueryRowContext(ctx, `SELECT owner,chat,kind,sealed FROM pii_placeholders WHERE id=?`, id).Scan(&rec.Scope.OwnerID, &rec.Scope.ChatID, &kind, &rec.Sealed)
	if errors.Is(err, sql.ErrNoRows) {
		return masking.Record{}, masking.ErrUnknownHandle
	}
	rec.Kind = masking.PIIKind(kind)
	return rec, err
}

// Masker returns the placeholder service backed by this store's key and database.
func (s *Store) Masker() masking.Masker { return s.masker }

// maskUserMessages replaces sensitive values in the user turns of a chat about to be saved.
func (s *Store) maskUserMessages(ctx context.Context, ownerID, chatID string, messages []ChatMessage) ([]ChatMessage, error) {
	out := make([]ChatMessage, len(messages))
	for i, m := range messages {
		out[i] = m
		if m.Role == "user" {
			masked, err := s.masker.Mask(ctx, masking.Scope{OwnerID: ownerID, ChatID: chatID}, m.Content)
			if err != nil {
				return nil, err
			}
			out[i].Content = masked
		}
	}
	return out, nil
}
