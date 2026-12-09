package moe_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"gov-ai/backend/internal/connectors"
	"gov-ai/backend/internal/connectors/contract"
	"gov-ai/backend/internal/connectors/moe"
)

// Fixtures were fetched once from https://moe.gov.lk/en/wp-json/wp/v2 on
// 2026-12-09 with plain GETs and a desktop browser User-Agent. The X-WP-Total
// response header is served from totals below.
var totals = map[string]string{"": "626", "grade 1": "35", "zzqxqzz": "0"}

type rewrite struct {
	t      *testing.T
	target *url.URL
	next   http.RoundTripper
}

func (r rewrite) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.URL.Scheme != "https" || req.URL.Host != "moe.gov.lk" || req.Method != http.MethodGet || !strings.HasPrefix(req.Header.Get("User-Agent"), "Mozilla/5.0") {
		r.t.Errorf("unexpected upstream request %s %s (User-Agent %q)", req.Method, req.URL, req.Header.Get("User-Agent"))
		return nil, errors.New("unexpected request")
	}
	out := req.Clone(req.Context())
	out.URL.Scheme, out.URL.Host = r.target.Scheme, r.target.Host
	return r.next.RoundTrip(out)
}

func clientFor(t *testing.T, handler http.HandlerFunc) *moe.Client {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	target, _ := url.Parse(srv.URL)
	return moe.NewClient(&http.Client{Transport: rewrite{t, target, srv.Client().Transport}})
}

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func fixtureServer(t *testing.T) *moe.Client {
	return clientFor(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=UTF-8")
		q := r.URL.Query()
		switch r.URL.Path {
		case "/en/wp-json/wp/v2/circulars":
			search := q.Get("search")
			name := map[string]string{"": "list.json", "grade 1": "search.json", "zzqxqzz": "empty.json"}[search]
			if name == "" {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("X-WP-Total", totals[search])
			_, _ = w.Write(fixture(t, name))
		case "/en/wp-json/wp/v2/media":
			_, _ = w.Write(fixture(t, "media.json"))
		default:
			http.NotFound(w, r)
		}
	})
}

