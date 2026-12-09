package aswesuma

import (
	"context"
	"errors"
	"sync"
	"time"
)

var (
	// ErrRateLimited: this owner has used up their lookups for the minute.
	ErrRateLimited = errors.New("too many Aswesuma lookups; try again in a minute")
	// ErrNoOwner: refusing to look anything up for an unknown caller.
	ErrNoOwner = errors.New("lookup needs a known owner")
)

// limiter allows `max` lookups per `window` for each owner (fixed window).
// In memory and per replica; move to Postgres with T07.
type limiter struct {
	mu      sync.Mutex
	max     int
	window  time.Duration
	now     func() time.Time
	windows map[string]*window
}

type window struct {
	count   int
	resetAt time.Time
}

func newLimiter(max int, d time.Duration) *limiter {
	return &limiter{max: max, window: d, now: time.Now, windows: map[string]*window{}}
}

func (l *limiter) allow(owner string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	for k, w := range l.windows {
		if !now.Before(w.resetAt) {
			delete(l.windows, k)
		}
	}
	w := l.windows[owner]
	if w == nil {
		w = &window{resetAt: now.Add(l.window)}
		l.windows[owner] = w
	}
	if w.count >= l.max {
		return false
	}
	w.count++
	return true
}

type ownerCtxKey struct{}

// WithOwner tags ctx with the owner ID that lookups are limited by. Contract 1
// carries no owner yet, so whatever calls the tool must set it; without one the
// tool refuses.
func WithOwner(ctx context.Context, ownerID string) context.Context {
	return context.WithValue(ctx, ownerCtxKey{}, ownerID)
}

func ownerFrom(ctx context.Context) string {
	owner, _ := ctx.Value(ownerCtxKey{}).(string)
	return owner
}
