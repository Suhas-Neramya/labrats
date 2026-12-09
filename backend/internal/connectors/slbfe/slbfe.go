// Package slbfe searches the Sri Lanka Bureau of Foreign Employment's public
// register of licensed foreign employment agencies
// (applications.slbfe.lk/feb/la). It sends only public search criteria and never
// logs in; migrant worker registration and complaints stay guidance-only.
package slbfe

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
	officialBase = "https://applications.slbfe.lk"
	searchPath   = "/feb/la/la_details.asp"
	maxBody      = 8 << 20 // the register lists about 7 MB when every agency matches
	maxTimeout   = 8 * time.Second
	userAgent    = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
	maxField     = 300
)

// districts maps the district names on the official form to the codes it submits.
var districts = map[string]string{
	"COLOMBO": "A", "GAMPAHA": "B", "KALUTARA": "C", "KANDY": "D", "MATALE": "E",
	"NUWARA ELIYA": "F", "GALLE": "G", "MATARA": "H", "HAMBANTOTA": "I", "JAFFNA": "J",
	"MANNAR": "K", "VAVUNIYA": "L", "MULLAITIVU": "M", "BATTICALOA": "N", "AMPARA": "O",
	"TRINCOMALEE": "P", "KURUNEGALA": "Q", "PUTTALAM": "R", "ANURADHAPURA": "S",
	"POLONNARUWA": "T", "BADULLA": "U", "MONARAGALA": "V", "RATNAPURA": "W",
	"KEGALLE": "X", "KILINOCHCHI": "Y",
}

// colombo is Sri Lanka time, used only to tell whether a published date has passed.
var colombo = time.FixedZone("Asia/Colombo", 5*3600+1800)

// Client reads the fixed SLBFE host. Tests point base at an httptest server.
type Client struct {
	http *http.Client
	base *url.URL
	now  func() time.Time
}

// NewClient creates a client for applications.slbfe.lk with a timeout of at most
// eight seconds and redirects allowed only within that host.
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
	if c.Timeout <= 0 || c.Timeout > maxTimeout {
		c.Timeout = maxTimeout
	}
	c.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= 2 || req.URL.Scheme != u.Scheme || req.URL.Host != u.Host {
			return errors.New("SLBFE redirect to another host denied")
		}
		return nil
	}
	return &Client{http: &c, base: u, now: time.Now}
}

// Search is the public criteria of the official form. Exactly one is used, as on
// the form.
type Search struct {
	LicenceNumber string `json:"licence_number,omitempty" jsonschema:"labour licence number, 1 to 4 digits, such as 1259"`
	Name          string `json:"name,omitempty" jsonschema:"any part of the agency name, at least 3 characters"`
	Address       string `json:"address,omitempty" jsonschema:"any part of the agency address, such as a town, at least 3 characters"`
	District      string `json:"district,omitempty" jsonschema:"district the agency is located in, such as Kandy"`
	Limit         int    `json:"limit,omitempty" jsonschema:"maximum agencies to return, 1 to 25; default 10"`
}

var licenceRe = regexp.MustCompile(`^\d{1,4}$`)

// form validates the criteria and returns the fields the official form submits.
func (s Search) form() (url.Values, string, error) {
	var set []string
	v := url.Values{}
	if x := strings.TrimSpace(s.LicenceNumber); x != "" {
		if !licenceRe.MatchString(x) {
			return nil, "", errors.New("licence_number must be 1 to 4 digits")
		}
		set = append(set, "licence_number")
		v.Set("an", x)
		v.Set("Search", "Search")
	}
	for _, f := range []struct{ key, field, value string }{{"agency", "name", s.Name}, {"address", "address", s.Address}} {
		if x := strings.TrimSpace(f.value); x != "" {
			if n := len([]rune(x)); n < 3 || n > 100 {
				return nil, "", fmt.Errorf("%s must be 3 to 100 characters", f.field)
			}
			set = append(set, f.field)
			v.Set(f.key, x)
			v.Set("Search", "Search")
		}
	}
	if x := strings.TrimSpace(s.District); x != "" {
		code, ok := districts[strings.ToUpper(strings.Join(strings.Fields(x), " "))]
		if !ok {
			return nil, "", errors.New("district must be one of the 25 districts on the official form, such as Colombo or Kandy")
		}
		set = append(set, "district")
		v.Set("District", code)
		v.Set("Search223", "Search")
	}
	if len(set) != 1 {
		return nil, "", errors.New("give exactly one of licence_number, name, address or district")
	}
	if s.Limit < 0 || s.Limit > 25 {
		return nil, "", errors.New("limit must be between 1 and 25")
	}
	return v, set[0], nil
}

