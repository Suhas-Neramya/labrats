// Package drp reads public National Identity Card information from the
// Department for Registration of Persons website (drp.gov.lk): requirements per
// NIC service, other services and downloadable forms. It is read-only and never
// handles an NIC number.
package drp

import (
	"context"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
)

const (
	officialHost = "drp.gov.lk"
	officialBase = "https://" + officialHost
	maxBody      = 1 << 20
	userAgent    = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
	notice       = "Copied from the official DRP website. Fees and rules can change: confirm on the official page before visiting an office."
)

// Client fetches pages from the fixed official host.
type Client struct {
	HTTP *http.Client
	base *url.URL // where pages are fetched; links in results always point at officialBase
}

// NewClient creates a client with an eight-second timeout and a redirect check
// that stays on the official host.
func NewClient(client *http.Client) *Client { return newClientAt(client, officialBase) }

func newClientAt(client *http.Client, base string) *Client {
	u, err := url.Parse(base)
	if err != nil {
		panic(err)
	}
	if client == nil {
		client = &http.Client{}
	}
	c := *client
	c.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= 2 || req.URL.Scheme != u.Scheme || req.URL.Host != u.Host {
			return errors.New("official site redirect denied")
		}
		return nil
	}
	if c.Timeout <= 0 || c.Timeout > 8*time.Second {
		c.Timeout = 8 * time.Second
	}
	return &Client{HTTP: &c, base: u}
}

// NICService is one way of obtaining an NIC, as the site's "Obtaining NIC" page lists it.
type NICService struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

// Section is a headed list of requirements, fees or notes, copied from the page.
type Section struct {
	Heading string   `json:"heading,omitempty"`
	Items   []string `json:"items"`
}

// Link is an official document or page linked from the content.
type Link struct {
	Title string `json:"title"`
	URL   string `json:"url"`
	Group string `json:"group,omitempty"`
}

// Topic is one service with its sections and links.
type Topic struct {
	ID       string    `json:"id,omitempty"`
	Title    string    `json:"title"`
	Sections []Section `json:"sections"`
	Links    []Link    `json:"links,omitempty"`
}

type Page struct {
	Language  string    `json:"language"`
	Source    string    `json:"source"`
	FetchedAt time.Time `json:"fetchedAt"`
	Notice    string    `json:"notice"`
}

type NICServices struct {
	Page
	Services []NICService `json:"services"`
}

type Requirements struct {
	Page
	Topic
}

type OtherServices struct {
	Page
	Services []Topic `json:"services"`
}

type Forms struct {
	Page
	Forms []Link `json:"forms"`
}

// nicPanes maps service IDs to the tab panes of normal.php, in site order.
var nicPanes = []struct{ id, pane string }{
	{"first-time", "v-pills-home"},
	{"lost", "v-pills-profile"},
	{"amendment", "v-pills-operation"},
	{"dual-citizen", "v-pills-development"},
	{"one-day", "v-pills-audit"},
}

// ServiceIDs lists the accepted NIC service IDs.
func ServiceIDs() []string {
	ids := make([]string, 0, len(nicPanes))
	for _, p := range nicPanes {
		ids = append(ids, p.id)
	}
	return ids
}

func checkLanguage(language string) (string, error) {
	switch language {
	case "":
		return "en", nil
	case "en", "si", "ta":
		return language, nil
	}
	return "", fmt.Errorf("language must be en, si or ta")
}

// ListNICServices lists the NIC services on the "Obtaining NIC" page.
func (c *Client) ListNICServices(ctx context.Context, language string) (NICServices, error) {
	page, panes, err := c.nicPage(ctx, language)
	if err != nil {
		return NICServices{}, err
	}
	out := NICServices{Page: page}
	for _, p := range nicPanes {
		out.Services = append(out.Services, NICService{ID: p.id, Title: panes[p.id].Title})
	}
	return out, nil
}

// NICRequirements returns the requirements, fees and issuing rules of one NIC service.
func (c *Client) NICRequirements(ctx context.Context, service, language string) (Requirements, error) {
	service = strings.ToLower(strings.TrimSpace(service))
	if !slices.Contains(ServiceIDs(), service) {
		return Requirements{}, fmt.Errorf("service must be one of: %s", strings.Join(ServiceIDs(), ", "))
	}
	page, panes, err := c.nicPage(ctx, language)
	if err != nil {
		return Requirements{}, err
	}
	return Requirements{Page: page, Topic: panes[service]}, nil
}

