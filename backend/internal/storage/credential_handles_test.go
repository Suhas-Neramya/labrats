package storage

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

func TestSecretHandleResolveConsumeDelete(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()

	handle, err := s.StoreSecret(ctx, "owner-a", "ird", "My IRD login", "user-1", "pass-1")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(handle, "vault:") || strings.Contains(handle, "pass-1") || strings.Contains(handle, "user-1") {
		t.Fatalf("handle %q", handle)
	}

	for range 2 {
		u, p, err := s.Resolve(ctx, handle, "ird")
		if err != nil || u != "user-1" || p != "pass-1" {
			t.Fatalf("resolve = %q %q %v", u, p, err)
		}
	}
	if _, _, err = s.Resolve(ctx, handle, "police"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("wrong service: %v", err)
	}
	for _, bad := range []string{"", "vault:", "user-1", "vault:nope", "vault:" + strings.Repeat("0", 32)} {
		if _, _, err = s.Resolve(ctx, bad, "ird"); !errors.Is(err, ErrNotFound) {
			t.Fatalf("handle %q: %v", bad, err)
		}
	}

	if err = s.DeleteSecret(ctx, "owner-b", handle); !errors.Is(err, ErrNotFound) {
		t.Fatalf("cross-owner delete: %v", err)
	}
	if err = s.DeleteSecret(ctx, "owner-a", handle); err != nil {
		t.Fatal(err)
	}
	if _, _, err = s.Resolve(ctx, handle, "ird"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("resolve after delete: %v", err)
	}
}

func TestSecretHandleConsumeIsSingleUse(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()
	handle, err := s.StoreSecret(ctx, "owner-a", "ird", "", "u", "p")
	if err != nil {
		t.Fatal(err)
	}
	if u, p, err := s.Consume(ctx, handle, "ird"); err != nil || u != "u" || p != "p" {
		t.Fatalf("consume = %q %q %v", u, p, err)
	}
	if _, _, err = s.Consume(ctx, handle, "ird"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("second consume: %v", err)
	}
	if _, _, err = s.Resolve(ctx, handle, "ird"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("resolve after consume: %v", err)
	}
}

func TestConcurrentConsumeYieldsOnce(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()
	handle, err := s.StoreSecret(ctx, "owner-a", "ird", "", "u", "p")
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	var wins atomic.Int32
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, _, err := s.Consume(ctx, handle, "ird"); err == nil {
				wins.Add(1)
			}
		}()
	}
	wg.Wait()
	if wins.Load() != 1 {
		t.Fatalf("%d consumers got the secret", wins.Load())
	}
}

func TestStoreSecretValidates(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()
	if _, err := s.StoreSecret(ctx, "", "ird", "", "u", "p"); !errors.Is(err, ErrNoOwner) {
		t.Fatalf("no owner: %v", err)
	}
	if _, err := s.StoreSecret(ctx, "o", "unknown", "", "u", "p"); err == nil {
		t.Fatal("unknown service accepted")
	}
	if _, err := s.StoreSecret(ctx, "o", "ird", "", "", "p"); err == nil {
		t.Fatal("empty username accepted")
	}
}

func TestCreatedCredentialHasUsableHandle(t *testing.T) {
	s := openTestStore(t)
	c, err := s.createCredential("owner-a", credentialInput{ServiceID: "exams", Label: "x", Username: "u", Password: "p"})
	if err != nil {
		t.Fatal(err)
	}
	if c.Handle != "vault:"+c.ID {
		t.Fatalf("handle %q", c.Handle)
	}
	if _, p, err := s.Resolve(context.Background(), c.Handle, "exams"); err != nil || p != "p" {
		t.Fatalf("resolve = %q %v", p, err)
	}
}
