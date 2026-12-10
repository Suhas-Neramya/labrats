package masking

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func sidecarServer(t *testing.T, h http.HandlerFunc) *Sidecar {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	s, err := NewSidecar(srv.URL, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestSidecarGateSendsOnlyTheText(t *testing.T) {
	var got map[string]any
	s := sidecarServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/gate" || r.Method != http.MethodPost {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		_ = json.NewDecoder(r.Body).Decode(&got)
		_, _ = w.Write([]byte(`{"score":0.42}`))
	})
	score, err := s.Score(t.Context(), "hello")
	if err != nil || score != 0.42 || len(got) != 1 || got["text"] != "hello" {
		t.Fatalf("score=%v err=%v body=%v", score, err, got)
	}
}

func TestSidecarExtractConvertsCodePointOffsetsToBytes(t *testing.T) {
	text := "මගේ නම කමල් ය" // the name starts at code point 7 and is 4 long
	s := sidecarServer(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"spans":[{"start":7,"end":11,"label":"PERSON","score":0.9}]}`))
	})
	spans, err := s.Extract(t.Context(), text)
	if err != nil || len(spans) != 1 || text[spans[0].Start:spans[0].End] != "කමල්" || spans[0].Label != "PERSON" {
		t.Fatalf("spans=%+v err=%v", spans, err)
	}
}

func TestSidecarEmptySpanListIsFine(t *testing.T) {
	s := sidecarServer(t, func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(`{"spans":[]}`)) })
	if spans, err := s.Extract(t.Context(), "hello"); err != nil || len(spans) != 0 {
		t.Fatalf("spans=%+v err=%v", spans, err)
	}
}

func TestSidecarRefusesWhatItCannotRead(t *testing.T) {
	for name, c := range map[string]struct {
		status int
		body   string
	}{
		"server error":     {500, `{"error":"inference failed"}`},
		"not ready":        {503, `{"status":"loading"}`},
		"redirect":         {302, ``},
		"not json":         {200, `<html>`},
		"no score":         {200, `{}`},
		"score above one":  {200, `{"score":1.5}`},
		"negative score":   {200, `{"score":-0.1}`},
		"no spans field":   {200, `{"score":0.5}`},
		"span out of text": {200, `{"spans":[{"start":0,"end":99,"label":"PERSON"}]}`},
		"empty span":       {200, `{"spans":[{"start":2,"end":2,"label":"PERSON"}]}`},
		"negative span":    {200, `{"spans":[{"start":-1,"end":2,"label":"PERSON"}]}`},
	} {
		t.Run(name, func(t *testing.T) {
			s := sidecarServer(t, func(w http.ResponseWriter, r *http.Request) {
				if c.status == 302 {
					http.Redirect(w, r, "http://169.254.169.254/", c.status)
					return
				}
				w.WriteHeader(c.status)
				_, _ = w.Write([]byte(c.body))
			})
			if _, err := s.Score(t.Context(), "hello"); err == nil {
				if _, err := s.Extract(t.Context(), "hello"); err == nil {
					t.Fatal("both calls accepted the reply")
				}
			}
		})
	}
}

func TestSidecarTimesOut(t *testing.T) {
	block := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { <-block }))
	defer srv.Close()
	defer close(block)
	s, err := NewSidecar(srv.URL, 50*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	if _, err := s.Score(t.Context(), "hello"); err == nil || time.Since(start) > time.Second {
		t.Fatalf("err=%v after %v", err, time.Since(start))
	}
}

func TestSidecarUnreachableErrorCarriesNoText(t *testing.T) {
	s, err := NewSidecar("http://127.0.0.1:1", time.Second)
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.Score(t.Context(), "secret NIC 912345678V")
	if err == nil || strings.Contains(err.Error(), "912345678") {
		t.Fatalf("err=%v", err)
	}
}

func TestNewSidecarRejectsOddURLs(t *testing.T) {
	for _, u := range []string{"", "pii:8090", "file:///etc/passwd", "ftp://x", "http://"} {
		if _, err := NewSidecar(u, 0); err == nil {
			t.Errorf("%q accepted", u)
		}
	}
}