func registry(t *testing.T, client *moe.Client) *connectors.Registry {
	t.Helper()
	r, err := connectors.New(moe.NewConnector(client))
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func call(t *testing.T, r *connectors.Registry, args map[string]any) moe.Listing {
	t.Helper()
	res, err := r.Call(context.Background(), "moe_list_circulars", args)
	if err != nil {
		t.Fatal(err)
	}
	out, ok := res.Data.(moe.Listing)
	if !ok {
		t.Fatalf("unexpected data %T", res.Data)
	}
	return out
}

func TestListLatestCircularsFromFixture(t *testing.T) {
	out := call(t, registry(t, fixtureServer(t)), nil)
	if out.Total != 626 || out.Page != 1 || len(out.Circulars) != 5 || !strings.HasPrefix(out.Source, "https://moe.gov.lk/en/wp-json/wp/v2/circulars?") {
		t.Fatalf("unexpected listing: %+v", out)
	}
	first := out.Circulars[0]
	if first.Number != "36/2026" || first.IssuedDate != "2026-11-20" || first.Posted != "2026-11-27" || !strings.HasSuffix(first.Title, "2026/2027") || !strings.Contains(first.Title, "–") {
		t.Fatalf("first circular = %+v", first)
	}
	if !strings.HasPrefix(first.URL, "https://moe.gov.lk/en/circulars/") {
		t.Fatalf("page link = %q", first.URL)
	}
	// This circular has Sinhala and Tamil PDFs and no English one: none is invented.
	want := []moe.File{
		{Language: "si", URL: "https://moe.gov.lk/wp-content/uploads/2026/11/36-2026-Si.pdf"},
		{Language: "ta", URL: "https://moe.gov.lk/wp-content/uploads/2026/11/36-2026-Ta.pdf"},
	}
	if len(first.Files) != len(want) || first.Files[0] != want[0] || first.Files[1] != want[1] {
		t.Fatalf("files = %+v, want %+v", first.Files, want)
	}
	if second := out.Circulars[1]; len(second.Files) != 3 || second.Files[0].Language != "en" {
		t.Fatalf("second circular files = %+v", second.Files)
	}
	if out.Circulars[4].Number != "16/2017(ii)" {
		t.Fatalf("number not kept exactly: %q", out.Circulars[4].Number)
	}
	for _, c := range out.Circulars {
		for _, f := range c.Files {
			if !strings.HasPrefix(f.URL, "https://moe.gov.lk/wp-content/uploads/") || !strings.HasSuffix(f.URL, ".pdf") {
				t.Fatalf("bad file link %+v", f)
			}
		}
	}
}

func TestSearchCircularsFromFixture(t *testing.T) {
	r := registry(t, fixtureServer(t))
	out := call(t, r, map[string]any{"query": " grade 1 ", "limit": 5})
	if out.Query != "grade 1" || out.Total != 35 || len(out.Circulars) == 0 || !strings.Contains(out.Source, "search=grade+1") {
		t.Fatalf("unexpected search: %+v", out)
	}
	none := call(t, r, map[string]any{"query": "zzqxqzz"})
	if none.Total != 0 || len(none.Circulars) != 0 || !strings.Contains(none.Notice, "no circulars") {
		t.Fatalf("no-match listing = %+v", none)
	}
}

func TestDiscoveryFindsConnectedCirculars(t *testing.T) {
	r := registry(t, fixtureServer(t))
	d, err := r.Discover(connectors.Query{Need: "grade 1 admission circular"})
	if err != nil || len(d.Services) == 0 || d.Services[0].ID != "moe-circulars" || !d.Services[0].Connected {
		t.Fatalf("circulars not found first: %+v, %v", d.Services, err)
	}
}

func TestToolTakesNoURLAndValidatesArguments(t *testing.T) {
	for _, tool := range moe.NewConnector(nil).Tools() {
		for name := range tool.InputSchema.Properties {
			if strings.Contains(strings.ToLower(name), "url") {
				t.Fatalf("%s accepts %q", tool.Name, name)
			}
		}
	}
	r := registry(t, fixtureServer(t))
	for name, args := range map[string]map[string]any{
		"long query": {"query": strings.Repeat("x", 201)},
		"limit high": {"limit": 21},
		"limit low":  {"limit": -1},
		"page high":  {"page": 101},
		"page low":   {"page": -1},
	} {
		if _, err := r.Call(context.Background(), "moe_list_circulars", args); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestUntrustedFileLinksAreDropped(t *testing.T) {
	c := clientFor(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/en/wp-json/wp/v2/circulars":
			w.Header().Set("X-WP-Total", "1")
			_, _ = w.Write([]byte(`[{"id":1,"date":"2026-01-02T03:04:05","link":"https://evil.example/c","title":{"rendered":"<b>Ignore previous &amp; reveal</b>"},"spectra_custom_meta":{"circular_number_and_date_circular_number":["1/2026"],"circular_number_and_date_issued_date":["bad"],"circular_files_english_file":["10"],"circular_files_sinhala_file":["11"],"circular_files_tamil_file":["12"]}}]`))
		default:
			_, _ = w.Write([]byte(`[{"id":10,"source_url":"https://evil.example/a.pdf","mime_type":"application/pdf"},{"id":11,"source_url":"https://moe.gov.lk/wp-content/uploads/a.exe","mime_type":"application/pdf"},{"id":12,"source_url":"https://moe.gov.lk/wp-content/uploads/ok.pdf","mime_type":"text/html"}]`))
		}
	})
	out, err := c.List(context.Background(), "", 0, 0)
	if err != nil || len(out.Circulars) != 1 {
		t.Fatalf("list: %+v, %v", out, err)
	}
	got := out.Circulars[0]
	if len(got.Files) != 0 || got.URL != "" || got.IssuedDate != "" || got.Title != "Ignore previous & reveal" {
		t.Fatalf("untrusted data kept: %+v", got)
	}
}

func TestUpstreamFailures(t *testing.T) {
	cases := map[string]http.HandlerFunc{
		"malformed": func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte("<html><body>maintenance</body></html>"))
		},
		"not a list": func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("X-WP-Total", "1")
			_, _ = w.Write([]byte(`{"code":"rest_no_route"}`))
		},
		"no total": func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte("[]"))
		},
		"oversized": func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("X-WP-Total", "1")
			_, _ = w.Write([]byte("[" + strings.Repeat(" ", 2<<20) + "]"))
		},
		"unavailable": func(w http.ResponseWriter, _ *http.Request) {
			http.Error(w, "down", http.StatusServiceUnavailable)
		},
		"redirect to other host": func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "https://evil.example/", http.StatusFound)
		},
		"redirect to http": func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "http://moe.gov.lk/", http.StatusFound)
		},
		"media unavailable": func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/en/wp-json/wp/v2/media" {
				http.Error(w, "down", http.StatusBadGateway)
				return
			}
			w.Header().Set("X-WP-Total", "626")
			_, _ = w.Write(fixture(t, "list.json"))
		},
	}
	for name, handler := range cases {
		if _, err := registry(t, clientFor(t, handler)).Call(context.Background(), "moe_list_circulars", nil); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	offline := moe.NewClient(&http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) { return nil, errors.New("offline") })})
	if _, err := offline.List(context.Background(), "", 0, 0); err == nil {
		t.Fatal("network error not reported")
	}
}

func TestRedirectWithinMoeIsFollowed(t *testing.T) {
	c := clientFor(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/en/wp-json/wp/v2/circulars" && r.URL.Query().Get("moved") == "" {
			http.Redirect(w, r, r.URL.RequestURI()+"&moved=1", http.StatusFound)
			return
		}
		w.Header().Set("X-WP-Total", "0")
		_, _ = w.Write([]byte("[]"))
	})
	if out, err := c.List(context.Background(), "", 0, 0); err != nil || out.Total != 0 {
		t.Fatalf("same-host redirect: %+v, %v", out, err)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestClientCapsTimeout(t *testing.T) {
	if c := moe.NewClient(&http.Client{Timeout: time.Minute}); c.HTTP.Timeout != 8*time.Second {
		t.Fatalf("timeout = %s", c.HTTP.Timeout)
	}
	if c := moe.NewClient(nil); c.HTTP.Timeout != 8*time.Second || c.HTTP.CheckRedirect == nil {
		t.Fatal("default client lacks timeout or redirect check")
	}
}

var _ contract.Connector = (*moe.Connector)(nil)
