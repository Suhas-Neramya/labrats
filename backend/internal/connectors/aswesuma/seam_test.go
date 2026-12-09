package aswesuma_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"gov-ai/backend/internal/connectors"
	"gov-ai/backend/internal/connectors/aswesuma"
	"gov-ai/backend/internal/masking"
	"gov-ai/backend/internal/mcpserver"
)

const realNIC = "199123405678"

type memVault struct {
	mu   sync.Mutex
	recs map[string]masking.Record
}

func (v *memVault) Put(_ context.Context, r masking.Record) (string, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.recs == nil {
		v.recs = map[string]masking.Record{}
	}
	v.recs[r.ID] = r
	return r.ID, nil
}

func (v *memVault) Get(_ context.Context, id string) (masking.Record, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	r, ok := v.recs[id]
	if !ok {
		return masking.Record{}, masking.ErrUnknownHandle
	}
	return r, nil
}

// seam runs the Aswesuma connector behind the real registry, masker and MCP
// server, over the same in-memory transport the chat agent uses.
func seam(t *testing.T, as masking.Scope) (masker *masking.Service, session *mcp.ClientSession, posted *[]string, gets *atomic.Int32) {
	t.Helper()
	form, err := os.ReadFile("testdata/household_search_form.html")
	if err != nil {
		t.Fatal(err)
	}
	found, err := os.ReadFile("testdata/search_found.html")
	if err != nil {
		t.Fatal(err)
	}
	var searches []string
	var mu sync.Mutex
	gets = &atomic.Int32{}
	portal := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			gets.Add(1)
			w.Write(form)
			return
		}
		r.ParseForm()
		mu.Lock()
		searches = append(searches, r.PostForm.Get("search"))
		mu.Unlock()
		w.Write(found)
	}))
	t.Cleanup(portal.Close)

	masker, err = masking.New(&memVault{}, make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}
	reg := connectors.MustNew(aswesuma.NewTestAdapter(aswesuma.NewClient(portal.Client()), portal.URL))
	reg.SetMasker(masker)
	srv := mcpserver.NewFromRegistry(reg)

	ct, st := mcp.NewInMemoryTransports()
	// The chat runner opens a connection per request whose context carries the owner; this does the same.
	serve := t.Context()
	if as.OwnerID != "" {
		serve = masking.WithScope(serve, as)
	}
	go func() { _ = srv.MCP.Run(serve, st) }()
	session, err = mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil).Connect(t.Context(), ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { session.Close() })
	return masker, session, &searches, gets
}

func TestPlaceholderIsUnmaskedBeforeTheHandlerAndNeverComesBack(t *testing.T) {
	masker, session, searches, _ := seam(t, masking.Scope{OwnerID: "owner-1", ChatID: "chat-1"})
	scope := masking.Scope{OwnerID: "owner-1", ChatID: "chat-1"}
	masked, err := masker.Mask(t.Context(), scope, "my NIC is "+realNIC)
	if err != nil || strings.Contains(masked, realNIC) {
		t.Fatalf("masked = %q, err %v", masked, err)
	}
	placeholder := masked[strings.Index(masked, "⟦"):]

	res, err := session.CallTool(masking.WithScope(t.Context(), scope), &mcp.CallToolParams{
		Name: "aswesuma_check_status", Arguments: map[string]any{"lookup_by": "nic", "nic": placeholder},
	})
	if err != nil || res.IsError {
		t.Fatalf("call failed: %v %+v", err, res)
	}
	if len(*searches) != 1 || (*searches)[0] != realNIC {
		t.Fatalf("handler saw %v, want the real NIC", *searches)
	}
	raw, _ := json.Marshal(res)
	for _, leak := range []string{realNIC, "Test Person", "Example Road"} {
		if strings.Contains(string(raw), leak) {
			t.Errorf("agent result leaked %q: %s", leak, raw)
		}
	}
}

