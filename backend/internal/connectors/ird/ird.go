// Package ird reads public pages of the Inland Revenue Department site
// (www.ird.gov.lk, a SharePoint site): news and notices, tax guides and the due
// dates it publishes. It never logs in; RAMIS e-services stay guidance-only.
package ird

import (
	"context"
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
)

const (
	officialHost = "www.ird.gov.lk"
	maxBody      = 2 << 20
	maxTimeout   = 8 * time.Second
	userAgent    = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
)

// Page paths under /<language>. The site serves the same layout in en, si and ta.
const (
	homePage     = "/sitepages/default.aspx"
	noticesPage  = "/SitePages/News and Notices.aspx"
	dueDatesPage = "/SitePages/UpcomingDueDatesList.aspx"
	calendarPage = "/publications/SitePages/Tax Calendar.aspx"
	quickPage    = "/Downloads/SitePages/Quick Guides.aspx"
)

var officialBase = &url.URL{Scheme: "https", Host: officialHost}

// linkHosts are the hosts a returned link may point to: the public site and the
// RAMIS e-services login pages it links to.
var linkHosts = map[string]bool{officialHost: true, "eservices.ird.gov.lk": true}

// colombo is Sri Lanka time, used only to tell whether a published date has passed.
var colombo = time.FixedZone("Asia/Colombo", 5*3600+1800)

// Client reads the fixed IRD host. Tests point base at an httptest server.
type Client struct {
	http *http.Client
	base *url.URL
	now  func() time.Time
}

// NewClient creates a client for www.ird.gov.lk with a timeout of at most eight
// seconds and redirects allowed only within that host.
func NewClient(client *http.Client) *Client { return newClient(client, officialBase) }

func newClient(client *http.Client, base *url.URL) *Client {
	if client == nil {
		client = &http.Client{}
	}
	copy := *client
	if copy.Timeout <= 0 || copy.Timeout > maxTimeout {
		copy.Timeout = maxTimeout
	}
	copy.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= 3 || req.URL.Scheme != base.Scheme || req.URL.Host != base.Host {
			return errors.New("IRD redirect to another host denied")
		}
		return nil
	}
	return &Client{http: &copy, base: base, now: time.Now}
}

// Request is the public context every tool takes.
type Request struct {
	Query    string `json:"query,omitempty" jsonschema:"optional words to match, such as VAT, PAYE or income tax"`
	Language string `json:"language,omitempty" jsonschema:"en, si or ta; default en"`
	Limit    int    `json:"limit,omitempty" jsonschema:"maximum number of items, 1 to 50"`
}

func (r Request) normalize(defaultLimit int) (Request, error) {
	r.Query = strings.TrimSpace(r.Query)
	if len(r.Query) > 200 {
		return r, errors.New("query must be at most 200 characters")
	}
	if r.Language == "" {
		r.Language = "en"
	}
	if r.Language != "en" && r.Language != "si" && r.Language != "ta" {
		return r, errors.New("language must be en, si or ta")
	}
	if r.Limit == 0 {
		r.Limit = defaultLimit
	}
	if r.Limit < 1 || r.Limit > 50 {
		return r, errors.New("limit must be between 1 and 50")
	}
	return r, nil
}

func (r Request) matches(fields ...string) bool {
	if r.Query == "" {
		return true
	}
	text := strings.ToLower(strings.Join(fields, " "))
	for _, word := range strings.Fields(strings.ToLower(r.Query)) {
		if !strings.Contains(text, word) {
			return false
		}
	}
	return true
}

// Item is one notice, guide or document as the official page lists it.
type Item struct {
	Title    string `json:"title"`
	Category string `json:"category,omitempty"`
	Date     string `json:"date,omitempty"`
	URL      string `json:"url,omitempty"`
}

// Listing is a list of items read from one or more official pages.
type Listing struct {
	Source    string    `json:"source"`
	Language  string    `json:"language"`
	FetchedAt time.Time `json:"fetchedAt"`
	Items     []Item    `json:"items"`
	Notice    string    `json:"notice"`
}

// Deadline is one row of the IRD's due dates list, copied as published.
type Deadline struct {
	Kind        string `json:"kind"`
	Event       string `json:"event"`
	TaxType     string `json:"taxType,omitempty"`
	TaxTypeCode string `json:"taxTypeCode,omitempty"`
	PeriodCode  string `json:"periodCode,omitempty"`
	DueDate     string `json:"dueDate"`
	// Past is true when the published date is before today in Sri Lanka, and
	// absent when the date could not be read.
	Past *bool `json:"past,omitempty"`
}

