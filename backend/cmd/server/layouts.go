package main

import (
	"context"
	"sync"
	"time"

	"gov-ai/backend/internal/a2ui"
	"gov-ai/backend/internal/storage"
)

const layoutTTL = 10 * time.Minute

// layoutStore holds the result layout an agent composed until its owner starts
// a lookup. A layout belongs to the next lookup its owner starts through the
// jobs API, and a newer layout replaces an unused one.
type layoutStore struct {
	mu      sync.Mutex
	pending map[string]pendingLayout
}

type pendingLayout struct {
	layout  *a2ui.Layout
	expires time.Time
}

func newLayoutStore() *layoutStore { return &layoutStore{pending: map[string]pendingLayout{}} }

// Hold keeps layout for owner; a nil layout drops whatever owner had waiting.
func (s *layoutStore) Hold(owner string, layout *a2ui.Layout) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sweep()
	if layout == nil {
		delete(s.pending, owner)
		return
	}
	s.pending[owner] = pendingLayout{layout, time.Now().Add(layoutTTL)}
}

// Take returns and clears the layout waiting for the owner in ctx.
func (s *layoutStore) Take(ctx context.Context) *a2ui.Layout {
	owner := storage.OwnerID(ctx)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sweep()
	wait, ok := s.pending[owner]
	delete(s.pending, owner)
	if !ok || owner == "" {
		return nil
	}
	return wait.layout
}

func (s *layoutStore) sweep() {
	for owner, wait := range s.pending {
		if time.Now().After(wait.expires) {
			delete(s.pending, owner)
		}
	}
}
