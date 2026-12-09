package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"mime"
	"path/filepath"
	"strings"
	"time"
)

const documentsMigration = `CREATE TABLE documents (
	owner TEXT NOT NULL, id TEXT NOT NULL, name TEXT NOT NULL, mime TEXT NOT NULL,
	size BIGINT NOT NULL, text TEXT NOT NULL, created_at BIGINT NOT NULL,
	PRIMARY KEY(owner,id)
);`

func blobKey(ownerID, id string) string { return ownerID + "/" + id }

func (s *Store) CreateDocument(ctx context.Context, ownerID, name, mimeType, text string, data []byte) (Document, error) {
	if ownerID == "" {
		return Document{}, ErrNoOwner
	}
	if len(data) > maxDocumentBytes {
		return Document{}, ErrTooLarge
	}
	name = strings.TrimSpace(filepath.Base(cleanText(name)))
	text = cleanText(text)
	if name == "" || name == "." || len(name) > 255 || len(text) > 2*maxDocumentBytes {
		return Document{}, ErrInvalid
	}
	media, _, e := mime.ParseMediaType(mimeType)
	if e != nil || media == "" {
		return Document{}, ErrInvalid
	}
	id := randomID()
	if id == "" {
		return Document{}, errors.New("random source unavailable")
	}
	d := Document{ID: id, Name: name, MIME: media, Size: int64(len(data)), Text: text, CreatedAt: time.Now().UnixMilli()}
	key := blobKey(ownerID, id)
	if e = s.blobs.Put(ctx, key, data); e != nil {
		return Document{}, e
	}
	_, e = s.db.ExecContext(ctx, `INSERT INTO documents(owner,id,name,mime,size,text,created_at) VALUES($1,$2,$3,$4,$5,$6,$7)`, ownerID, d.ID, d.Name, d.MIME, d.Size, d.Text, d.CreatedAt)
	if e != nil {
		s.blobs.Delete(context.WithoutCancel(ctx), key)
		return Document{}, e
	}
	return d, nil
}

func (s *Store) GetDocument(ctx context.Context, ownerID, id string) (Document, []byte, error) {
	if ownerID == "" {
		return Document{}, nil, ErrNoOwner
	}
	var d Document
	e := s.db.QueryRowContext(ctx, `SELECT id,name,mime,size,text,created_at FROM documents WHERE owner=$1 AND id=$2`, ownerID, id).Scan(&d.ID, &d.Name, &d.MIME, &d.Size, &d.Text, &d.CreatedAt)
	if errors.Is(e, sql.ErrNoRows) {
		return Document{}, nil, ErrNotFound
	}
	if e != nil {
		return Document{}, nil, e
	}
	data, e := s.blobs.Get(ctx, blobKey(ownerID, d.ID))
	if errors.Is(e, ErrBlobNotFound) {
		return Document{}, nil, ErrNotFound
	}
	if e != nil {
		return Document{}, nil, e
	}
	if int64(len(data)) != d.Size {
		return Document{}, nil, fmt.Errorf("document blob size mismatch")
	}
	return d, data, nil
}

func (s *Store) ListDocuments(ctx context.Context, ownerID string) ([]Document, error) {
	if ownerID == "" {
		return nil, ErrNoOwner
	}
	rows, e := s.db.QueryContext(ctx, `SELECT id,name,mime,size,text,created_at FROM documents WHERE owner=$1 ORDER BY created_at DESC`, ownerID)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []Document{}
	for rows.Next() {
		var d Document
		if e = rows.Scan(&d.ID, &d.Name, &d.MIME, &d.Size, &d.Text, &d.CreatedAt); e != nil {
			return nil, e
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (s *Store) DeleteDocument(ctx context.Context, ownerID, id string) error {
	if ownerID == "" {
		return ErrNoOwner
	}
	res, e := s.db.ExecContext(ctx, `DELETE FROM documents WHERE owner=$1 AND id=$2`, ownerID, id)
	if e != nil {
		return e
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	// The row is the source of truth: a blob that cannot be deleted is an orphan, not a failed delete.
	s.blobs.Delete(context.WithoutCancel(ctx), blobKey(ownerID, id))
	return nil
}

// cleanText drops what Postgres TEXT rejects: NUL bytes and invalid UTF-8.
func cleanText(s string) string {
	return strings.ToValidUTF8(strings.ReplaceAll(s, "\x00", ""), "")
}