// Deadlines are the published due dates plus the official tax calendar documents.
type Deadlines struct {
	Source         string     `json:"source"`
	CalendarSource string     `json:"calendarSource"`
	Language       string     `json:"language"`
	FetchedAt      time.Time  `json:"fetchedAt"`
	Deadlines      []Deadline `json:"deadlines"`
	Calendars      []Item     `json:"calendars"`
	Notice         string     `json:"notice"`
}

// Notices lists the latest news and notices, newest first, from the first page
// of the official list.
func (c *Client) Notices(ctx context.Context, in Request) (Listing, error) {
	in, err := in.normalize(10)
	if err != nil {
		return Listing{}, err
	}
	page := officialPage(in.Language, noticesPage)
	doc, err := c.get(ctx, in.Language, noticesPage)
	if err != nil {
		return Listing{}, err
	}
	all, err := parseNotices(doc, page)
	if err != nil {
		return Listing{}, err
	}
	out := Listing{Source: page.String(), Language: in.Language, FetchedAt: c.now().UTC(), Items: []Item{}}
	for _, item := range all {
		if in.matches(item.Category, item.Title) && len(out.Items) < in.Limit {
			out.Items = append(out.Items, item)
		}
	}
	out.Notice = fmt.Sprintf("Latest IRD news and notices as listed on the first page of the official list (%d notices), newest first. Older notices are on the official page.", len(all))
	if len(out.Items) == 0 {
		out.Notice = fmt.Sprintf("None of the latest %d IRD notices matched. Older notices are on the official page.", len(all))
	}
	return out, nil
}

// Guides lists the guides and quick links on the IRD home page and the documents
// on its Quick Guides page.
func (c *Client) Guides(ctx context.Context, in Request) (Listing, error) {
	in, err := in.normalize(30)
	if err != nil {
		return Listing{}, err
	}
	homeDoc, err := c.get(ctx, in.Language, homePage)
	if err != nil {
		return Listing{}, err
	}
	quickDoc, err := c.get(ctx, in.Language, quickPage)
	if err != nil {
		return Listing{}, err
	}
	home, err := parseHomeSections(homeDoc, officialPage(in.Language, homePage))
	if err != nil {
		return Listing{}, err
	}
	quick, err := parseQuickGuides(quickDoc, officialPage(in.Language, quickPage))
	if err != nil {
		return Listing{}, err
	}
	out := Listing{Source: officialPage(in.Language, homePage).String(), Language: in.Language, FetchedAt: c.now().UTC(), Items: []Item{}}
	seen := map[string]bool{}
	for _, item := range append(home, quick...) {
		if item.URL == "" || seen[item.URL] || !in.matches(item.Category, item.Title) || len(out.Items) == in.Limit {
			continue
		}
		seen[item.URL] = true
		out.Items = append(out.Items, item)
	}
	out.Notice = "Guides and quick links as the IRD home page and Quick Guides page list them. Open the official link for the guide itself."
	if len(out.Items) == 0 {
		out.Notice = "No IRD guide on the home page or the Quick Guides page matched. Browse the official site for other publications."
	}
	return out, nil
}

// Deadlines returns the due dates the IRD publishes, exactly as shown, and the
// tax calendar documents. It never calculates a due date.
func (c *Client) Deadlines(ctx context.Context, in Request) (Deadlines, error) {
	in, err := in.normalize(50)
	if err != nil {
		return Deadlines{}, err
	}
	dueDoc, err := c.get(ctx, in.Language, dueDatesPage)
	if err != nil {
		return Deadlines{}, err
	}
	calendarDoc, err := c.get(ctx, in.Language, calendarPage)
	if err != nil {
		return Deadlines{}, err
	}
	rows, err := parseDueDates(dueDoc)
	if err != nil {
		return Deadlines{}, err
	}
	calendars, err := parseCalendars(calendarDoc, officialPage(in.Language, calendarPage))
	if err != nil {
		return Deadlines{}, err
	}
	now := c.now()
	out := Deadlines{
		Source: officialPage(in.Language, dueDatesPage).String(), CalendarSource: officialPage(in.Language, calendarPage).String(),
		Language: in.Language, FetchedAt: now.UTC(), Deadlines: []Deadline{}, Calendars: calendars,
	}
	matched, past := 0, 0
	for _, row := range rows {
		if !in.matches(row.Kind, row.Event, row.TaxType) {
			continue
		}
		matched++
		row.Past = isPast(row.DueDate, now)
		if row.Past != nil && *row.Past {
			past++
		}
		if len(out.Deadlines) < in.Limit {
			out.Deadlines = append(out.Deadlines, row)
		}
	}
	notice := []string{"Due dates are copied exactly as the IRD Upcoming Due Dates page publishes them; GOVAI does not calculate due dates."}
	switch {
	case matched == 0:
		notice = append(notice, "The page lists no due date matching this request.")
	case past == matched:
		notice = append(notice, "Every listed date has already passed, so the page is out of date and publishes no upcoming due date. Do not present these as upcoming.")
	case past > 0:
		notice = append(notice, fmt.Sprintf("%d of the %d listed dates have already passed.", past, matched))
	}
	if len(calendars) == 0 {
		notice = append(notice, "The Tax Calendar page lists no calendar document.")
	} else {
		notice = append(notice, "The tax calendar documents in calendars are the IRD's full published schedule; give the user that link.")
	}
	out.Notice = strings.Join(notice, " ")
	return out, nil
}