func (c *Client) nicPage(ctx context.Context, language string) (Page, map[string]Topic, error) {
	page, body, err := c.fetch(ctx, language, "normal.php")
	if err != nil {
		return Page{}, nil, err
	}
	starts := tabPane.FindAllStringSubmatchIndex(body, -1)
	panes := map[string]Topic{}
	for i, m := range starts {
		end := len(body)
		if i+1 < len(starts) {
			end = starts[i+1][0]
		} else if j := strings.Index(body[m[1]:], "</main>"); j >= 0 {
			end = m[1] + j
		}
		paneID := body[m[2]:m[3]]
		for _, p := range nicPanes {
			if p.pane == paneID {
				topic := topicFrom(parseBlocks(body[m[0]:end], page.Source))
				topic.ID = p.id
				panes[p.id] = topic
			}
		}
	}
	for _, p := range nicPanes {
		if t, ok := panes[p.id]; !ok || t.Title == "" || len(t.Sections) == 0 {
			return Page{}, nil, errors.New("DRP page layout changed: NIC service sections not found")
		}
	}
	return page, panes, nil
}

// OtherServices returns the services on the "Other services" page, such as
// English translation of an NIC and number verification letters.
func (c *Client) OtherServices(ctx context.Context, language string) (OtherServices, error) {
	page, body, err := c.fetch(ctx, language, "other_service.php")
	if err != nil {
		return OtherServices{}, err
	}
	main := mainContent(body)
	starts := collapseButton.FindAllStringIndex(main, -1)
	out := OtherServices{Page: page}
	for i, m := range starts {
		end := len(main)
		if i+1 < len(starts) {
			end = starts[i+1][0]
		}
		if topic := topicFrom(parseBlocks(main[m[0]:end], page.Source)); topic.Title != "" {
			out.Services = append(out.Services, topic)
		}
	}
	if len(out.Services) == 0 {
		return OtherServices{}, errors.New("DRP page layout changed: no services found")
	}
	return out, nil
}

// ListForms returns the downloadable forms, guidelines and acts.
func (c *Client) ListForms(ctx context.Context, language string) (Forms, error) {
	page, body, err := c.fetch(ctx, language, "downloads.php")
	if err != nil {
		return Forms{}, err
	}
	out := Forms{Page: page}
	group := ""
	seen := map[string]bool{}
	for _, b := range parseBlocks(mainContent(body), page.Source) {
		if b.kind == kindTitle {
			group = b.text
			continue
		}
		for _, l := range b.links {
			title := strings.Trim(strings.TrimSpace(b.text), " —")
			if title == "" || seen[l.URL] || !strings.Contains(l.URL, "/assets/") {
				continue
			}
			seen[l.URL] = true
			out.Forms = append(out.Forms, Link{Title: title, URL: l.URL, Group: group})
		}
	}
	if len(out.Forms) == 0 {
		return Forms{}, errors.New("DRP page layout changed: no forms found")
	}
	return out, nil
}

// fetch reads one page of the official site. Source is always the official URL.
func (c *Client) fetch(ctx context.Context, language, file string) (Page, string, error) {
	language, err := checkLanguage(language)
	if err != nil {
		return Page{}, "", err
	}
	path := "/" + language + "/" + file
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base.Scheme+"://"+c.base.Host+path, nil)
	if err != nil {
		return Page{}, "", err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "text/html")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return Page{}, "", errors.New("DRP website is unavailable")
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return Page{}, "", fmt.Errorf("DRP website returned HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if err != nil {
		return Page{}, "", errors.New("DRP website response could not be read")
	}
	if len(body) > maxBody {
		return Page{}, "", errors.New("DRP website response is too large")
	}
	return Page{Language: language, Source: officialBase + path, FetchedAt: time.Now().UTC(), Notice: notice}, string(body), nil
}

var (
	tabPane        = regexp.MustCompile(`<div[^>]*\bid=['"](v-pills-[a-z]+)['"][^>]*\brole=['"]tabpanel['"][^>]*>`)
	collapseButton = regexp.MustCompile(`<button[^>]*\bdata-bs-target=['"]#[^'"]+['"][^>]*>`)
	invisible      = regexp.MustCompile(`(?is)<!--.*?-->|<script\b.*?</script>|<style\b.*?</style>`)
	tag            = regexp.MustCompile(`<(/?)([a-zA-Z][a-zA-Z0-9]*)([^>]*)>`)
	hrefAttr       = regexp.MustCompile(`(?i)\bhref\s*=\s*(?:"([^"]*)"|'([^']*)')`)
	spaces         = regexp.MustCompile(`\s+`)
)

func mainContent(body string) string {
	start := strings.Index(body, "<main")
	if start < 0 {
		return ""
	}
	if end := strings.Index(body[start:], "</main>"); end >= 0 {
		return body[start : start+end]
	}
	return body[start:]
}

