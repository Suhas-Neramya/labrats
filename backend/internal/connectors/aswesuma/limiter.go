package aswesuma

import (
	"context"
	"errors"
	"sync"
	"time"
)

// ErrRateLimited: this owner has used up their lookups for the minute.
var ErrRateLimited = errors.New("too many Aswesuma lookups; try again in a minute")

type ownerCtxKey struct{}

// WithOwner tags ctx with the owner id for rate limiting. Stand-in: the real
// dispatcher (T02) should supply the owner; drop this helper then.
func WithOwner(ctx context.Context, ownerID string) context.Context {
	return context.WithValue(ctx, ownerCtxKey{}, ownerID)
}

// limiter allows `max` lookups per `window` for each owner. In memory and per
// replica: move it to Postgres with T07. A missing owner shares one bucket.
type limiter struct {
	mu     sync.Mutex
	max    int
	window time.Duration
	now    func() time.Time
	hits   map[string][]time.Time
}

func newLimiter(max int, window time.Duration) *limiter {
	return &limiter{max: max, window: window, now: time.Now, hits: map[string][]time.Time{}}
}

func (l *limiter) allow(ctx context.Context) bool {
	owner, _ := ctx.Value(ownerCtxKey{}).(string)
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	for k, ts := range l.hits { // drop idle owners so the map stays bounded
		if now.Sub(ts[len(ts)-1]) >= l.window {
			delete(l.hits, k)
		}
	}
	recent := l.hits[owner][:0:0]
	for _, t := range l.hits[owner] {
		if now.Sub(t) < l.window {
			recent = append(recent, t)
		}
	}
	if len(recent) >= l.max {
		l.hits[owner] = recent
		return false
	}
	l.hits[owner] = append(recent, now)
	return true
}
