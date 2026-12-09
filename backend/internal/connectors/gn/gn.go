// Package gn reads the Ministry of Home Affairs officer information portal:
// the Grama Niladhari officer and contact numbers for a GN division. It is
// read-only, takes only public place names, and never handles personal values.
package gn

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode"
)

const (
	officialBase = "http://moha.gov.lk:8090"
	formPath     = "/gndata/gn_admin/views/gninfo.php"
	fetchPath    = "/gndata/gn_admin/views/fetch.php"
	searchPath   = "/gndata/gn_admin/views/gn_info_search.php"
	// FinderURL is the public finder page, the source of every result.
	FinderURL = officialBase + "/officerinfo/"
	maxBody   = 1 << 20
	maxField  = 100
	userAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
	notice    = "Copied from the Ministry of Home Affairs officer portal. Contact details can be out of date: confirm with the Divisional Secretariat. The portal is served over plain HTTP, so check numbers on an official page before relying on them."
)

// Client fetches pages from the fixed official host. The portal only serves
// plain HTTP, so the data it returns is public place names and officer contacts.
type Client struct {
	HTTP *http.Client
	base *url.URL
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

// Option is one entry of an official drop-down.
type Option struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Officer is one row of the official table.
type Officer struct {
	GNDivision  string `json:"gnDivision"`
	Name        string `json:"name"`
	HomePhone   string `json:"homePhone,omitempty"`
	MobilePhone string `json:"mobilePhone,omitempty"`
}

// Page is the provenance of a result.
type Page struct {
	Source    string    `json:"source"`
	FetchedAt time.Time `json:"fetchedAt"`
	Notice    string    `json:"notice"`
}

// Districts is the official district list.
type Districts struct {
	Page
	Districts []Option `json:"districts"`
}

// Divisions is the Divisional Secretariats of one district.
type Divisions struct {
	Page
	District  string   `json:"district"`
	Divisions []Option `json:"divisionalSecretariats"`
}

// Officers is the officer table of one Divisional Secretariat.
type Officers struct {
	Page
	District              string    `json:"district"`
	DivisionalSecretariat string    `json:"divisionalSecretariat"`
	Officers              []Officer `json:"officers"`
}

var (
	optionRe = regexp.MustCompile(`(?is)<option\b[^>]*?\bvalue=["']?(\d+)["']?[^>]*>(.*?)</option>`)
	tbodyRe  = regexp.MustCompile(`(?is)<tbody\b[^>]*>(.*?)</tbody>`)
	rowRe    = regexp.MustCompile(`(?is)<tr\b[^>]*>(.*?)</tr>`)
	cellRe   = regexp.MustCompile(`(?is)<td[^>]*>(.*?)</td>`)
	tagRe    = regexp.MustCompile(`<[^>]*>`)
)

// text turns a table cell into plain text. Upstream text reaches the model, so
// markup left after unescaping is dropped and the length is capped.
func text(s string) string {
	s = html.UnescapeString(tagRe.ReplaceAllString(s, " "))
	s = strings.Map(func(r rune) rune {
		if r == '<' || r == '>' || unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > maxField {
		s = string(r[:maxField])
	}
	return s
}

func norm(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), " ")) }

func parseOptions(body string) []Option {
	var out []Option
	for _, m := range optionRe.FindAllStringSubmatch(body, -1) {
		if name := text(m[2]); name != "" {
			out = append(out, Option{ID: m[1], Name: name})
		}
	}
	return out
}

// find resolves a place name against an official option list, ignoring case
// and spacing. It never guesses: no exact match is an error.
func find(options []Option, name, what string) (Option, error) {
	want := norm(name)
	if want == "" {
		return Option{}, fmt.Errorf("%s is required", what)
	}
	for _, o := range options {
		if strings.ToLower(o.Name) == want {
			return o, nil
		}
	}
	return Option{}, fmt.Errorf("%s %q is not in the official list; list the options first and copy the name exactly", what, name)
}

// ListDistricts reads the district drop-down of the official form.
func (c *Client) ListDistricts(ctx context.Context) (Districts, error) {
	page, body, err := c.do(ctx, http.MethodGet, formPath, nil)
	if err != nil {
		return Districts{}, err
	}
	opts := districtOptions(body)
	if len(opts) == 0 {
		return Districts{}, errors.New("GN portal layout changed: no districts found")
	}
	return Districts{Page: page, Districts: opts}, nil
}

// districtOptions keeps the options of the district select only.
func districtOptions(form string) []Option {
	_, rest, ok := strings.Cut(form, `id="district"`)
	if !ok {
		return nil
	}
	sel, _, _ := strings.Cut(rest, "</select>")
	return parseOptions(sel)
}

