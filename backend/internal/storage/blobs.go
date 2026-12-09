package storage

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
)

// ErrBlobNotFound is returned by a BlobStore when the key does not exist.
var ErrBlobNotFound = errors.New("blob not found")

// BlobStore keeps document files. Keys look like "<owner>/<id>". Cloud Storage
// implements it in production; LocalBlobs does in development and tests.
type BlobStore interface {
	Put(ctx context.Context, key string, data []byte) error
	Get(ctx context.Context, key string) ([]byte, error)
	Delete(ctx context.Context, key string) error
}

var blobKeyRE = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,80}(/[a-zA-Z0-9_-]{1,80})*$`)

// LocalBlobs stores blobs as files under a directory.
type LocalBlobs struct{ root string }

func NewLocalBlobs(dir string) (*LocalBlobs, error) {
	root, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	if err = os.MkdirAll(root, 0700); err != nil {
		return nil, err
	}
	return &LocalBlobs{root: root}, nil
}

func (b *LocalBlobs) path(key string) (string, error) {
	if !blobKeyRE.MatchString(key) {
		return "", fmt.Errorf("invalid blob key")
	}
	return filepath.Join(b.root, filepath.FromSlash(key)+".blob"), nil
}

func (b *LocalBlobs) Put(_ context.Context, key string, data []byte) error {
	path, err := b.path(key)
	if err != nil {
		return err
	}
	if err = os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	temp, err := os.CreateTemp(filepath.Dir(path), ".upload-*")
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name())
	if _, err = temp.Write(data); err == nil {
		err = temp.Sync()
	}
	if closeErr := temp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(temp.Name(), path)
}

func (b *LocalBlobs) Get(_ context.Context, key string) ([]byte, error) {
	path, err := b.path(key)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, ErrBlobNotFound
	}
	return data, err
}

func (b *LocalBlobs) Delete(_ context.Context, key string) error {
	path, err := b.path(key)
	if err != nil {
		return err
	}
	if err = os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}
