package drp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
)

// fixtureServer serves the saved DRP pages: /<lang>/<page>.php reads
// testdata/<page>_<lang>.html. It fails the test on any other request shape.
func fixtureServer(t *testing.T) (*Client, *atomic.Int32) {
	t.Helper()
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if r.Method != http.MethodGet || !strings.Contains(r.Header.Get("User-Agent"), "Mozilla/5.0") {
			t.Errorf("unexpected request: %s UA=%q", r.Method, r.Header.Get("User-Agent"))
		}
		lang, file, ok := strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), "/")
		if !ok {
			http.NotFound(w, r)
			return
		}
		body, err := os.ReadFile("testdata/" + strings.TrimSuffix(file, ".php") + "_" + lang + ".html")
		if err != nil {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(body)
	}))
	t.Cleanup(srv.Close)
	return newClientAt(nil, srv.URL), &hits
}

func stubClient(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	return newClientAt(nil, srv.URL)
}

func allText(t Topic) string {
	var b strings.Builder
	b.WriteString(t.Title)
	for _, s := range t.Sections {
		b.WriteString("\n" + s.Heading)
		for _, item := range s.Items {
			b.WriteString("\n" + item)
		}
	}
	return b.String()
}

func TestListNICServicesInEachLanguage(t *testing.T) {
	c, _ := fixtureServer(t)
	for lang, first := range map[string]string{
		"en": "Obtaing National Identity Card for the first time", // the site's own spelling
		"si": "මුල්වරට ජාතික හැඳුනුම්පතක් ලබාගැනීම",
		"ta": "",
	} {
		out, err := c.ListNICServices(context.Background(), lang)
		if err != nil {
			t.Fatalf("%s: %v", lang, err)
		}
		if len(out.Services) != 5 || out.Source != "https://drp.gov.lk/"+lang+"/normal.php" || out.Notice == "" {
			t.Fatalf("%s: unexpected services: %+v", lang, out)
		}
		for i, s := range out.Services {
			if s.ID != ServiceIDs()[i] || s.Title == "" {
				t.Fatalf("%s: unexpected service %d: %+v", lang, i, s)
			}
		}
		if first != "" && out.Services[0].Title != first {
			t.Fatalf("%s: first title %q", lang, out.Services[0].Title)
		}
	}
}

func TestNICRequirementsFirstTimeFromFixture(t *testing.T) {
	c, _ := fixtureServer(t)
	out, err := c.NICRequirements(context.Background(), "first-time", "")
	if err != nil {
		t.Fatal(err)
	}
	var docs []string
	for _, s := range out.Sections {
		if s.Heading == "Documents to be submitted along with the application" {
			docs = s.Items
		}
	}
	want := []string{
		"Duly completed application (Form D.R.P/1,7,8)",
		"Birth certificate or extract of the birth registry certified by the Additional District Registrar.",
		"ICAO standard photograph obtained within 06 month period.",
		"Receipt of payment of application fee.",
	}
	if strings.Join(docs, "|") != strings.Join(want, "|") {
		t.Fatalf("documents = %q", docs)
	}
	text := allText(out.Topic)
	for _, phrase := range []string{"attained or attains the age of 15 years", "Principal or Parivenadhipathi", "Estate Superintendent", "Galle Provincial office"} {
		if !strings.Contains(text, phrase) {
			t.Errorf("missing %q", phrase)
		}
	}
	var form bool
	for _, l := range out.Links {
		if !strings.HasPrefix(l.URL, "https://drp.gov.lk/") {
			t.Errorf("link off the official host: %+v", l)
		}
		form = form || l.URL == "https://drp.gov.lk/en/assets/formats/application.pdf"
	}
	if !form || out.Language != "en" || out.ID != "first-time" {
		t.Fatalf("unexpected result: %+v", out)
	}
}

func TestNICRequirementsEveryServiceAndLanguage(t *testing.T) {
	c, _ := fixtureServer(t)
	wants := map[string]string{
		"lost":         "Original copy of the police complaint",
		"amendment":    "Previously used National Identity card",
		"dual-citizen": "Original or a certified copy of the dual citizenship certificate.",
		"one-day":      "Terminal D on the 9th floor",
	}
	for _, lang := range []string{"en", "si", "ta"} {
		for _, id := range ServiceIDs() {
			out, err := c.NICRequirements(context.Background(), id, lang)
			if err != nil || out.Title == "" || len(out.Sections) == 0 {
				t.Fatalf("%s/%s: %+v %v", lang, id, out, err)
			}
			if want := wants[id]; lang == "en" && want != "" && !strings.Contains(allText(out.Topic), want) {
				t.Errorf("%s: missing %q", id, want)
			}
		}
	}
}

