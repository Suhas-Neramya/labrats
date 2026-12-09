package storage

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
)

func TestLocalBlobsRoundTripAndRejectUnsafeKeys(t *testing.T) {
	b, err := NewLocalBlobs(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err = b.Put(ctx, "owner-a/doc1", []byte("one")); err != nil {
		t.Fatal(err)
	}
	if err = b.Put(ctx, "owner-a/doc1", []byte("two")); err != nil {
		t.Fatal(err)
	}
	if got, err := b.Get(ctx, "owner-a/doc1"); err != nil || string(got) != "two" {
		t.Fatalf("get: %q %v", got, err)
	}
	if err = b.Delete(ctx, "owner-a/doc1"); err != nil {
		t.Fatal(err)
	}
	if err = b.Delete(ctx, "owner-a/doc1"); err != nil {
		t.Fatalf("deleting a missing blob must succeed: %v", err)
	}
	if _, err = b.Get(ctx, "owner-a/doc1"); !errors.Is(err, ErrBlobNotFound) {
		t.Fatalf("missing blob: %v", err)
	}
	for _, key := range []string{"", "../x", "a/../b", "/abs", "a//b", "a/b.blob/c d"} {
		if err = b.Put(ctx, key, nil); err == nil {
			t.Fatalf("unsafe key %q accepted", key)
		}
	}
}

// Runs against a fake Cloud Storage server (make test-backend starts one). It is skipped
// without STORAGE_EMULATOR_HOST, and fails when CI is set so the check cannot silently disappear.
func TestGCSBlobsRoundTripAndRejectUnsafeKeys(t *testing.T) {
	endpoint := os.Getenv("STORAGE_EMULATOR_HOST")
	if endpoint == "" {
		if os.Getenv("CI") != "" {
			t.Fatal("STORAGE_EMULATOR_HOST is required in CI")
		}
		t.Skip("STORAGE_EMULATOR_HOST not set; run make test-backend")
	}
	ctx := context.Background()
	b, err := NewGCSBlobs(ctx, "govai-test")
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	if err = b.client.Bucket("govai-test").Create(ctx, "test", nil); err != nil && !strings.Contains(err.Error(), "409") {
		t.Fatal(err)
	}
	if err = b.Put(ctx, "owner-a/doc1", []byte("one")); err != nil {
		t.Fatal(err)
	}
	if err = b.Put(ctx, "owner-a/doc1", []byte("two")); err != nil {
		t.Fatal(err)
	}
	if got, err := b.Get(ctx, "owner-a/doc1"); err != nil || string(got) != "two" {
		t.Fatalf("get: %q %v", got, err)
	}
	if err = b.Delete(ctx, "owner-a/doc1"); err != nil {
		t.Fatal(err)
	}
	if err = b.Delete(ctx, "owner-a/doc1"); err != nil {
		t.Fatalf("deleting a missing blob must succeed: %v", err)
	}
	if _, err = b.Get(ctx, "owner-a/doc1"); !errors.Is(err, ErrBlobNotFound) {
		t.Fatalf("missing blob: %v", err)
	}
	for _, key := range []string{"", "../x", "a/../b", "/abs", "a//b"} {
		if err = b.Put(ctx, key, nil); err == nil {
			t.Fatalf("unsafe key %q accepted", key)
		}
	}
}
