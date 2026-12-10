// Package masking replaces sensitive values with random placeholders before
// text reaches the model, and gives trusted server code the way back.
package masking

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"regexp"
	"strings"
)

type Scope struct{ OwnerID, ChatID string }

type Value struct {
	Kind            PIIKind
	Text            string
	OwnerID, ChatID string
}

type Masker interface {
	Mask(ctx context.Context, scope Scope, text string) (masked string, err error)
	Unmask(ctx context.Context, handle string) (Value, error)
	UnmaskArgs(ctx context.Context, args map[string]any) (map[string]any, error)
}

var ErrUnknownHandle = errors.New("unknown placeholder")

// Record is one stored mapping. Sealed is nonce followed by AES-GCM ciphertext.
type Record struct {
	ID          string
	Scope       Scope
	Kind        PIIKind
	Fingerprint []byte
	Sealed      []byte
}

// Vault persists mappings; the storage package implements it.
type Vault interface {
	// Put stores rec unless its scope already holds the fingerprint, and returns the id that wins.
	Put(ctx context.Context, rec Record) (id string, err error)
	Get(ctx context.Context, id string) (Record, error)
}

type Service struct {
	vault Vault
	gcm   cipher.AEAD
	fpKey []byte
}

var _ Masker = (*Service)(nil)

// New derives separate sealing and fingerprint keys from the root key.
func New(vault Vault, rootKey []byte) (*Service, error) {
	if vault == nil || len(rootKey) < 16 {
		return nil, errors.New("masking needs a vault and a root key")
	}
	block, err := aes.NewCipher(derive(rootKey, "pii-seal"))
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &Service{vault: vault, gcm: gcm, fpKey: derive(rootKey, "pii-fingerprint")}, nil
}

func derive(key []byte, label string) []byte {
	h := hmac.New(sha256.New, key)
	h.Write([]byte("govai/" + label))
	return h.Sum(nil)
}

var placeholderRE = regexp.MustCompile(`⟦pii:([a-z_]+):([0-9a-f]{32})⟧`)

func format(kind PIIKind, id string) string { return "⟦pii:" + string(kind) + ":" + id + "⟧" }

// Mask replaces every sensitive value in text. Any error means nothing may be sent on.
func (s *Service) Mask(ctx context.Context, scope Scope, text string) (string, error) {
	if scope.OwnerID == "" || scope.ChatID == "" {
		return "", errors.New("masking needs an owner and a chat")
	}
	return s.maskMatches(ctx, scope, text, Detect(text))
}

// maskMatches replaces each match (sorted, non-overlapping byte ranges of text) with a placeholder.
func (s *Service) maskMatches(ctx context.Context, scope Scope, text string, matches []Match) (string, error) {
	if len(matches) == 0 {
		return text, nil
	}
	var out strings.Builder
	last := 0
	for _, m := range matches {
		id, err := s.placeholder(ctx, scope, m, text[m.Start:m.End])
		if err != nil {
			return "", err
		}
		out.WriteString(text[last:m.Start])
		out.WriteString(format(m.Kind, id))
		last = m.End
	}
	out.WriteString(text[last:])
	return out.String(), nil
}

func (s *Service) placeholder(ctx context.Context, scope Scope, m Match, raw string) (string, error) {
	mac := hmac.New(sha256.New, s.fpKey)
	mac.Write([]byte(scope.OwnerID + "\x00" + scope.ChatID + "\x00" + string(m.Kind) + "\x00" + m.Key))
	idBytes := make([]byte, 16)
	if _, err := rand.Read(idBytes); err != nil {
		return "", err
	}
	id := hex.EncodeToString(idBytes)
	nonce := make([]byte, s.gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	sealed := s.gcm.Seal(nonce, nonce, []byte(raw), aad(scope, id, m.Kind))
	return s.vault.Put(ctx, Record{ID: id, Scope: scope, Kind: m.Kind, Fingerprint: mac.Sum(nil), Sealed: sealed})
}

func aad(scope Scope, id string, kind PIIKind) []byte {
	return []byte(scope.OwnerID + "\x00" + scope.ChatID + "\x00" + id + "\x00" + string(kind))
}

// Unmask resolves a placeholder. The id is an unguessable capability.
func (s *Service) Unmask(ctx context.Context, handle string) (Value, error) {
	sub := placeholderRE.FindStringSubmatch(handle)
	if sub == nil || sub[0] != handle {
		return Value{}, ErrUnknownHandle
	}
	rec, err := s.vault.Get(ctx, sub[2])
	if err != nil {
		return Value{}, err
	}
	if string(rec.Kind) != sub[1] || len(rec.Sealed) < s.gcm.NonceSize() {
		return Value{}, ErrUnknownHandle
	}
	n := s.gcm.NonceSize()
	plain, err := s.gcm.Open(nil, rec.Sealed[:n], rec.Sealed[n:], aad(rec.Scope, rec.ID, rec.Kind))
	if err != nil {
		return Value{}, errors.New("placeholder authentication failed")
	}
	return Value{Kind: rec.Kind, Text: string(plain), OwnerID: rec.Scope.OwnerID, ChatID: rec.Scope.ChatID}, nil
}

// UnmaskArgs returns a copy of args with every placeholder in any string replaced by its value.
func (s *Service) UnmaskArgs(ctx context.Context, args map[string]any) (map[string]any, error) {
	out, err := s.unmaskAny(ctx, args)
	if err != nil {
		return nil, err
	}
	m, _ := out.(map[string]any)
	return m, nil
}

func (s *Service) unmaskAny(ctx context.Context, v any) (any, error) {
	switch x := v.(type) {
	case string:
		var firstErr error
		res := placeholderRE.ReplaceAllStringFunc(x, func(h string) string {
			val, err := s.Unmask(ctx, h)
			if err != nil {
				firstErr = err
				return h
			}
			return val.Text
		})
		return res, firstErr
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, child := range x {
			c, err := s.unmaskAny(ctx, child)
			if err != nil {
				return nil, err
			}
			out[k] = c
		}
		return out, nil
	case []any:
		out := make([]any, len(x))
		for i, child := range x {
			c, err := s.unmaskAny(ctx, child)
			if err != nil {
				return nil, err
			}
			out[i] = c
		}
		return out, nil
	}
	return v, nil
}

type scopeKey struct{}

// WithScope carries the owner and chat to code that masks on their behalf.
func WithScope(ctx context.Context, scope Scope) context.Context {
	return context.WithValue(ctx, scopeKey{}, scope)
}

func ScopeFrom(ctx context.Context) (Scope, bool) {
	s, ok := ctx.Value(scopeKey{}).(Scope)
	return s, ok
}