func TestOtherServicesFromFixture(t *testing.T) {
	c, _ := fixtureServer(t)
	out, err := c.OtherServices(context.Background(), "en")
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Services) != 8 || out.Services[0].Title != "Translation of National Identity cards into English" {
		t.Fatalf("unexpected services: %+v", out.Services)
	}
	if text := allText(out.Services[0]); !strings.Contains(text, "Rs.2000/-") || !strings.Contains(text, "B Wing on the 09th floor") {
		t.Fatalf("translation text: %s", text)
	}
	if len(out.Services[0].Links) != 1 || out.Services[0].Links[0].URL != "https://drp.gov.lk/en/assets/formats/english_translation.pdf" {
		t.Fatalf("translation links: %+v", out.Services[0].Links)
	}
}

func TestListFormsFromFixture(t *testing.T) {
	c, _ := fixtureServer(t)
	out, err := c.ListForms(context.Background(), "en")
	if err != nil {
		t.Fatal(err)
	}
	first := out.Forms[0]
	if first.Title != "Application for a National Identity card" || first.URL != "https://drp.gov.lk/en/assets/formats/application.pdf" || first.Group != "Forms and Guidelines" {
		t.Fatalf("first form: %+v", first)
	}
	last := out.Forms[len(out.Forms)-1]
	if last.Group != "Acts and regulations" || last.URL != "https://drp.gov.lk/en/assets/downloads/rules/2017%20english.pdf" {
		t.Fatalf("last form: %+v", last)
	}
	seen := map[string]bool{}
	for _, f := range out.Forms {
		if seen[f.URL] || f.Title == "" || !strings.HasPrefix(f.URL, "https://drp.gov.lk/en/assets/") {
			t.Fatalf("bad or duplicate form: %+v", f)
		}
		seen[f.URL] = true
	}
}

func TestValidationNeedsNoRequest(t *testing.T) {
	c, hits := fixtureServer(t)
	ctx := context.Background()
	if _, err := c.NICRequirements(ctx, "renew-passport", "en"); err == nil {
		t.Fatal("expected unknown service error")
	}
	if _, err := c.ListForms(ctx, "fr"); err == nil {
		t.Fatal("expected language error")
	}
	if _, err := c.NICRequirements(ctx, "first-time", "../admin"); err == nil {
		t.Fatal("expected language error")
	}
	if hits.Load() != 0 {
		t.Fatalf("validation made %d requests", hits.Load())
	}
}

func callAll(c *Client) map[string]error {
	ctx := context.Background()
	_, e1 := c.ListNICServices(ctx, "en")
	_, e2 := c.NICRequirements(ctx, "first-time", "en")
	_, e3 := c.OtherServices(ctx, "en")
	_, e4 := c.ListForms(ctx, "en")
	return map[string]error{"list": e1, "requirements": e2, "other": e3, "forms": e4}
}

func TestUpstreamFailures(t *testing.T) {
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := os.ReadFile("testdata/normal_en.html")
		_, _ = w.Write(body)
	}))
	defer other.Close()
	down := httptest.NewServer(http.NotFoundHandler())
	down.Close()

	clients := map[string]*Client{
		"malformed": stubClient(t, func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte("<html><main><p>Under maintenance</p></main></html>"))
		}),
		"oversized": stubClient(t, func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(strings.Repeat(" ", maxBody+1)))
		}),
		"unavailable": stubClient(t, func(w http.ResponseWriter, _ *http.Request) {
			http.Error(w, "down", http.StatusServiceUnavailable)
		}),
		"redirect to other host": stubClient(t, func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, other.URL+r.URL.Path, http.StatusFound)
		}),
		"unreachable": newClientAt(nil, down.URL),
	}
	for name, c := range clients {
		t.Run(name, func(t *testing.T) {
			for tool, err := range callAll(c) {
				if err == nil {
					t.Errorf("%s: expected an error", tool)
				}
			}
		})
	}
}

func TestOfficialLinkStaysOnHost(t *testing.T) {
	page := "https://drp.gov.lk/en/normal.php"
	for href, want := range map[string]string{
		`assets\formats\application.pdf`: "https://drp.gov.lk/en/assets/formats/application.pdf",
		"/si/home.php":                   "https://drp.gov.lk/si/home.php",
		"#v-pills-audit-tab":             "",
		"https://evil.example/x.pdf":     "",
		"http://drp.gov.lk/en/x.pdf":     "",
		"//drp.gov.lk.evil.example/":     "",
		"javascript:alert(1)":            "",
		"mailto:info@drp.lk":             "",
	} {
		if got := officialLink(page, href); got != want {
			t.Errorf("officialLink(%q) = %q, want %q", href, got, want)
		}
	}
}

func TestNewClientCapsTimeout(t *testing.T) {
	if c := NewClient(&http.Client{}); c.HTTP.Timeout <= 0 || c.HTTP.Timeout > 8e9 || c.base.Host != officialHost || c.base.Scheme != "https" {
		t.Fatalf("unexpected client: %+v %v", c.HTTP, c.base)
	}
}
