package ebmd

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"sync"
	"time"
)

// Send PIN makes the portal text any number we type, so each request is limited
// per owner and per phone over a sliding hour, with a minimum gap between sends.
// yagni: in memory and keys are never evicted; persist or sweep when jobs go multi-replica.
const (
	maxPINsPerOwner = 5
	maxPINsPerPhone = 3
	pinWindow       = time.Hour
	minPINGap       = 60 * time.Second
)

var ErrPINRateLimited = errors.New("too many PIN requests; wait before trying again")

type PINLimiter struct {
	mu    sync.Mutex
	now   func() time.Time
	owner map[string][]time.Time
	phone map[string][]time.Time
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
	if len(o) >= maxPINsPerOwner || len(p) >= maxPINsPerPhone ||
		(len(o) > 0 && t.Sub(o[len(o)-1]) < minPINGap) {
		l.owner[owner], l.phone[pk] = o, p
		return ErrPINRateLimited
	}
	l.owner[owner], l.phone[pk] = append(o, t), append(p, t)
	return nil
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