func TestOwnerComesFromTheChatScopeSoLookupsAreLimitedPerUser(t *testing.T) {
	masker, session, searches, _ := seam(t, masking.Scope{OwnerID: "owner-1", ChatID: "chat-1"})
	scope := masking.Scope{OwnerID: "owner-1", ChatID: "chat-1"}
	masked, _ := masker.Mask(t.Context(), scope, "NIC "+realNIC)
	placeholder := masked[strings.Index(masked, "⟦"):]
	var refused int
	for i := 0; i < 6; i++ {
		res, err := session.CallTool(t.Context(), &mcp.CallToolParams{
			Name: "aswesuma_check_status", Arguments: map[string]any{"lookup_by": "nic", "nic": placeholder},
		})
		if err != nil || res.IsError {
			refused++
		}
	}
	if len(*searches) != 5 || refused != 1 {
		t.Fatalf("searches=%d refused=%d, want 5 and 1", len(*searches), refused)
	}
}

func TestARawNICWithNoOwnerNeverReachesThePortal(t *testing.T) {
	_, session, _, gets := seam(t, masking.Scope{})
	res, err := session.CallTool(t.Context(), &mcp.CallToolParams{
		Name: "aswesuma_check_status", Arguments: map[string]any{"lookup_by": "nic", "nic": realNIC},
	})
	if err == nil && !res.IsError {
		t.Fatalf("a lookup with no owner succeeded: %+v", res)
	}
	if gets.Load() != 0 {
		t.Fatal("portal was called")
	}
}

func TestRawNICWithAStrayPlaceholderIsRefusedBySchema(t *testing.T) {
	masker, session, searches, gets := seam(t, masking.Scope{})
	masked, _ := masker.Mask(t.Context(), masking.Scope{OwnerID: "owner-1", ChatID: "c"}, "NIC "+realNIC)
	placeholder := masked[strings.Index(masked, "⟦"):]
	res, err := session.CallTool(t.Context(), &mcp.CallToolParams{
		Name: "aswesuma_check_status", Arguments: map[string]any{"lookup_by": "nic", "nic": "199012345678", "note": placeholder},
	})
	if err == nil && !res.IsError {
		t.Fatalf("raw NIC with a stray placeholder was accepted: %+v", res)
	}
	if len(*searches) != 0 || gets.Load() != 0 {
		t.Fatal("portal was called")
	}
}

func TestPlaceholdersFromTwoOwnersAreRefused(t *testing.T) {
	masker, session, searches, _ := seam(t, masking.Scope{OwnerID: "owner-1", ChatID: "c"})
	a, _ := masker.Mask(t.Context(), masking.Scope{OwnerID: "owner-1", ChatID: "c"}, "NIC "+realNIC)
	b, _ := masker.Mask(t.Context(), masking.Scope{OwnerID: "owner-2", ChatID: "c"}, "NIC "+realNIC)
	res, err := session.CallTool(t.Context(), &mcp.CallToolParams{
		Name: "aswesuma_check_status", Arguments: map[string]any{"lookup_by": "nic", "nic": a[strings.Index(a, "⟦"):], "household_reference": b[strings.Index(b, "⟦"):]},
	})
	if err == nil && !res.IsError || len(*searches) != 0 {
		t.Fatalf("mixed owners accepted: %+v", res)
	}
}

func TestAPlaceholderOfAnotherOwnerThanTheChatScopeIsRefused(t *testing.T) {
	masker, session, searches, _ := seam(t, masking.Scope{OwnerID: "owner-2", ChatID: "c"})
	masked, _ := masker.Mask(t.Context(), masking.Scope{OwnerID: "owner-1", ChatID: "c"}, "NIC "+realNIC)
	res, err := session.CallTool(t.Context(), &mcp.CallToolParams{
		Name: "aswesuma_check_status", Arguments: map[string]any{"lookup_by": "nic", "nic": masked[strings.Index(masked, "⟦"):]},
	})
	if err == nil && !res.IsError || len(*searches) != 0 {
		t.Fatalf("another owner's placeholder was accepted: %+v", res)
	}
}
