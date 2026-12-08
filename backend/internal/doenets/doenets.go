// Package doenets provides bounded, read-only access to verified public content
// exposed by the Department of Examinations site.
package doenets

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"gov-ai/backend/internal/a2ui"
	"gov-ai/backend/internal/cache"
)

const (
	officialHost = "doenets.lk"
	apiBase      = "https://doenets.lk/cms/api/"
	maxBody      = 1 << 20
)

type Section struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Mode        string `json:"mode"`
}

type Item struct {
	Title       string `json:"title"`
	Summary     string `json:"summary,omitempty"`
	URL         string `json:"url,omitempty"`
	PublishedAt string `json:"publishedAt,omitempty"`
}

type Content struct {
	Section   string    `json:"section"`
	Source    string    `json:"source"`
	FetchedAt time.Time `json:"fetchedAt"`
	Items     []Item    `json:"items"`
	Notice    string    `json:"notice,omitempty"`
}

// Public listings change rarely. Bodies are at most maxBody each, so the entry
// limit caps cache memory at 32 MiB.
const (
	cacheTTL     = 5 * time.Minute
	cacheEntries = 32
)

type Client struct {
	HTTP  *http.Client
	cache *cache.TTL[cachedBody]
}

type cachedBody struct {
	body      []byte
	fetchedAt time.Time
}

// NewClient creates an adapter client with an eight-second request timeout.
func NewClient(client *http.Client) *Client {
	if client == nil {
		client = &http.Client{Timeout: 8 * time.Second}
	}
	copy := *client
	copy.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= 2 || req.URL.Scheme != "https" || req.URL.Host != officialHost {
			return errors.New("official site redirect denied")
		}
		return nil
	}
	if copy.Timeout <= 0 || copy.Timeout > 8*time.Second {
		copy.Timeout = 8 * time.Second
	}
	return &Client{HTTP: &copy}
}

// NewCachedClient is NewClient with a short-lived body cache, for the HTTP routes
// behind the UI. The agent and MCP tools use NewClient so their reads stay live.
func NewCachedClient(client *http.Client) *Client {
	c := NewClient(client)
	c.cache = cache.New[cachedBody](cacheTTL, cacheEntries)
	return c
}

var sections = []Section{
	{ID: "examresults", Name: "Examination results", Description: "Private candidate result lookup remains in the protected examination lookup flow.", Mode: "lookup"},
	{ID: "examcalendar", Name: "Examination calendar", Description: "Published examination calendar resources.", Mode: "read"},
	{ID: "downloads", Name: "Downloads", Description: "Public forms and downloadable resources.", Mode: "read"},
	{ID: "gallery", Name: "Gallery", Description: "Public image and video gallery listings.", Mode: "read"},
	{ID: "contactus", Name: "Contact us", Description: "Contact details are available on the official site; no contact submission is made here.", Mode: "external"},
	{ID: "tellcommissioner", Name: "Tell the Commissioner", Description: "Complaint or inquiry submission is external-only and is never submitted by this service.", Mode: "external"},
	{ID: "procurementnotices", Name: "Procurement notices", Description: "Published procurement notices.", Mode: "read"},
	{ID: "services", Name: "Services", Description: "Public descriptions of Department services.", Mode: "read"},
	{ID: "news", Name: "News", Description: "Published news and notices.", Mode: "read"},
	{ID: "articles", Name: "Articles", Description: "Published articles.", Mode: "read"},
	{ID: "evaluationreports", Name: "Evaluation reports", Description: "Published evaluation reports.", Mode: "read"},
	{ID: "pastpapers", Name: "Past papers", Description: "Published past-paper resources.", Mode: "read"},
	{ID: "otherexamresults", Name: "Other examination results", Description: "The official site offers its own search flow; this adapter does not submit searches or return candidate results.", Mode: "external"},
	{ID: "statistics", Name: "Statistics", Description: "Published examination statistics.", Mode: "read"},
	{ID: "applicationcalledexams", Name: "Applications called examinations", Description: "Published examination application notices; application submission is external-only.", Mode: "read"},
	{ID: "resultsreleased", Name: "Results released", Description: "Published announcements of released examination results.", Mode: "read"},
}

// ListSections returns a copy of the fixed official-site section catalog.
func ListSections() []Section { return append([]Section(nil), sections...) }

// Form returns the A2UI browser form with the complete official section catalog.
func Form() []json.RawMessage {
	options := make([]any, 0, len(sections))
	for _, section := range sections {
		options = append(options, map[string]string{"label": section.Name + " · " + section.Mode, "value": section.ID})
	}
	return a2ui.DoenetsServices(options)
}

var byID = func() map[string]Section {
	m := make(map[string]Section, len(sections))
	for _, section := range sections {
		m[section.ID] = section
	}
	return m
}()

