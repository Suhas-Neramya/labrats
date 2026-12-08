package doenets

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func fixtureClient(body string, status int) *Client {
	return NewClient(&http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.Method != http.MethodGet || r.URL.Host != officialHost || r.Header.Get("Accept") != "application/json" {
			panic("unexpected upstream request")
		}
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header), Request: r}, nil
	})})
}

func TestReadMapsCurrentCMSResourceFixture(t *testing.T) {
	c := fixtureClient(`{"resources":[{"title":{"en":"News <b>headline</b>","si":"පුවත","ta":"செய்தி"},"description":{"en":"A &amp; B","si":"සිංහල","ta":"தமிழ்"},"readMoreLink":"/news/view?id=2","created_date":"2026-11-18T09:31:08"}]}`, 200)
	out, err := c.Read(context.Background(), "news", "headline", "en", 20)
	if err != nil {
		t.Fatal(err)
	}
	if out.Source != apiBase+"resources?isEnabled=1&rowCount=50&type=NEWS" || len(out.Items) != 1 {
		t.Fatalf("unexpected response: %+v", out)
	}
	item := out.Items[0]
	if item.Title != "News headline" || item.Summary != "A & B" || item.URL != "https://doenets.lk/news/view?id=2" || item.PublishedAt == "" {
		t.Fatalf("unexpected item: %+v", item)
	}
}

func TestReadValidationAndExternalOnlySections(t *testing.T) {
	c := fixtureClient(`{}`, 200)
	for _, tc := range []struct {
		section, query, language string
		limit                    int
	}{
		{"missing", "", "en", 20}, {"news", strings.Repeat("x", 201), "en", 20}, {"news", "", "fr", 20}, {"news", "", "en", 51},
	} {
		if _, err := c.Read(context.Background(), tc.section, tc.query, tc.language, tc.limit); err == nil {
			t.Fatalf("expected validation error for %+v", tc)
		}
	}
	out, err := c.Read(context.Background(), "tellcommissioner", "", "en", 0)
	if err != nil || len(out.Items) != 0 || !strings.Contains(out.Notice, "never submitted") {
		t.Fatalf("external workflow not clearly marked: %+v, %v", out, err)
	}
	if got := ListSections(); len(got) != 16 {
		t.Fatalf("expected full route catalog, got %d sections", len(got))
	}
}

func TestReadRejectsMalformedNetworkAndOversizedResponses(t *testing.T) {
	for name, c := range map[string]*Client{
		"malformed":  fixtureClient(`not-json`, 200),
		"http error": fixtureClient(`{}`, 503),
		"oversized":  fixtureClient(strings.Repeat(" ", maxBody+1), 200),
		"network":    NewClient(&http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) { return nil, errors.New("offline") })}),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := c.Read(context.Background(), "news", "", "en", 20); err == nil {
				t.Fatal("expected upstream error")
			}
		})
	}
}

func TestRedirectPolicyAndURLAllowlist(t *testing.T) {
	c := NewClient(nil)
	if err := c.HTTP.CheckRedirect(&http.Request{URL: mustURL("https://evil.example/a")}, []*http.Request{{}}); err == nil {
		t.Fatal("external redirect accepted")
	}
	if safeContentURL("https://evil.example/file") != "" || safeContentURL("javascript:alert(1)") != "" || safeContentURL("//evil.example/file") != "" {
		t.Fatal("untrusted content URL accepted")
	}
	if safeContentURL("/images/resources/NEWS/notice.pdf") != "https://doenets.lk/images/resources/NEWS/notice.pdf" {
		t.Fatal("official relative content URL rejected")
	}
}