// ListDivisions lists the Divisional Secretariats of a district.
func (c *Client) ListDivisions(ctx context.Context, district string) (Divisions, error) {
	d, err := c.district(ctx, district)
	if err != nil {
		return Divisions{}, err
	}
	return c.divisions(ctx, d)
}

func (c *Client) divisions(ctx context.Context, d Option) (Divisions, error) {
	page, body, err := c.do(ctx, http.MethodPost, fetchPath, url.Values{"action": {"district"}, "query": {d.ID}})
	if err != nil {
		return Divisions{}, err
	}
	opts := parseOptions(body)
	if len(opts) == 0 {
		return Divisions{}, fmt.Errorf("the official portal lists no Divisional Secretariats for %s", d.Name)
	}
	return Divisions{Page: page, District: d.Name, Divisions: opts}, nil
}

// FindOfficers returns the Grama Niladhari officers of a Divisional Secretariat,
// narrowed to one GN division when gnDivision is given (case-insensitive
// substring, so "Aluthkade" finds both Aluthkade East and West).
func (c *Client) FindOfficers(ctx context.Context, district, ds, gnDivision string) (Officers, error) {
	d, err := c.district(ctx, district)
	if err != nil {
		return Officers{}, err
	}
	divs, err := c.divisions(ctx, d)
	if err != nil {
		return Officers{}, err
	}
	s, err := find(divs.Divisions, ds, "Divisional Secretariat")
	if err != nil {
		return Officers{}, err
	}
	q := url.Values{"ds": {b64(s.ID)}, "district": {b64(d.ID)}}
	page, body, err := c.do(ctx, http.MethodGet, searchPath+"?"+q.Encode(), nil)
	if err != nil {
		return Officers{}, err
	}
	all, err := parseOfficers(body)
	if err != nil {
		return Officers{}, err
	}
	out := Officers{Page: page, District: d.Name, DivisionalSecretariat: s.Name}
	want := norm(gnDivision)
	for _, o := range all {
		if want == "" || strings.Contains(strings.ToLower(o.GNDivision), want) {
			out.Officers = append(out.Officers, o)
		}
	}
	if len(out.Officers) == 0 {
		if want != "" {
			return Officers{}, fmt.Errorf("no GN division matching %q in %s; call again without gn_division to see every division", gnDivision, s.Name)
		}
		return Officers{}, fmt.Errorf("the official portal lists no officers for %s", s.Name)
	}
	return out, nil
}

func (c *Client) district(ctx context.Context, name string) (Option, error) {
	ds, err := c.ListDistricts(ctx)
	if err != nil {
		return Option{}, err
	}
	return find(ds.Districts, name, "district")
}

func b64(id string) string { return base64.StdEncoding.EncodeToString([]byte(id)) }

// parseOfficers reads the result table: no, district, DS, GN division, name,
// home phone, personal phone.
func parseOfficers(body string) ([]Officer, error) {
	m := tbodyRe.FindStringSubmatch(body)
	if m == nil {
		return nil, errors.New("GN portal layout changed: officer table not found")
	}
	var out []Officer
	for _, r := range rowRe.FindAllStringSubmatch(m[1], -1) {
		cells := cellRe.FindAllStringSubmatch(r[1], -1)
		if len(cells) < 7 {
			return nil, errors.New("GN portal layout changed: unexpected officer row")
		}
		o := Officer{GNDivision: text(cells[3][1]), Name: text(cells[4][1]), HomePhone: text(cells[5][1]), MobilePhone: text(cells[6][1])}
		if o.GNDivision != "" {
			out = append(out, o)
		}
	}
	return out, nil
}

// do reads one official page. Source is always the public finder URL.
func (c *Client) do(ctx context.Context, method, path string, form url.Values) (Page, string, error) {
	var body io.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base.Scheme+"://"+c.base.Host+path, body)
	if err != nil {
		return Page{}, "", err
	}
	req.Header.Set("User-Agent", userAgent)
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return Page{}, "", errors.New("the GN officer portal is not reachable right now")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return Page{}, "", fmt.Errorf("the GN officer portal answered HTTP %d", resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if err != nil {
		return Page{}, "", errors.New("the GN officer portal response could not be read")
	}
	if len(raw) > maxBody {
		return Page{}, "", errors.New("the GN officer portal response is too large")
	}
	return Page{Source: FinderURL, FetchedAt: time.Now().UTC(), Notice: notice}, string(raw), nil
}