var resourceType = map[string]string{
	"examcalendar": "EXCA", "downloads": "DOWN", "procurementnotices": "PRNO",
	"services": "SERV", "news": "NEWS", "articles": "LATART", "evaluationreports": "EVRE",
	"pastpapers": "PAPA", "statistics": "STAT", "applicationcalledexams": "APCE", "resultsreleased": "RERE",
}

// Read returns current public content or an honest notice for lookup and external-only sections.
func (c *Client) Read(ctx context.Context, section, query, language string, limit int) (Content, error) {
	s, ok := byID[section]
	if !ok {
		return Content{}, errors.New("unknown DoE section")
	}
	if len(query) > 200 {
		return Content{}, errors.New("query exceeds 200 bytes")
	}
	if language == "" {
		language = "en"
	}
	if language != "en" && language != "si" && language != "ta" {
		return Content{}, errors.New("language must be en, si or ta")
	}
	if limit == 0 {
		limit = 20
	}
	if limit < 1 || limit > 50 {
		return Content{}, errors.New("limit must be between 1 and 50")
	}
	out := Content{Section: section, Items: []Item{}, FetchedAt: time.Now().UTC()}
	if s.Mode != "read" {
		out.Source = "https://doenets.lk/" + section
		out.Notice = s.Description
		return out, nil
	}
	if section == "gallery" {
		return c.readGallery(ctx, query, language, limit)
	}
	typ, ok := resourceType[section]
	if !ok {
		return Content{}, errors.New("section has no verified read source")
	}
	fetchLimit := limit
	if query != "" {
		fetchLimit = 50
		out.Notice = "Search covers up to 50 published resources returned by this section, not the entire archive."
	}
	endpoint := apiBase + "resources?isEnabled=1&rowCount=" + strconv.Itoa(fetchLimit) + "&type=" + typ
	out.Source = endpoint
	var feed resourceFeed
	fetchedAt, err := c.getJSON(ctx, endpoint, &feed)
	if err != nil {
		return Content{}, err
	}
	out.FetchedAt = fetchedAt
	for _, resource := range feed.Resources {
		title := localized(resource.Title, language)
		summary := localized(resource.Description, language)
		if title == "" {
			continue
		}
		if query != "" && !strings.Contains(strings.ToLower(title+" "+summary), strings.ToLower(query)) {
			continue
		}
		item := Item{Title: cleanText(title), Summary: cleanText(summary), PublishedAt: cleanText(resource.CreatedDate)}
		item.URL = safeContentURL(resource.ReadMoreLink)
		if item.URL == "" {
			for _, link := range resource.Links {
				item.URL = safeContentURL(localized(link.Link, language))
				if item.URL != "" {
					break
				}
			}
		}
		out.Items = append(out.Items, item)
		if len(out.Items) == limit {
			break
		}
	}
	return out, nil
}

type localizedText map[string]json.RawMessage

func (l localizedText) text(lang string) string {
	var s string
	if err := json.Unmarshal(l[lang], &s); err == nil {
		return s
	}
	return ""
}

func localized(l localizedText, lang string) string { return l.text(lang) }

type resourceFeed struct {
	Resources []struct {
		Title        localizedText `json:"title"`
		Description  localizedText `json:"description"`
		ReadMoreLink string        `json:"readMoreLink"`
		CreatedDate  string        `json:"created_date"`
		Links        []struct {
			Link localizedText `json:"link"`
		} `json:"links"`
	} `json:"resources"`
}

func (c *Client) readGallery(ctx context.Context, query, lang string, limit int) (Content, error) {
	out := Content{Section: "gallery", FetchedAt: time.Now().UTC(), Items: []Item{}}
	for _, endpoint := range []string{apiBase + "image_gallery?is_enabled=true", apiBase + "video_gallery?is_enabled=true"} {
		out.Source = endpoint
		var raw json.RawMessage
		fetchedAt, err := c.getJSON(ctx, endpoint, &raw)
		if err != nil {
			return Content{}, err
		}
		if fetchedAt.Before(out.FetchedAt) {
			out.FetchedAt = fetchedAt
		}
		var wrapped struct {
			Data  []map[string]json.RawMessage `json:"data"`
			Items []map[string]json.RawMessage `json:"items"`
		}
		var rows []map[string]json.RawMessage
		if err := json.Unmarshal(raw, &rows); err != nil {
			if err := json.Unmarshal(raw, &wrapped); err != nil {
				return Content{}, errors.New("official gallery response has an unsupported shape")
			}
			rows = wrapped.Data
			if rows == nil {
				rows = wrapped.Items
			}
		}
		for _, row := range rows {
			description := firstLocalized(row, []string{"description"}, lang)
			title := firstLocalized(row, []string{"title", "name", "caption"}, lang)
			if title == "" && description != "" {
				firstLine := strings.Split(strings.TrimSpace(description), "\n")[0]
				title = firstLine
			}
			if title == "" {
				continue
			}
			url := ""
			for _, key := range []string{"image", "coverImage", "url", "video", "thumbnail"} {
				url = safeContentURL(rawString(row[key]))
				if url != "" {
					break
				}
			}
			if query != "" && !strings.Contains(strings.ToLower(title+" "+description), strings.ToLower(query)) {
				continue
			}
			published := rawString(row["createdDate"])
			if published == "" {
				published = rawString(row["created_date"])
			}
			out.Items = append(out.Items, Item{Title: cleanText(title), Summary: cleanText(description), URL: url, PublishedAt: cleanText(published)})
			if len(out.Items) >= limit {
				return out, nil
			}
		}
	}
	return out, nil
}