// Agency is one register entry, copied as published.
type Agency struct {
	Name          string `json:"name"`
	LicenceNumber string `json:"licenceNumber"`
	Licensee      string `json:"licensee,omitempty"`
	Address       string `json:"address,omitempty"`
	Telephone     string `json:"telephone,omitempty"`
	Fax           string `json:"fax,omitempty"`
	Email         string `json:"email,omitempty"`
	// ValidUpto is the licence expiry date as published, such as 24-September-2027.
	ValidUpto string `json:"validUpto"`
	// Status is "valid" when the published date has not passed, "renewal_pending"
	// when the register marks the licence as pending renewal, and "expired" when the
	// date has passed and no renewal is shown.
	Status string `json:"status"`
}

// Result is the register's answer to one search.
type Result struct {
	Source   string    `json:"source"`
	Searched string    `json:"searched"`
	Found    int       `json:"found"`
	Agencies []Agency  `json:"agencies"`
	Fetched  time.Time `json:"fetchedAt"`
	Notice   string    `json:"notice"`
}

// SearchAgencies runs one search on the official register.
func (c *Client) SearchAgencies(ctx context.Context, in Search) (Result, error) {
	form, field, err := in.form()
	if err != nil {
		return Result{}, err
	}
	limit := in.Limit
	if limit == 0 {
		limit = 10
	}
	page, err := c.post(ctx, form)
	if err != nil {
		return Result{}, err
	}
	all, err := parse(page, c.now())
	if err != nil {
		return Result{}, err
	}
	out := Result{Source: officialBase + "/feb/la/la_main.asp?&LID=1", Searched: field, Found: len(all), Fetched: c.now().UTC(), Agencies: []Agency{}}
	if len(all) > limit {
		all = all[:limit]
	}
	out.Agencies = append(out.Agencies, all...)
	switch {
	case out.Found == 0:
		out.Notice = "The official register has no agency for this search. That does not prove an agency is unlicensed, because names can be spelled differently: try another part of the name or the licence number, and tell the user to confirm with SLBFE if in doubt."
	case out.Found > len(out.Agencies):
		out.Notice = fmt.Sprintf("Showing %d of %d agencies the register lists for this search; narrow the search to see the rest. Only a status of valid means the licence is current; renewal_pending and expired do not.", len(out.Agencies), out.Found)
	default:
		out.Notice = "Only a status of valid means the licence is current; renewal_pending and expired do not. Confirm with SLBFE before the user pays any agency."
	}
	return out, nil
}