func TestRegisterHTTPContract(t *testing.T) {
	mux := http.NewServeMux()
	RegisterWithClient(mux, fixtureClient(`{"resources":[{"title":{"en":"Public notice"},"description":{"en":"Current content"}}]}`, 200))
	sections := httptest.NewRecorder()
	mux.ServeHTTP(sections, httptest.NewRequest(http.MethodGet, "/api/doenets/sections", nil))
	if sections.Code != 200 || !strings.Contains(sections.Body.String(), `"mode":"read"`) || !strings.Contains(sections.Body.String(), `"mode":"external"`) {
		t.Fatalf("invalid sections response: %d %s", sections.Code, sections.Body.String())
	}
	content := httptest.NewRecorder()
	mux.ServeHTTP(content, httptest.NewRequest(http.MethodGet, "/api/doenets/content?section=news&language=en", nil))
	var response Content
	if err := json.Unmarshal(content.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if content.Code != 200 || len(response.Items) != 1 || response.Items[0].Title != "Public notice" || response.Source != apiBase+"resources?isEnabled=1&rowCount=20&type=NEWS" {
		t.Fatalf("invalid content response: %d %s", content.Code, content.Body.String())
	}
	bad := httptest.NewRecorder()
	mux.ServeHTTP(bad, httptest.NewRequest(http.MethodGet, "/api/doenets/content?section=news&limit=51", nil))
	if bad.Code != 400 {
		t.Fatalf("invalid limit status=%d", bad.Code)
	}
	form := httptest.NewRecorder()
	mux.ServeHTTP(form, httptest.NewRequest(http.MethodGet, "/api/doenets/form", nil))
	var payload struct {
		A2UI []map[string]any `json:"a2ui"`
	}
	if err := json.Unmarshal(form.Body.Bytes(), &payload); err != nil || form.Code != http.StatusOK || len(payload.A2UI) != 3 {
		t.Fatalf("invalid DoE form response: %d %s (%v)", form.Code, form.Body.String(), err)
	}
	create := payload.A2UI[0]["createSurface"].(map[string]any)
	update := payload.A2UI[1]["updateComponents"].(map[string]any)
	model := payload.A2UI[2]["updateDataModel"].(map[string]any)
	surfaceID := create["surfaceId"].(string)
	if !regexp.MustCompile(`^doenets_services_[0-9a-f]{24}$`).MatchString(surfaceID) || create["catalogId"] != "https://a2ui.org/specification/v0_9/catalogs/basic/catalog.json" {
		t.Fatalf("invalid surface: %+v", create)
	}
	components := update["components"].([]any)
	if components[0].(map[string]any)["component"] != "Column" || components[0].(map[string]any)["align"] != "stretch" {
		t.Fatalf("invalid root component: %+v", components[0])
	}
	var sectionOptions []any
	for _, raw := range components {
		component := raw.(map[string]any)
		if component["id"] == "section" {
			sectionOptions = component["options"].([]any)
		}
	}
	if len(sectionOptions) != 16 {
		t.Fatalf("expected all 16 official sections, got %d", len(sectionOptions))
	}
	if model["surfaceId"] != surfaceID || model["path"] != "/" || model["value"].(map[string]any)["section"] != "news" {
		t.Fatalf("invalid initial data model: %+v", model)
	}
	for i, section := range ListSections() {
		option := sectionOptions[i].(map[string]any)
		if option["label"] != section.Name+" · "+section.Mode || option["value"] != section.ID {
			t.Fatalf("section option %d=%+v, want %+v", i, option, section)
		}
	}
	encoded, _ := json.Marshal(payload.A2UI)
	for _, forbidden := range []string{"password", "indexNumber", "candidateName", "captcha", "NIC"} {
		if strings.Contains(strings.ToLower(string(encoded)), strings.ToLower(forbidden)) {
			t.Fatalf("sensitive field %q leaked into public form", forbidden)
		}
	}
}

func TestFileEndpointPreviewAndDownload(t *testing.T) {
	pdf := "%PDF-1.7\nfixture"
	var gotRequest *http.Request
	c := NewClient(&http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		gotRequest = r
		return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": []string{"application/pdf"}}, Body: io.NopCloser(strings.NewReader(pdf)), Request: r}, nil
	})})
	mux := http.NewServeMux()
	RegisterWithClient(mux, c)
	target := "https://www.doenets.lk/images/resources/EXCA/November%20English.pdf"

	preview := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/doenets/file?url="+url.QueryEscape(target), nil)
	req.Header.Set("Cookie", "session=private")
	req.Header.Set("Authorization", "Bearer private")
	mux.ServeHTTP(preview, req)
	if preview.Code != http.StatusOK || preview.Body.String() != pdf || preview.Header().Get("Content-Type") != "application/pdf" || !strings.HasPrefix(preview.Header().Get("Content-Disposition"), "inline;") || preview.Header().Get("X-Content-Type-Options") != "nosniff" || preview.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("invalid preview response: %d %v %q", preview.Code, preview.Header(), preview.Body.String())
	}
	if gotRequest.Header.Get("Cookie") != "" || gotRequest.Header.Get("Authorization") != "" {
		t.Fatal("caller credentials were forwarded upstream")
	}

	download := httptest.NewRecorder()
	mux.ServeHTTP(download, httptest.NewRequest(http.MethodGet, "/api/doenets/file?url="+url.QueryEscape(target)+"&download=1", nil))
	if download.Code != http.StatusOK || !strings.HasPrefix(download.Header().Get("Content-Disposition"), "attachment;") {
		t.Fatalf("invalid download response: %d %v", download.Code, download.Header())
	}
}