type blockKind int

const (
	kindItem blockKind = iota
	kindHeading
	kindTitle
)

type block struct {
	kind  blockKind
	text  string
	links []Link
}

// parseBlocks turns page HTML into text blocks: titles (h5), headings (shaded
// paragraphs, h6 and collapse buttons) and items (list items, table rows,
// paragraphs and line-broken bullets). Links are resolved against the official page.
func parseBlocks(fragment, pageURL string) []block {
	fragment = invisible.ReplaceAllString(fragment, " ")
	var (
		blocks  []block
		buf     strings.Builder
		links   []Link
		kind    = kindItem
		href    string
		linkAt  = -1
		rowCell bool
		inRow   bool
	)
	flush := func(next blockKind) {
		if text := strings.TrimSpace(strings.TrimRight(clean(buf.String()), "—")); text != "" {
			blocks = append(blocks, block{kind: kind, text: text, links: links})
		}
		buf.Reset()
		links, kind, linkAt, rowCell = nil, next, -1, false
	}
	pos := 0
	for _, m := range tag.FindAllStringSubmatchIndex(fragment, -1) {
		buf.WriteString(fragment[pos:m[0]])
		pos = m[1]
		closing := m[3] > m[2]
		name := strings.ToLower(fragment[m[4]:m[5]])
		attrs := fragment[m[6]:m[7]]
		switch name {
		case "h1", "h2", "h3", "h4", "h5":
			if closing {
				flush(kindItem)
			} else {
				flush(kindTitle)
			}
		case "h6", "button":
			if closing {
				flush(kindItem)
			} else {
				flush(kindHeading)
			}
		case "p":
			if inRow {
				break
			}
			if !closing && strings.Contains(strings.ToLower(attrs), "background-color") {
				flush(kindHeading)
			} else if kind == kindHeading && !closing {
				// A paragraph nested in a heading (<h6><p>…) stays part of it.
			} else {
				flush(kindItem)
			}
		case "tr":
			flush(kindItem)
			inRow = !closing
		case "li", "br", "div", "ol", "ul", "table", "tbody", "thead", "section":
			if !inRow {
				flush(kindItem)
			}
		case "td", "th":
			if !closing {
				if rowCell && strings.TrimSpace(buf.String()) != "" {
					buf.WriteString(" — ")
				}
				rowCell = true
			}
		case "a":
			if !closing {
				href, linkAt = "", buf.Len()
				if h := hrefAttr.FindStringSubmatch(attrs); h != nil {
					href = h[1] + h[2]
				}
			} else if linkAt >= 0 {
				if u := officialLink(pageURL, href); u != "" {
					links = append(links, Link{Title: clean(buf.String()[linkAt:]), URL: u})
				}
				linkAt = -1
			}
		}
	}
	buf.WriteString(fragment[pos:])
	flush(kindItem)
	return blocks
}

func clean(s string) string {
	return strings.TrimSpace(spaces.ReplaceAllString(html.UnescapeString(s), " "))
}

// officialLink resolves href against the page and keeps it only when it stays
// on the official host.
func officialLink(pageURL, href string) string {
	href = strings.TrimSpace(strings.ReplaceAll(html.UnescapeString(href), `\`, "/"))
	if href == "" || strings.HasPrefix(href, "#") {
		return ""
	}
	base, err := url.Parse(pageURL)
	if err != nil {
		return ""
	}
	ref, err := url.Parse(strings.ReplaceAll(href, " ", "%20"))
	if err != nil {
		return ""
	}
	u := base.ResolveReference(ref)
	if u.Scheme != "https" || u.Host != officialHost {
		return ""
	}
	u.Fragment = ""
	return u.String()
}

// topicFrom groups blocks: the first block is the title, headings open sections
// and items fill them. Links are collected once each.
func topicFrom(blocks []block) Topic {
	var t Topic
	seen := map[string]bool{}
	for i, b := range blocks {
		for _, l := range b.links {
			if !seen[l.URL] {
				seen[l.URL] = true
				if l.Title == "" {
					l.Title = b.text
				}
				t.Links = append(t.Links, l)
			}
		}
		switch {
		case i == 0:
			t.Title = b.text
		case b.kind != kindItem:
			t.Sections = append(t.Sections, Section{Heading: b.text})
		default:
			if len(t.Sections) == 0 {
				t.Sections = append(t.Sections, Section{})
			}
			last := &t.Sections[len(t.Sections)-1]
			last.Items = append(last.Items, b.text)
		}
	}
	t.Sections = slices.DeleteFunc(t.Sections, func(s Section) bool { return len(s.Items) == 0 })
	return t
}
