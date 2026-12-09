package jobs

import (
	"context"
	"slices"
	"sync"
	"time"
)

// MemoryStore keeps jobs in process memory. It is for tests and for running
// GOVAIMCP without the application database; jobs do not survive a restart.
type MemoryStore struct {
	mu   sync.Mutex
	jobs map[string]Record
}

func NewMemoryStore() *MemoryStore { return &MemoryStore{jobs: map[string]Record{}} }

func clone(r Record) Record {
	r.State = slices.Clone(r.State)
	r.Progress = slices.Clone(r.Progress)
	r.Surface = slices.Clone(r.Surface)
	if r.Pending != nil {
		p := *r.Pending
		r.Pending = &p
	}
	return r
}

func (s *MemoryStore) CreateJob(_ context.Context, r Record) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.jobs[r.ID] = clone(r)
	return nil
}

func (s *MemoryStore) GetJob(_ context.Context, id string) (Record, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.jobs[id]
	if !ok {
		return Record{}, ErrNotFound
	}
	return clone(r), nil
}

func (s *MemoryStore) UpdateJob(_ context.Context, r Record) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.jobs[r.ID]; !ok {
		return ErrNotFound
	}
	s.jobs[r.ID] = clone(r)
	return nil
}

func (s *MemoryStore) DeleteJob(_ context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.jobs, id)
	return nil
}

func (s *MemoryStore) DeleteJobsBefore(_ context.Context, t time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, r := range s.jobs {
		if r.ExpiresAt.Before(t) && r.Status.Finished() || r.ExpiresAt.Before(t.Add(-Keep)) {
			delete(s.jobs, id)
		}
	}
	return nil
}
