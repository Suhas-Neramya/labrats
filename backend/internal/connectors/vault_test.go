package connectors_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"gov-ai/backend/internal/connectors"
	"gov-ai/backend/internal/connectors/contract"
	"gov-ai/backend/internal/mcpserver"
	"gov-ai/backend/internal/storage"
	"gov-ai/backend/internal/storage/storagetest"
)

var _ connectors.Vault = (*storage.Store)(nil)

type loginIn struct {
	Credential string `json:"credential" jsonschema:"saved password handle, from the protected credentials list"`
}

type stubConnector struct {
	vault    connectors.Vault
	loggedIn []string
}

func (c *stubConnector) Agency() contract.Agency {
	return contract.Agency{ID: "stub", Name: contract.I18n{En: "Stub"}, HomeURL: "https://example.gov.lk"}
}
func (c *stubConnector) Services() []contract.Service { return nil }
func (c *stubConnector) Tools() []contract.Tool {
	return []contract.Tool{contract.NewTool("stub_login", "Log in with a saved password handle.", func(ctx context.Context, in loginIn) (any, error) {
		user, pass, err := c.vault.Resolve(ctx, in.Credential, "ird")
		if err != nil {
			return nil, errors.New("saved password not found; ask the user to save it again")
		}
		c.loggedIn = append(c.loggedIn, user+":"+pass)
		return map[string]any{"loggedIn": true}, nil
	})}
}

func callLogin(t *testing.T, srv *httptest.Server, handle string) (*mcp.CallToolResult, error) {
	t.Helper()
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	s, err := client.Connect(t.Context(), &mcp.StreamableClientTransport{Endpoint: srv.URL}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	return s.CallTool(t.Context(), &mcp.CallToolParams{Name: "stub_login", Arguments: map[string]any{"credential": handle}})
}

func TestConnectorLogsInWithHandleAndResultHasNoPassword(t *testing.T) {
	store, err := storage.Open(storage.Config{DataDir: t.TempDir(), DatabaseURL: storagetest.DatabaseURL(t)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	handle, err := store.StoreSecret(t.Context(), "owner-a", "ird", "IRD", "tax-user", "s3cret-pass")
	if err != nil {
		t.Fatal(err)
	}
	stub := &stubConnector{vault: store}
	srv := httptest.NewServer(mcpserver.NewFromRegistry(connectors.MustNew(stub)).HTTP)
	defer srv.Close()

	res, err := callLogin(t, srv, handle)
	if err != nil || res.IsError {
		t.Fatalf("login: %v %+v", err, res)
	}
	if len(stub.loggedIn) != 1 || stub.loggedIn[0] != "tax-user:s3cret-pass" {
		t.Fatalf("portal got %v", stub.loggedIn)
	}
	raw, err := json.Marshal(res)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "s3cret-pass") || strings.Contains(string(raw), "tax-user") {
		t.Fatalf("tool result leaks the secret: %s", raw)
	}

	if err = store.DeleteSecret(t.Context(), "owner-a", handle); err != nil {
		t.Fatal(err)
	}
	res, err = callLogin(t, srv, handle)
	if err == nil && !res.IsError {
		t.Fatal("login succeeded after delete")
	}
	if len(stub.loggedIn) != 1 {
		t.Fatalf("portal got a second login: %v", stub.loggedIn)
	}
}