func firstLocalized(row map[string]json.RawMessage, keys []string, lang string) string {
	for _, key := range keys {
		if text := rawString(row[key]); text != "" {
			return text
		}
		var values localizedText
		if json.Unmarshal(row[key], &values) == nil {
			if text := values.text(lang); text != "" {
				return text
			}
		}
	}
	return ""
}

func rawString(raw json.RawMessage) string { var s string; _ = json.Unmarshal(raw, &s); return s }

var markup = regexp.MustCompile(`<[^>]*>`)
var controls = regexp.MustCompile(`[\x00-\x08\x0b\x0c\x0e-\x1f\x7f]`)

func cleanText(s string) string {
	return strings.Join(strings.Fields(controls.ReplaceAllString(html.UnescapeString(markup.ReplaceAllString(s, " ")), "")), " ")
}

func safeContentURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.ContainsAny(raw, "\\\r\n\t") || strings.HasPrefix(raw, "//") {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	if u.IsAbs() {
		if u.Scheme != "https" || u.Host != officialHost || u.User != nil {
			return ""
		}
		return u.String()
	}
	if !strings.HasPrefix(u.Path, "/") || strings.HasPrefix(u.Path, "//") {
		return ""
	}
	return "https://" + officialHost + u.String()
}

// getJSON reads an official endpoint and reports when its body was retrieved, so
// a cached page keeps its true fetch time. Only valid responses are cached.
func (c *Client) getJSON(ctx context.Context, rawURL string, target any) (time.Time, error) {
	u, err := url.Parse(rawURL)
	if err != nil || u.Scheme != "https" || u.Host != officialHost || !strings.HasPrefix(u.Path, "/cms/api/") {
		return time.Time{}, errors.New("untrusted official endpoint")
	}
	if c.cache != nil {
		if hit, ok := c.cache.Get(rawURL); ok {
			return hit.fetchedAt, json.Unmarshal(hit.body, target)
		}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return time.Time{}, err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return time.Time{}, fmt.Errorf("DoE upstream request failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return time.Time{}, fmt.Errorf("DoE upstream returned HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if err != nil {
		return time.Time{}, fmt.Errorf("DoE upstream body read failed: %w", err)
	}
	if len(body) > maxBody {
		return time.Time{}, errors.New("DoE upstream response exceeded 1 MiB")
	}
	if err := json.Unmarshal(body, target); err != nil {
		return time.Time{}, fmt.Errorf("DoE upstream returned malformed JSON: %w", err)
	}
	now := time.Now().UTC()
	if c.cache != nil {
		c.cache.Set(rawURL, cachedBody{body, now})
	}
	return now, nil
}

// Register installs the DoE read-only HTTP endpoints on mux.
func Register(mux *http.ServeMux) { RegisterWithClient(mux, NewClient(nil)) }

// RegisterWithClient installs the DoE HTTP endpoints using client, primarily for fixture tests.
func RegisterWithClient(mux *http.ServeMux, client *Client) {
	if client == nil {
		client = NewClient(nil)
	}
	mux.HandleFunc("GET /api/doenets/sections", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, ListSections())
	})
	mux.HandleFunc("GET /api/doenets/form", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"a2ui": Form()})
	})
	mux.HandleFunc("GET /api/doenets/content", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		limit := 20
		if raw := q.Get("limit"); raw != "" {
			n, err := strconv.Atoi(raw)
			if err != nil {
				writeError(w, 400, "limit must be an integer")
				return
			}
			limit = n
		}
		result, err := client.Read(r.Context(), q.Get("section"), q.Get("query"), q.Get("language"), limit)
		if err != nil {
			code := 400
			if strings.HasPrefix(err.Error(), "DoE upstream") || strings.Contains(err.Error(), "official response") {
				code = 502
			}
			writeError(w, code, err.Error())
			return
		}
		writeJSON(w, 200, result)
	})
	mux.HandleFunc("GET /api/doenets/file", client.serveFile)
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}