func officialPage(language, path string) *url.URL {
	return officialBase.ResolveReference(&url.URL{Path: "/" + language + path})
}

func (c *Client) get(ctx context.Context, language, path string) (string, error) {
	u := *c.base
	u.Path = "/" + language + path
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "text/html")
	resp, err := c.http.Do(req)
	if err != nil {
		return "", fmt.Errorf("IRD site request failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return "", fmt.Errorf("IRD site returned HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if err != nil {
		return "", fmt.Errorf("IRD page read failed: %w", err)
	}
	if len(body) > maxBody {
		return "", errors.New("IRD page exceeded 2 MiB")
	}
	return string(body), nil
}

func layoutError(page string) error {
	return fmt.Errorf("the IRD %s page layout was not recognized, so nothing was read; give the user the official link instead", page)
}

var (
	tagRe     = regexp.MustCompile(`(?s)<[^>]*>`)
	controlRe = regexp.MustCompile(`[\x00-\x08\x0b\x0c\x0e-\x1f\x7f\x{200b}\x{feff}]`)
	anchorRe  = regexp.MustCompile(`(?is)<a\b[^>]*?\bhref\s*=\s*(?:"([^"]*)"|'([^']*)')[^>]*>(.*?)</a>`)
	rowRe     = regexp.MustCompile(`(?is)<tr\b[^>]*>(.*?)</tr>`)
	cellRe    = regexp.MustCompile(`(?is)<td\b[^>]*>(.*?)</td>`)
	newsDate  = regexp.MustCompile(`(?is)<td[^>]*class="td-ntime"[^>]*>(.*?)</td>`)
	homeTitle = regexp.MustCompile(`(?is)<div class="(?:sectionTitleContainerCls[^"]*|ot-title)">(.*?)</div>`)
	quickPart = regexp.MustCompile(`(?is)<h4><i class="fold"></i>(.*?)</h4>(.*?)</table>`)
	yearRe    = regexp.MustCompile(`\b(\d{4})\s*$`)
)

// text turns an HTML fragment into one line of plain text.
func text(fragment string) string {
	return strings.Join(strings.Fields(controlRe.ReplaceAllString(html.UnescapeString(tagRe.ReplaceAllString(fragment, " ")), "")), " ")
}

// officialLink resolves a link from page and keeps it only if it is https on an IRD host.
func officialLink(raw string, page *url.URL) string {
	raw = strings.TrimSpace(html.UnescapeString(raw))
	if raw == "" || strings.HasPrefix(raw, "#") || strings.ContainsAny(raw, "\\\r\n\t") {
		return ""
	}
	ref, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	u := page.ResolveReference(ref)
	u.Host = strings.ToLower(u.Host)
	if u.Scheme != "https" || !linkHosts[u.Host] || u.User != nil {
		return ""
	}
	return u.String()
}

func anchors(fragment string, page *url.URL, category string) []Item {
	var items []Item
	for _, a := range anchorRe.FindAllStringSubmatch(fragment, -1) {
		title := text(a[3])
		link := officialLink(a[1]+a[2], page)
		if title != "" && link != "" {
			items = append(items, Item{Title: title, Category: category, URL: link})
		}
	}
	return items
}

func between(doc, start, end string) (string, bool) {
	_, rest, ok := strings.Cut(doc, start)
	if !ok {
		return "", false
	}
	region, _, ok := strings.Cut(rest, end)
	return region, ok
}

func parseNotices(doc string, page *url.URL) ([]Item, error) {
	region, ok := between(doc, `<table class="news-table">`, `</table>`)
	if !ok {
		return nil, layoutError("news and notices")
	}
	chunks := strings.Split(region, "<h5")
	items := []Item{}
	for _, chunk := range chunks[1:] {
		heading, rest, ok := strings.Cut(chunk, "</h5>")
		if !ok {
			continue
		}
		a := anchorRe.FindStringSubmatch(rest)
		if a == nil {
			continue
		}
		item := Item{Category: text("<h5" + heading), Title: text(a[3]), URL: officialLink(a[1]+a[2], page)}
		if m := newsDate.FindStringSubmatch(rest); m != nil {
			item.Date = text(m[1])
		}
		if item.Title == "" {
			continue
		}
		items = append(items, item)
	}
	if len(chunks) > 1 && len(items) == 0 {
		return nil, layoutError("news and notices")
	}
	return items, nil
}

func parseHomeSections(doc string, page *url.URL) ([]Item, error) {
	_, region, ok := strings.Cut(doc, `class="wrapper bodySectionWPCls"`)
	if !ok {
		return nil, layoutError("home")
	}
	other := strings.Index(region, `class="ot-title"`)
	if other < 0 {
		return nil, layoutError("home")
	}
	end := strings.Index(region[other:], "</table>")
	if end < 0 {
		return nil, layoutError("home")
	}
	region = region[:other+end]
	titles := homeTitle.FindAllStringSubmatchIndex(region, -1)
	var items []Item
	for i, t := range titles {
		stop := len(region)
		if i+1 < len(titles) {
			stop = titles[i+1][0]
		}
		items = append(items, anchors(region[t[1]:stop], page, text(region[t[2]:t[3]]))...)
	}
	if len(items) == 0 {
		return nil, layoutError("home")
	}
	return items, nil
}

func parseQuickGuides(doc string, page *url.URL) ([]Item, error) {
	parts := quickPart.FindAllStringSubmatch(doc, -1)
	var items []Item
	for _, part := range parts {
		items = append(items, anchors(part[2], page, text(part[1]))...)
	}
	if len(items) == 0 {
		return nil, layoutError("quick guides")
	}
	return items, nil
}

func parseDueDates(doc string) ([]Deadline, error) {
	_, region, ok := strings.Cut(doc, `<div class="upcomingDueDatesListWPCls">`)
	if !ok {
		return nil, layoutError("upcoming due dates")
	}
	region, _, _ = strings.Cut(region, `<div class="updated">`)
	sections := strings.Split(region, `<h4 class="sectionHeaderCls">`)
	if len(sections) < 2 {
		return nil, layoutError("upcoming due dates")
	}
	rows := []Deadline{}
	for _, section := range sections[1:] {
		heading, body, _ := strings.Cut(section, "</h4>")
		body, _, _ = strings.Cut(body, "</table>")
		kind := text(heading)
		for _, row := range rowRe.FindAllStringSubmatch(body, -1) {
			cells := cellRe.FindAllStringSubmatch(row[1], -1)
			if len(cells) != 5 {
				continue
			}
			d := Deadline{Kind: kind, Event: text(cells[0][1]), TaxType: text(cells[1][1]), TaxTypeCode: text(cells[2][1]), PeriodCode: text(cells[3][1]), DueDate: text(cells[4][1])}
			if d.Event != "" && d.DueDate != "" {
				rows = append(rows, d)
			}
		}
	}
	return rows, nil
}

func parseCalendars(doc string, page *url.URL) ([]Item, error) {
	region, ok := between(doc, `<table class="in-table doc-table">`, `</table>`)
	if !ok {
		return nil, layoutError("tax calendar")
	}
	items := anchors(region, page, "")
	if items == nil {
		items = []Item{}
	}
	return items, nil
}

// isPast reports whether a published date is before today in Sri Lanka. English
// dates are read in full; Sinhala and Tamil month names are not, so for those
// only a year before the current one counts. Unreadable dates return nil.
func isPast(published string, now time.Time) *bool {
	today := now.In(colombo)
	if d, err := time.ParseInLocation("2 Jan 2006", published, colombo); err == nil {
		past := d.Before(time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, colombo))
		return &past
	}
	if m := yearRe.FindStringSubmatch(published); m != nil {
		if year, err := strconv.Atoi(m[1]); err == nil && year < today.Year() {
			past := true
			return &past
		}
	}
	return nil
}
