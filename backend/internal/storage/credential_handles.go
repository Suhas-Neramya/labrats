package storage

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
)

// A vault handle is "vault:" plus the credential's random 128-bit id. Like a
// placeholder it is a capability: the model and the MCP transport carry only the
// handle, and the server resolves it. Resolve and Consume do not take an owner
// because the MCP transport does not carry one; the id is unguessable, the
// connector names the service it needs, and the HTTP routes still check the owner.
const secretHandlePrefix = "vault:"

func handleFor(id string) string { return secretHandlePrefix + id }

func secretID(handle string) (string, bool) {
	id, ok := strings.CutPrefix(handle, secretHandlePrefix)
	return id, ok && len(id) == 32
}

// StoreSecret saves a username and password for a service and returns its handle.
func (s *Store) StoreSecret(ctx context.Context, ownerID, serviceID, label, username, password string) (string, error) {
	if label == "" {
		label = serviceID
	}
	in := credentialInput{ServiceID: serviceID, Label: label, Username: username, Password: password}
	if !in.valid() {
		return "", errors.New("service, username and password are required")
	}
	c, err := s.createCredential(ownerID, in)
	if err != nil {
		return "", err
	}
	return c.Handle, nil
}

// Resolve returns the secret behind a handle without removing it, for saved
// passwords that are used again. A handle for another service, a deleted one and
// a malformed one all report ErrNotFound.
func (s *Store) Resolve(ctx context.Context, handle, serviceID string) (username, password string, err error) {
	return s.openSecret(ctx, handle, serviceID, false)
}

// Consume returns the secret and deletes it in the same transaction, for values
// that must be used once.
func (s *Store) Consume(ctx context.Context, handle, serviceID string) (username, password string, err error) {
	return s.openSecret(ctx, handle, serviceID, true)
}

// DeleteSecret removes a handle's secret. Only its owner can.
func (s *Store) DeleteSecret(ctx context.Context, ownerID, handle string) error {
	id, ok := secretID(handle)
	if !ok {
		return ErrNotFound
	}
	res, err := s.db.ExecContext(ctx, `DELETE FROM credentials WHERE owner=$1 AND id=$2`, ownerID, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) openSecret(ctx context.Context, handle, serviceID string, consume bool) (string, string, error) {
	id, ok := secretID(handle)
	if !ok {
		return "", "", ErrNotFound
	}
	query := `SELECT owner,nonce,ciphertext FROM credentials WHERE id=$1 AND service_id=$2`
	if consume {
		// One statement, so two consumers cannot both get the secret.
		query = `DELETE FROM credentials WHERE id=$1 AND service_id=$2 RETURNING owner,nonce,ciphertext`
	}
	var ownerID string
	var nonce, ciphertext []byte
	err := s.db.QueryRowContext(ctx, query, id, serviceID).Scan(&ownerID, &nonce, &ciphertext)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", ErrNotFound
	}
	if err != nil {
		return "", "", err
	}
	block, err := aes.NewCipher(s.key)
	if err != nil {
		return "", "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", "", err
	}
	plain, err := gcm.Open(nil, nonce, ciphertext, credentialAAD(ownerID, id, serviceID))
	if err != nil {
		return "", "", errors.New("credential authentication failed")
	}
	defer func() {
		for i := range plain {
			plain[i] = 0
		}
	}()
	var values []string
	if json.Unmarshal(plain, &values) != nil || len(values) != 2 {
		return "", "", errors.New("credential payload invalid")
	}
	return values[0], values[1], nil
}
