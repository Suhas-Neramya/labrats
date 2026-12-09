package aswesuma

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"gov-ai/backend/internal/connectors"
	"gov-ai/backend/internal/connectors/contract"
)

const (
	testNIC = "199012345678"
	testRef = "HH-1-2-03-04-005-00006"
)

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

type portal struct {
	srv      *httptest.Server
	gets     atomic.Int32
	posts    atomic.Int32
	lastPost url.Values
	lastCook string
}

// newPortal serves the form on GET and `result` on POST (status `status`).
func newPortal(t *testing.T, form []byte, result []byte, status int) (*portal, *Adapter) {
	t.Helper()
	p := &portal{}
	p.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != searchPath {
			http.NotFound(w, r)
			return
		}
		if r.Method == http.MethodGet {
			p.gets.Add(1)
			http.SetCookie(w, &http.Cookie{Name: "iwms_session", Value: "s1", Path: "/"})
			w.Write(form)
			return
		}
		p.posts.Add(1)
		r.ParseForm()
		p.lastPost = r.PostForm
		if c, err := r.Cookie("iwms_session"); err == nil {
			p.lastCook = c.Value
		}
		w.WriteHeader(status)
		w.Write(result)
	}))
	t.Cleanup(p.srv.Close)
	client := NewClient(p.srv.Client())
	client.baseURL = p.srv.URL
	return p, New(client)
}

func tool(a *Adapter, name string) contract.Tool {
	for _, t := range a.Tools() {
		if t.Name == name {
			return t
		}
	}
	panic("no tool " + name)
}

var owner = WithOwner(context.Background(), "owner-1")

func call(a *Adapter, in map[string]any) (contract.Result, error) {
	return tool(a, toolStatus).Handler(owner, in)
}

func TestFoundSendsTokenCookieAndKeepsPrivateFieldsOffTheAgent(t *testing.T) {
	p, a := newPortal(t, fixture(t, "household_search_form.html"), fixture(t, "search_found.html"), 200)
	res, err := call(a, map[string]any{"lookup_by": "household_reference", "household_reference": testRef})
	if err != nil {
		t.Fatal(err)
	}
	if p.lastPost.Get("_token") != "DUMMYTOKEN0000000000000000000000000000000" || p.lastPost.Get("type") != "ref" || p.lastPost.Get("search") != testRef || p.lastCook != "s1" {
		t.Fatalf("bad POST: %v cookie=%q", p.lastPost, p.lastCook)
	}
	want := map[string]any{"found": true, "message": statusFound}
	if !reflect.DeepEqual(res.Data, want) {
		t.Fatalf("data = %+v", res.Data)
	}
	raw, _ := json.Marshal(res.Data)
	for _, leak := range []string{"Test Person", "Example Road", "000111222333", testRef, "Vulnerable", "Eligible", "Payable"} {
		if strings.Contains(string(raw), leak) {
			t.Errorf("leaked %q to the agent", leak)
		}
	}
}

func TestNICLookupUsesNICType(t *testing.T) {
	p, a := newPortal(t, fixture(t, "household_search_form.html"), fixture(t, "search_not_found.html"), 200)
	res, err := call(a, map[string]any{"lookup_by": "nic", "nic": "901234567v"})
	if err != nil || !reflect.DeepEqual(res.Data, map[string]any{"found": false, "message": statusNone}) {
		t.Fatalf("res=%+v err=%v", res, err)
	}
	if p.lastPost.Get("type") != "nic" || p.lastPost.Get("search") != "901234567V" {
		t.Fatalf("bad POST: %v", p.lastPost)
	}
}