func TestFileEndpointRejectsInvalidURLs(t *testing.T) {
	tests := []string{
		"http://doenets.lk/images/resources/EXCA/calendar.pdf",
		"https://doenets.lk.evil.example/images/resources/EXCA/calendar.pdf",
		"https://user@doenets.lk/images/resources/EXCA/calendar.pdf",
		"https://doenets.lk:443/images/resources/EXCA/calendar.pdf",
		"https://doenets.lk/images/resources/EXCA/%2e%2e/secret.pdf",
		"https://doenets.lk/images/resources/EXCA/%2fsecret.pdf",
		"https://doenets.lk/images/resources/EXCA/calendar.pdf?x=1",
		"https://doenets.lk/news/calendar.pdf",
		"https://doenets.lk/images/resources/EXCA/calendar.svg",
	}
	for _, target := range tests {
		t.Run(target, func(t *testing.T) {
			mux := http.NewServeMux()
			RegisterWithClient(mux, NewClient(&http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
				t.Fatal("invalid URL reached upstream")
				return nil, nil
			})}))
			r := httptest.NewRecorder()
			mux.ServeHTTP(r, httptest.NewRequest(http.MethodGet, "/api/doenets/file?url="+url.QueryEscape(target), nil))
			if r.Code != http.StatusBadRequest || !strings.Contains(r.Header().Get("Content-Type"), "application/json") || r.Header().Get("X-Content-Type-Options") != "nosniff" {
				t.Fatalf("invalid URL response: %d %s", r.Code, r.Body.String())
			}
		})
	}
}

func TestFileEndpointRejectsBadUpstreamResponses(t *testing.T) {
	tests := map[string]func(*http.Request) (*http.Response, error){
		"redirect to another host": func(r *http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: http.StatusFound, Header: http.Header{"Location": []string{"https://evil.example/images/resources/EXCA/x.pdf"}}, Body: io.NopCloser(strings.NewReader("")), Request: r}, nil
		},
		"redirect out of resource path": func(r *http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: http.StatusFound, Header: http.Header{"Location": []string{"https://doenets.lk/login"}}, Body: io.NopCloser(strings.NewReader("")), Request: r}, nil
		},
		"oversized": func(r *http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": []string{"application/pdf"}}, Body: io.NopCloser(strings.NewReader(strings.Repeat("x", maxFileBody+1))), Request: r}, nil
		},
		"html masquerading as PDF": func(r *http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": []string{"application/pdf"}}, Body: io.NopCloser(strings.NewReader("<html>login</html>")), Request: r}, nil
		},
		"bad PDF signature": func(r *http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": []string{"application/pdf"}}, Body: io.NopCloser(strings.NewReader("not a PDF")), Request: r}, nil
		},
		"upstream failure": func(*http.Request) (*http.Response, error) { return nil, errors.New("offline") },
	}
	target := url.QueryEscape("https://doenets.lk/images/resources/EXCA/calendar.pdf")
	for name, roundTrip := range tests {
		t.Run(name, func(t *testing.T) {
			mux := http.NewServeMux()
			RegisterWithClient(mux, NewClient(&http.Client{Transport: roundTripFunc(roundTrip)}))
			r := httptest.NewRecorder()
			mux.ServeHTTP(r, httptest.NewRequest(http.MethodGet, "/api/doenets/file?url="+target, nil))
			want := http.StatusBadGateway
			if name == "oversized" {
				want = http.StatusRequestEntityTooLarge
			}
			if r.Code != want || !strings.Contains(r.Header().Get("Content-Type"), "application/json") {
				t.Fatalf("upstream error response: got %d, want %d: %s", r.Code, want, r.Body.String())
			}
		})
	}
}

