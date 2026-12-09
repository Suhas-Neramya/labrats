package ebmd

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"sync"
	"time"
)

// Send PIN makes the portal text any number we type, so each request is limited
// per owner, per phone and in total over a sliding hour, with a minimum gap between sends.
// The counters are in memory, so they reset on restart and are per replica.
const (
	maxPINsPerOwner = 5
	maxPINsPerPhone = 3
	maxPINsTotal    = 30 // all owners together: a client that drops its cookie gets a new owner each time
	pinWindow       = time.Hour
	minPINGap       = 60 * time.Second
)

var ErrPINRateLimited = errors.New("too many PIN requests; wait before trying again")

type PINLimiter struct {
	mu    sync.Mutex
	now   func() time.Time
	owner map[string][]time.Time
	phone map[string][]time.Time
	all   []time.Time
}

func NewPINLimiter(now func() time.Time) *PINLimiter {
	if now == nil {
		now = time.Now
	}
	return &PINLimiter{now: now, owner: map[string][]time.Time{}, phone: map[string][]time.Time{}}
}

func (l *PINLimiter) Allow(owner, phone string) error {
	sum := sha256.Sum256([]byte(phone))
	pk := hex.EncodeToString(sum[:])
	l.mu.Lock()
	defer l.mu.Unlock()
	t := l.now()
	o, p := recent(l.owner[owner], t), recent(l.phone[pk], t)
	l.all = recent(l.all, t)
	l.evict(t)
	if len(l.all) >= maxPINsTotal || len(o) >= maxPINsPerOwner || len(p) >= maxPINsPerPhone ||
		(len(o) > 0 && t.Sub(o[len(o)-1]) < minPINGap) {
		l.owner[owner], l.phone[pk] = o, p
		return ErrPINRateLimited
	}
	l.owner[owner], l.phone[pk], l.all = append(o, t), append(p, t), append(l.all, t)
	return nil
}

// Undo forgets the send Allow just recorded, for a request that never reached the portal.
func (l *PINLimiter) Undo(owner, phone string) {
	sum := sha256.Sum256([]byte(phone))
	pk := hex.EncodeToString(sum[:])
	l.mu.Lock()
	defer l.mu.Unlock()
	if n := len(l.owner[owner]); n > 0 {
		l.owner[owner] = l.owner[owner][:n-1]
	}
	if n := len(l.phone[pk]); n > 0 {
		l.phone[pk] = l.phone[pk][:n-1]
	}
	if n := len(l.all); n > 0 {
		l.all = l.all[:n-1]
	}
}

func recent(ts []time.Time, now time.Time) []time.Time {
	out := ts[:0]
	for _, x := range ts {
		if now.Sub(x) < pinWindow {
			out = append(out, x)
		}
	}
	return out
}

// evict drops owners and phones with no send inside the window, so the maps stay small.
func (l *PINLimiter) evict(now time.Time) {
	for k, ts := range l.owner {
		if len(recent(ts, now)) == 0 {
			delete(l.owner, k)
		}
	}
	for k, ts := range l.phone {
		if len(recent(ts, now)) == 0 {
			delete(l.phone, k)
		}
	}
}