func TestInvalidInputIsRejectedBeforeAnyUpstreamCall(t *testing.T) {
	p, a := newPortal(t, fixture(t, "household_search_form.html"), nil, 200)
	cases := map[string]map[string]any{
		"empty":        {},
		"both":         {"lookup_by": "nic", "nic": testNIC, "household_reference": testRef},
		"bad nic":      {"lookup_by": "nic", "nic": "12345"},
		"bad ref":      {"lookup_by": "household_reference", "household_reference": "nope"},
		"mismatch":     {"lookup_by": "nic", "household_reference": testRef},
		"placeholder":  {"lookup_by": "nic", "nic": "⟦pii:nic:0123456789abcdef0123456789abcdef⟧"},
		"unknown type": {"lookup_by": "name", "nic": testNIC},
	}
	for name, in := range cases {
		if _, err := call(a, in); err == nil {
			t.Errorf("%s: want error", name)
		} else if strings.Contains(err.Error(), testNIC) || strings.Contains(err.Error(), testRef) || strings.Contains(err.Error(), "pii:") {
			t.Errorf("%s: error echoes input: %v", name, err)
		}
	}
	if p.gets.Load() != 0 || p.posts.Load() != 0 {
		t.Fatal("upstream was called")
	}
}

func TestUpstreamFailures(t *testing.T) {
	form := fixture(t, "household_search_form.html")
	t.Run("429", func(t *testing.T) {
		_, a := newPortal(t, form, nil, 429)
		if _, err := call(a, map[string]any{"lookup_by": "nic", "nic": testNIC}); err != ErrUnavailable {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("500", func(t *testing.T) {
		_, a := newPortal(t, form, nil, 500)
		if _, err := call(a, map[string]any{"lookup_by": "nic", "nic": testNIC}); err != ErrUnavailable {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("oversized", func(t *testing.T) {
		_, a := newPortal(t, form, []byte(strings.Repeat("a", maxBody+10)), 200)
		if _, err := call(a, map[string]any{"lookup_by": "nic", "nic": testNIC}); err != ErrPageChanged {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("missing token", func(t *testing.T) {
		p, a := newPortal(t, []byte("<html>no form</html>"), nil, 200)
		if _, err := call(a, map[string]any{"lookup_by": "nic", "nic": testNIC}); err != ErrPageChanged {
			t.Fatalf("err = %v", err)
		}
		if p.posts.Load() != 0 {
			t.Fatal("posted without a token")
		}
	})
	t.Run("unrecognised result page", func(t *testing.T) {
		_, a := newPortal(t, form, fixture(t, "search_unknown.html"), 200)
		if _, err := call(a, map[string]any{"lookup_by": "nic", "nic": testNIC}); err != ErrPageChanged {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("off-host redirect denied", func(t *testing.T) {
		other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("followed redirect") }))
		defer other.Close()
		srv := httptest.NewServer(http.RedirectHandler(other.URL, http.StatusFound))
		defer srv.Close()
		c := NewClient(srv.Client())
		c.baseURL = srv.URL
		if _, err := tool(New(c), toolStatus).Handler(owner, map[string]any{"lookup_by": "nic", "nic": testNIC}); err != ErrUnavailable {
			t.Fatalf("err = %v", err)
		}
	})
}

func TestSchemaMarksIdentifiersSensitive(t *testing.T) {
	tool := tool(New(nil), toolStatus)
	for _, name := range []string{"nic", "household_reference"} {
		if tool.InputSchema.Properties[name].Extra["x-govai-protected"] != "sensitive" {
			t.Errorf("%s not marked sensitive", name)
		}
	}
	if tool.Name != "aswesuma_check_status" {
		t.Error(tool.Name)
	}
}

func TestCatalogHonesty(t *testing.T) {
	services := New(nil).Services()
	if len(services) != 1 {
		t.Fatalf("services = %+v", services)
	}
	s := services[0]
	if s.ID != "aswesuma-status" || !s.Connected || s.Kind != contract.KindStatus || len(s.HumanSteps) != 0 {
		t.Errorf("status = %+v", s)
	}
	for _, in := range s.Inputs {
		if !in.Sensitive {
			t.Errorf("input %s must be sensitive", in.Name)
		}
	}
	if _, err := connectors.New(New(nil)); err != nil {
		t.Errorf("registry rejects the connector: %v", err)
	}
}

func TestGuidanceStatesNoDeadline(t *testing.T) {
	res, err := tool(New(nil), toolInfo).Handler(owner, nil)
	msg, _ := res.Data.(map[string]any)["message"].(string)
	if err != nil || !strings.Contains(msg, "1924") || strings.Contains(msg, "2026") {
		t.Fatalf("%+v %v", res, err)
	}
}

func TestRateLimitIsPerOwnerAndOnlyCountsValidLookups(t *testing.T) {
	p, a := newPortal(t, fixture(t, "household_search_form.html"), fixture(t, "search_not_found.html"), 200)
	in := map[string]any{"lookup_by": "nic", "nic": testNIC}
	alice, bob := WithOwner(context.Background(), "alice"), WithOwner(context.Background(), "bob")
	run := tool(a, toolStatus).Handler
	for i := 0; i < 5; i++ {
		if _, err := run(alice, in); err != nil {
			t.Fatalf("lookup %d: %v", i, err)
		}
	}
	if _, err := run(alice, in); err != ErrRateLimited {
		t.Fatalf("want ErrRateLimited, got %v", err)
	}
	if _, err := run(bob, in); err != nil {
		t.Fatalf("bob should be unaffected: %v", err)
	}
	if _, err := run(alice, map[string]any{"lookup_by": "nic", "nic": "bad"}); err == ErrRateLimited {
		t.Fatal("invalid input must fail validation first")
	}
	if p.posts.Load() != 6 {
		t.Fatalf("posts = %d", p.posts.Load())
	}
}

func TestLimiterWindowExpires(t *testing.T) {
	l := newLimiter(1, time.Minute)
	now := time.Now()
	l.now = func() time.Time { return now }
	if !l.allow("o") || l.allow("o") {
		t.Fatal("first allowed, second denied")
	}
	now = now.Add(61 * time.Second)
	if !l.allow("o") {
		t.Fatal("window should have expired")
	}
}

func TestNoOwnerIsRefused(t *testing.T) {
	p, a := newPortal(t, fixture(t, "household_search_form.html"), nil, 200)
	_, err := tool(a, toolStatus).Handler(context.Background(), map[string]any{"lookup_by": "nic", "nic": testNIC})
	if err != ErrNoOwner || p.gets.Load() != 0 {
		t.Fatalf("err=%v gets=%d", err, p.gets.Load())
	}
}

func TestUnrelatedAlertIsNotReadAsNotFound(t *testing.T) {
	_, a := newPortal(t, fixture(t, "household_search_form.html"), []byte(`<div class="alert alert-danger">CSRF token not found</div>`), 200)
	if _, err := call(a, map[string]any{"lookup_by": "nic", "nic": testNIC}); err != ErrPageChanged {
		t.Fatalf("err = %v", err)
	}
}

func TestTokenFromAnotherFormIsNotUsed(t *testing.T) {
	form := `<form action="https://iwms.wbb.gov.lk/household/search"><input name="search"></form><form action="/x"><input type="hidden" name="_token" value="OTHER"></form>`
	p, a := newPortal(t, []byte(form), nil, 200)
	if _, err := call(a, map[string]any{"lookup_by": "nic", "nic": testNIC}); err != ErrPageChanged || p.posts.Load() != 0 {
		t.Fatalf("err=%v posts=%d", err, p.posts.Load())
	}
}

func TestForbiddenIsUnavailable(t *testing.T) {
	_, a := newPortal(t, fixture(t, "household_search_form.html"), nil, 403)
	if _, err := call(a, map[string]any{"lookup_by": "nic", "nic": testNIC}); err != ErrUnavailable {
		t.Fatalf("err = %v", err)
	}
}
