package examoptions

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func response(status int, body string, header http.Header) *http.Response {
	return &http.Response{StatusCode: status, Header: header, Body: io.NopCloser(strings.NewReader(body))}
}

const fixture = `{"desAlResult":"G.C.E.(A/L) EXAMINATION-(After Rescrutiny)","yearAlResult":"2025","desOlResult":"G.C.E. (O/L) EXAMINATION(After Rescrutiny)","yearOlResult":"2025(2026)","desGvResult":"Grade 5 Scholarship Examination-(After Appeals)","yearGvResult":"2026"}`

func TestFetchParsesOfficialOptionsWithoutNormalizingCompositeLabel(t *testing.T) {
	client := &Client{HTTP: &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.Method != http.MethodGet || r.URL.String() != OfficialURL || r.Header.Get("Cookie") != "" {
			t.Fatalf("unexpected request: %v", r)
		}
		return response(http.StatusOK, fixture, make(http.Header)), nil
	})}}
	options, err := client.Fetch(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if options.Source != OfficialURL || options.FetchedAt.IsZero() || len(options.Exams) != 3 {
		t.Fatalf("unexpected options: %+v", options)
	}
	ol, ok := options.Find("ol")
	if !ok || len(ol.Years) != 1 || ol.Years[0].Label != "2025(2026)" || ol.Years[0].Value != "2025(2026)" {
		t.Fatalf("composite option changed: %+v", ol)
	}
	if options.Supports("ol", "2025") || !options.Supports("ol", "2025(2026)") {
		t.Fatal("composite label was inferred or not matched exactly")
	}
}

func TestFetchOmitsInvalidEntriesAndFailsWhenNoneRemain(t *testing.T) {
	body := `{"desAlResult":"A/L","yearAlResult":"2025","desOlResult":"O/L","yearOlResult":"2025 (2026)","desGvResult":"Scholarship","yearGvResult":""}`
	client := &Client{HTTP: &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) { return response(200, body, make(http.Header)), nil })}}
	options, err := client.Fetch(context.Background())
	if err != nil || len(options.Exams) != 1 || options.Exams[0].ID != "al" {
		t.Fatalf("invalid entries were exposed: %+v %v", options, err)
	}
	body = `{"desAlResult":"A/L","yearAlResult":"25"}`
	if _, err := client.Fetch(context.Background()); err == nil {
		t.Fatal("accepted metadata with no valid offered entries")
	}
}

func TestFetchBoundsBodyAndRejectsRedirect(t *testing.T) {
	client := &Client{HTTP: &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		return response(200, strings.Repeat("x", 65<<10), make(http.Header)), nil
	})}}
	if _, err := client.Fetch(context.Background()); err == nil {
		t.Fatal("accepted oversized response")
	}
	client.HTTP.Transport = roundTripFunc(func(*http.Request) (*http.Response, error) {
		header := make(http.Header)
		header.Set("Location", "https://example.com/result")
		return response(http.StatusFound, "", header), nil
	})
	if _, err := client.Fetch(context.Background()); err == nil {
		t.Fatal("followed off-site redirect")
	}
}

func TestCachedReusesSuccessAndNeverCachesFailure(t *testing.T) {
	calls, status := 0, http.StatusServiceUnavailable
	client := &Client{HTTP: &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		calls++
		return response(status, fixture, make(http.Header)), nil
	})}}
	if _, err := client.Cached(t.Context()); err == nil {
		t.Fatal("failure hidden")
	}
	status = http.StatusOK
	for range 3 {
		if _, err := client.Cached(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	if calls != 2 {
		t.Fatalf("upstream calls=%d, want 2", calls)
	}
	status = http.StatusServiceUnavailable
	if _, err := client.Fetch(t.Context()); err == nil {
		t.Fatal("Fetch must bypass the cache")
	}
}
