package a2ui

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"regexp"
	"strings"
	"sync"
	"time"

	"gov-ai/backend/internal/masking"
)

// Binding says what a handle may be used for: one owner, one tool, one field.
type Binding struct{ OwnerID, Tool, Field string }

// ProtectedStore keeps protected values behind handles.
type ProtectedStore interface {
	// StoreSensitive puts a value such as an NIC or index number in the placeholder store.
	StoreSensitive(ctx context.Context, b Binding, text string) (handle string, err error)
	// StoreSecret keeps a password or token where the model never reads it.
	StoreSecret(ctx context.Context, b Binding, text string) (handle string, err error)
	// Resolve returns the value only to the binding it was stored for.
	Resolve(ctx context.Context, b Binding, handle string) (string, error)
	// Consume ends single-use handles after the form that used them was accepted.
	Consume(ctx context.Context, handles ...string)
}

var (
	// ErrUnrecognised means the masking layer does not know the value as sensitive.
	ErrUnrecognised = errors.New("a2ui: value is not a recognised sensitive value")
	// ErrHandleNotValid covers an unknown, expired, used or mismatched handle.
	ErrHandleNotValid = errors.New("a2ui: handle is not valid here")
)

const (
	protectedTTL         = 30 * time.Minute
	protectedMaxKeep     = 2000
	protectedMaxPerOwner = 50
	protectedChat        = "form"
)

var placeholderOnly = regexp.MustCompile(`^⟦pii:[a-z_]+:[0-9a-f]{32}⟧$`)

type grant struct {
	binding Binding
	secret  string
	expires time.Time
}

// maskedProtected keeps sensitive values in the placeholder store and secrets in
// process memory, since the vault has no API for them yet. Masking knows owner
// and chat but not tool or field, so the adapter records the binding each handle
// was issued for and refuses any other use.
type maskedProtected struct {
	masker masking.Masker
	mu     sync.Mutex
	grants map[string]grant
}

// NewMaskedProtected returns a ProtectedStore over the real masking layer.
func NewMaskedProtected(masker masking.Masker) ProtectedStore {
	return &maskedProtected{masker: masker, grants: map[string]grant{}}
}

func (m *maskedProtected) StoreSensitive(ctx context.Context, b Binding, text string) (string, error) {
	if err := checkBinding(b); err != nil {
		return "", err
	}
	// One chat per binding: the placeholder store gives equal values in one chat the same handle, and two fields must not share one.
	scope := masking.Scope{OwnerID: b.OwnerID, ChatID: protectedChat + ":" + b.Tool + ":" + b.Field}
	// A bare exam index has no sensitive shape, so the second attempt gives the detector its context word.
	for _, form := range []struct{ prefix string }{{""}, {"index number: "}} {
		masked, err := m.masker.Mask(ctx, scope, form.prefix+text)
		if err != nil {
			return "", err
		}
		handle := strings.TrimPrefix(masked, form.prefix)
		if placeholderOnly.MatchString(handle) {
			return handle, m.grant(handle, grant{binding: b})
		}
	}
	return "", ErrUnrecognised
}

func (m *maskedProtected) StoreSecret(_ context.Context, b Binding, text string) (string, error) {
	if err := checkBinding(b); err != nil {
		return "", err
	}
	var id [16]byte
	if _, err := rand.Read(id[:]); err != nil {
		return "", err
	}
	handle := "⟦vault:" + hex.EncodeToString(id[:]) + "⟧"
	return handle, m.grant(handle, grant{binding: b, secret: text})
}

func checkBinding(b Binding) error {
	if b.OwnerID == "" || b.Tool == "" || b.Field == "" {
		return errors.New("a2ui: owner, tool and field required")
	}
	return nil
}

// grant records a handle for its binding; a newer handle replaces the binding's earlier one.
func (m *maskedProtected) grant(handle string, g grant) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now()
	owned := 0
	for key, entry := range m.grants {
		if now.After(entry.expires) || (entry.binding == g.binding && key != handle) {
			delete(m.grants, key)
		} else if entry.binding.OwnerID == g.binding.OwnerID {
			owned++
		}
	}
	if len(m.grants) >= protectedMaxKeep || owned >= protectedMaxPerOwner {
		return errors.New("a2ui: protected store is full")
	}
	g.expires = now.Add(protectedTTL)
	m.grants[handle] = g
	return nil
}

func (m *maskedProtected) Resolve(ctx context.Context, b Binding, handle string) (string, error) {
	m.mu.Lock()
	g, ok := m.grants[handle]
	m.mu.Unlock()
	if !ok || time.Now().After(g.expires) || g.binding != b {
		return "", ErrHandleNotValid
	}
	if g.secret != "" {
		return g.secret, nil
	}
	value, err := m.masker.Unmask(ctx, handle)
	if err != nil || value.OwnerID != b.OwnerID {
		return "", ErrHandleNotValid
	}
	return value.Text, nil
}

// Consume ends secrets. A sensitive handle is only a placeholder for a value the
// owner already typed into this chat, so it stays valid until it expires.
func (m *maskedProtected) Consume(_ context.Context, handles ...string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, handle := range handles {
		if m.grants[handle].secret != "" {
			delete(m.grants, handle)
		}
	}
}