func TestFileEndpointRedirectLimit(t *testing.T) {
	calls := 0
	c := NewClient(&http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		location := fmt.Sprintf("https://doenets.lk/images/resources/EXCA/%d.pdf", calls)
		return &http.Response{StatusCode: http.StatusFound, Header: http.Header{"Location": []string{location}}, Body: io.NopCloser(strings.NewReader("")), Request: r}, nil
	})})
	mux := http.NewServeMux()
	RegisterWithClient(mux, c)
	r := httptest.NewRecorder()
	target := url.QueryEscape("https://doenets.lk/images/resources/EXCA/calendar.pdf")
	mux.ServeHTTP(r, httptest.NewRequest(http.MethodGet, "/api/doenets/file?url="+target, nil))
	if r.Code != http.StatusBadGateway || calls != 3 {
		t.Fatalf("redirect limit: status=%d upstream calls=%d", r.Code, calls)
	}
}

func TestClientCapsConfiguredTimeout(t *testing.T) {
	c := NewClient(&http.Client{Timeout: time.Minute})
	if c.HTTP.Timeout != 8*time.Second {
		t.Fatalf("timeout=%s", c.HTTP.Timeout)
	}
}

func TestGalleryHandlesLiveCMSShapes(t *testing.T) {
	httpClient := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		body := `[{"description":{"en":"Album headline","si":"ඇල්බමය","ta":"தொகுப்பு"},"coverImage":"/images/album.jpg","created_date":"2025-09-29"}]`
		if strings.Contains(r.URL.Path, "video_gallery") {
			body = `[{"description":{"en":"Video headline"},"galleryVideoLink":"941971389","createdDate":"2024-05-03"}]`
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header), Request: r}, nil
	})}
	out, err := NewClient(httpClient).Read(context.Background(), "gallery", "Album", "en", 20)
	if err != nil || len(out.Items) != 1 || out.Items[0].Title != "Album headline" || out.Items[0].URL != "https://doenets.lk/images/album.jpg" {
		t.Fatalf("gallery mapping: %+v %v", out, err)
	}
}

func mustURL(raw string) *url.URL { u, _ := url.Parse(raw); return u }

func TestReadCachesOnlyValidResponsesAndKeepsFetchTime(t *testing.T) {
	calls, body := 0, `not json`
	c := NewCachedClient(&http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
	})})
	if _, err := c.Read(t.Context(), "news", "", "en", 5); err == nil {
		t.Fatal("malformed response accepted")
	}
	body = `{"resources":[{"title":{"en":"Notice"}}]}`
	first, err := c.Read(t.Context(), "news", "", "en", 5)
	if err != nil {
		t.Fatal(err)
	}
	second, err := c.Read(t.Context(), "news", "", "en", 5)
	if err != nil || calls != 2 || !second.FetchedAt.Equal(first.FetchedAt) || len(second.Items) != 1 {
		t.Fatalf("cache: calls=%d first=%v second=%v err=%v", calls, first.FetchedAt, second.FetchedAt, err)
	}
}

func TestNewClientReadsLiveEveryTime(t *testing.T) {
	calls := 0
	c := NewClient(&http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"resources":[]}`)), Request: r}, nil
	})})
	for range 2 {
		if _, err := c.Read(t.Context(), "news", "", "en", 5); err != nil {
			t.Fatal(err)
		}
	}
	if calls != 2 {
		t.Fatalf("upstream calls = %d, want 2", calls)
	}
}
