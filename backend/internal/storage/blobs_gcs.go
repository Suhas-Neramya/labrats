package storage

import (
	"context"
	"errors"
	"fmt"
	"io"

	gcs "cloud.google.com/go/storage"
)

// GCSBlobs keeps blobs as objects in a Cloud Storage bucket. Credentials come from the
// environment (the Cloud Run service account); STORAGE_EMULATOR_HOST points it at a
// local fake server in tests. Reads use the JSON API, which the fake server supports.
type GCSBlobs struct {
	client *gcs.Client
	bucket *gcs.BucketHandle
}

func NewGCSBlobs(ctx context.Context, bucket string) (*GCSBlobs, error) {
	if bucket == "" {
		return nil, fmt.Errorf("bucket name is required")
	}
	client, err := gcs.NewClient(ctx, gcs.WithJSONReads())
	if err != nil {
		return nil, err
	}
	return &GCSBlobs{client: client, bucket: client.Bucket(bucket)}, nil
}

func (b *GCSBlobs) Close() error { return b.client.Close() }

func (b *GCSBlobs) Put(ctx context.Context, key string, data []byte) error {
	if !blobKeyRE.MatchString(key) {
		return fmt.Errorf("invalid blob key")
	}
	w := b.bucket.Object(key).NewWriter(ctx)
	if _, err := w.Write(data); err != nil {
		w.Close()
		return err
	}
	return w.Close()
}

func (b *GCSBlobs) Get(ctx context.Context, key string) ([]byte, error) {
	if !blobKeyRE.MatchString(key) {
		return nil, fmt.Errorf("invalid blob key")
	}
	r, err := b.bucket.Object(key).NewReader(ctx)
	if errors.Is(err, gcs.ErrObjectNotExist) {
		return nil, ErrBlobNotFound
	}
	if err != nil {
		return nil, err
	}
	defer r.Close()
	if r.Attrs.Size > maxDocumentBytes {
		return nil, ErrTooLarge
	}
	return io.ReadAll(r)
}

func (b *GCSBlobs) Delete(ctx context.Context, key string) error {
	if !blobKeyRE.MatchString(key) {
		return fmt.Errorf("invalid blob key")
	}
	if err := b.bucket.Object(key).Delete(ctx); err != nil && !errors.Is(err, gcs.ErrObjectNotExist) {
		return err
	}
	return nil
}
