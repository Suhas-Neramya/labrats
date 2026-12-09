package connectors

import "context"

// Vault is how server-side connector code turns a vault handle into the saved
// username and password. A tool takes the handle (an opaque "vault:..." string)
// as its argument; the password never appears in tool arguments or results.
//
// Connector packages cannot import this package (it imports them), so each one
// declares the single method it needs and *storage.Store satisfies it.
//
//   - StoreSecret saves a secret for a service and returns its handle.
//   - Resolve reads it again and again (saved passwords).
//   - Consume reads it once and deletes it (one-time values).
//   - DeleteSecret removes it; later Resolve and Consume return storage.ErrNotFound.
//
// Resolve and Consume take the service the handle was saved for and refuse a
// handle saved for another.
type Vault interface {
	StoreSecret(ctx context.Context, ownerID, serviceID, label, username, password string) (handle string, err error)
	Resolve(ctx context.Context, handle, serviceID string) (username, password string, err error)
	Consume(ctx context.Context, handle, serviceID string) (username, password string, err error)
	DeleteSecret(ctx context.Context, ownerID, handle string) error
}