func (c *Client) post(ctx context.Context, form url.Values) (string, error) {
	u := *c.base
	u.Path = searchPath
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u.String(), strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "text/html")
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := c.http.Do(req)
	if err != nil {
		return "", fmt.Errorf("SLBFE register request failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return "", fmt.Errorf("SLBFE register returned HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if err != nil {
		return "", fmt.Errorf("SLBFE register read failed: %w", err)
	}
	if len(body) > maxBody {
		return "", errors.New("SLBFE register answer exceeded 8 MiB")
	}
	// The register is ISO-8859-1: each byte is one rune.
	runes := make([]rune, len(body))
	for i, b := range body {
		runes[i] = rune(b)
	}
	return string(runes), nil
}

var (
	tagRe       = regexp.MustCompile(`(?s)<[^>]*>`)
	controlRe   = regexp.MustCompile(`[\x00-\x08\x0b\x0c\x0e-\x1f\x7f\x{200b}\x{feff}]`)
	cardRe      = regexp.MustCompile(`bgcolor="#ECECDB"[^>]*>`)
	licenceNoRe = regexp.MustCompile(`^\(Labour Licence No\s*:\s*(\d+)\s*\)`)
	validRe     = regexp.MustCompile(`Valid upto\s*:\s*(\d{1,2}-[A-Za-z]+-\d{4})`)
	foundRe     = regexp.MustCompile(`\[\s*(\d+) Agencies found`)
	nonValueRe  = regexp.MustCompile(`^[-*\s]*$`)
)

// text turns an HTML fragment into one line of plain text.
func text(fragment string) string {
	return strings.Join(strings.Fields(controlRe.ReplaceAllString(html.UnescapeString(tagRe.ReplaceAllString(fragment, " ")), "")), " ")
}

// between returns the text after start and before the first of ends that follows.
func between(s, start string, ends ...string) string {
	_, rest, ok := strings.Cut(s, start)
	if !ok {
		return ""
	}
	cut := len(rest)
	for _, e := range ends {
		if i := strings.Index(rest, e); i >= 0 && i < cut {
			cut = i
		}
	}
	v := strings.TrimSpace(rest[:cut])
	if nonValueRe.MatchString(v) {
		return ""
	}
	if r := []rune(v); len(r) > maxField {
		v = string(r[:maxField])
	}
	return v
}

// parse reads the agency cards of a la_details.asp page. A page with no cards and
// no "not found" message is a layout the connector does not know, so it errors.
func parse(page string, now time.Time) ([]Agency, error) {
	if strings.Contains(page, "All agencies,") {
		return nil, errors.New("the SLBFE register ignored the search and listed every agency, so nothing was read; give the user the official link instead")
	}
	parts := cardRe.Split(page, -1)
	var out []Agency
	for _, part := range parts[1:] {
		a, ok := parseCard(part, now)
		if !ok {
			return nil, layoutError()
		}
		out = append(out, a)
	}
	if len(out) == 0 {
		if strings.Contains(text(page), "Your request not found") {
			return nil, nil
		}
		return nil, layoutError()
	}
	if m := foundRe.FindStringSubmatch(page); m != nil {
		if n, _ := strconv.Atoi(m[1]); n != len(out) {
			return nil, layoutError()
		}
	}
	return out, nil
}

func layoutError() error {
	return errors.New("the SLBFE register page layout was not recognized, so nothing was read; give the user the official link instead")
}

func parseCard(part string, now time.Time) (Agency, bool) {
	// The card ends at the next nested table; the name is the heading cell.
	name, rest, ok := strings.Cut(part, "</td>")
	if !ok {
		return Agency{}, false
	}
	body := text(rest)
	m := licenceNoRe.FindStringSubmatch(body)
	v := validRe.FindStringSubmatch(body)
	if m == nil || v == nil || text(name) == "" {
		return Agency{}, false
	}
	a := Agency{
		Name:          cap300(text(name)),
		LicenceNumber: m[1],
		Licensee:      between(body, "Licencee:", " Address:"),
		Address:       between(body, "Address:", " Telephone"),
		Telephone:     between(body, "Telephone :", " Fax:"),
		Fax:           between(body, "Fax:", " Email"),
		Email:         between(body, "Email :", " Valid upto"),
		ValidUpto:     v[1],
	}
	a.Status = status(v[1], strings.Contains(body, "Pending Processing for Renewal"), now)
	return a, true
}

func cap300(s string) string {
	if r := []rune(s); len(r) > maxField {
		return string(r[:maxField])
	}
	return s
}

func status(validUpto string, renewalPending bool, now time.Time) string {
	if renewalPending {
		return "renewal_pending"
	}
	d, err := time.ParseInLocation("2-January-2006", validUpto, colombo)
	if err != nil {
		return "expired" // an unreadable date is never reported as valid
	}
	today := now.In(colombo)
	end := time.Date(d.Year(), d.Month(), d.Day(), 23, 59, 59, 0, colombo)
	if today.After(end) {
		return "expired"
	}
	return "valid"
}
