package storage

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"gov-ai/backend/internal/jobs"
)

// Jobs are stored with their public fields in body, and the flow's private
// state plus the private result surface encrypted with the vault key.
const jobsMigration = `CREATE TABLE jobs (
	id TEXT PRIMARY KEY, owner TEXT NOT NULL, service_id TEXT NOT NULL, status TEXT NOT NULL,
	body BYTEA NOT NULL, nonce BYTEA NOT NULL, ciphertext BYTEA NOT NULL,
	expires_at BIGINT NOT NULL, updated_at BIGINT NOT NULL
);
CREATE INDEX jobs_expiry ON jobs(expires_at);`

type jobPrivate struct {
	State   []byte            `json:"state,omitempty"`
	Surface []json.RawMessage `json:"surface,omitempty"`
}

func jobAAD(id, serviceID string) []byte { return []byte("govai-job\x00" + id + "\x00" + serviceID) }

func (s *Store) sealJob(r jobs.Record) (body, nonce, ciphertext []byte, err error) {
	public := r.Job
	public.Surface = nil
	if body, err = json.Marshal(struct {
		jobs.Job
		Owner string `json:"owner"`
	}{public, r.OwnerID}); err != nil {
		return nil, nil, nil, err
	}
	plain, err := json.Marshal(jobPrivate{State: r.State, Surface: r.Surface})
	if err != nil {
		return nil, nil, nil, err
	}
	defer clear(plain)
	block, err := aes.NewCipher(s.key)
	if err != nil {
		return nil, nil, nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, nil, nil, err
	}
	nonce = make([]byte, gcm.NonceSize())
	if _, err = rand.Read(nonce); err != nil {
		return nil, nil, nil, err
	}
	return body, nonce, gcm.Seal(nil, nonce, plain, jobAAD(r.ID, r.ServiceID)), nil
}

func (s *Store) CreateJob(ctx context.Context, r jobs.Record) error {
	body, nonce, ciphertext, err := s.sealJob(r)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO jobs(id,owner,service_id,status,body,nonce,ciphertext,expires_at,updated_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
		r.ID, r.OwnerID, r.ServiceID, string(r.Status), body, nonce, ciphertext, r.ExpiresAt.UnixMilli(), r.UpdatedAt.UnixMilli())
	return err
}

func (s *Store) UpdateJob(ctx context.Context, r jobs.Record) error {
	body, nonce, ciphertext, err := s.sealJob(r)
	if err != nil {
		return err
	}
	res, err := s.db.ExecContext(ctx, `UPDATE jobs SET owner=$1,status=$2,body=$3,nonce=$4,ciphertext=$5,expires_at=$6,updated_at=$7 WHERE id=$8 AND service_id=$9`,
		r.OwnerID, string(r.Status), body, nonce, ciphertext, r.ExpiresAt.UnixMilli(), r.UpdatedAt.UnixMilli(), r.ID, r.ServiceID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return jobs.ErrNotFound
	}
	return nil
}

func (s *Store) GetJob(ctx context.Context, id string) (jobs.Record, error) {
	var serviceID string
	var body, nonce, ciphertext []byte
	err := s.db.QueryRowContext(ctx, `SELECT service_id,body,nonce,ciphertext FROM jobs WHERE id=$1`, id).Scan(&serviceID, &body, &nonce, &ciphertext)
	if errors.Is(err, sql.ErrNoRows) {
		return jobs.Record{}, jobs.ErrNotFound
	}
	if err != nil {
		return jobs.Record{}, err
	}
	var public struct {
		jobs.Job
		Owner string `json:"owner"`
	}
	if err := json.Unmarshal(body, &public); err != nil {
		return jobs.Record{}, err
	}
	block, err := aes.NewCipher(s.key)
	if err != nil {
		return jobs.Record{}, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return jobs.Record{}, err
	}
	plain, err := gcm.Open(nil, nonce, ciphertext, jobAAD(id, serviceID))
	if err != nil {
		return jobs.Record{}, errors.New("stored job cannot be decrypted")
	}
	defer clear(plain)
	var private jobPrivate
	if err := json.Unmarshal(plain, &private); err != nil {
		return jobs.Record{}, err
	}
	r := jobs.Record{Job: public.Job, State: private.State}
	r.OwnerID, r.Surface = public.Owner, private.Surface
	return r, nil
}

func (s *Store) DeleteJob(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM jobs WHERE id=$1`, id)
	return err
}

// DeleteJobsBefore removes finished jobs whose time ran out before t.
// Unfinished jobs past their time stay for a day, so the UI can show they expired.
func (s *Store) DeleteJobsBefore(ctx context.Context, t time.Time) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM jobs WHERE (expires_at<$1 AND status IN ('done','failed','expired')) OR expires_at<$2`, t.UnixMilli(), t.Add(-jobs.Keep).UnixMilli())
	return err
}
