package storage

import (
	"context"
	"errors"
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
