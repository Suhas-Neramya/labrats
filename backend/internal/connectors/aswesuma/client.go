// Package aswesuma checks a household's Aswesuma status on the Welfare
// Benefits Board portal with plain HTTP: GET the search form for the CSRF
// token and session cookie, then POST one search in the same cookie jar.
package aswesuma

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"regexp"
	"strings"
	"time"
)

const (
	officialHost = "iwms.wbb.gov.lk"
	searchPath   = "/household/search"
	maxBody      = 1 << 20
	userAgent    = "Mozilla/5.0 (Windows NT 10.0; Win64; x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0 Safari/537.36"
)

var (
	// ErrUnavailable: the portal answered 429/5xx, timed out or was unreachable.
	ErrUnavailable = errors.New("the Aswesuma portal is unavailable right now")
	// ErrPageChanged: the portal no longer looks like the page this adapter reads.
	// We report it rather than guess.
	ErrPageChanged = errors.New("the Aswesuma portal page changed and could not be read")
)

type Client struct {
	HTTP    *http.Client
	baseURL string // overridden by tests only
}

func NewClient(client *http.Client) *Client {
	if client == nil {
		client = &http.Client{}
	}
	c := *client
	c.Jar = nil
	if c.Timeout <= 0 || c.Timeout > 10*time.Second {
		c.Timeout = 10 * time.Second
	}
	c.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= 2 || req.URL.Scheme != "https" || req.URL.Host != officialHost {
			return errors.New("official site redirect denied")
		}
		return nil
	}
	return &Client{HTTP: &c, baseURL: "https://" + officialHost}
}

var tokenRE = regexp.MustCompile(`(?is)<form[^>]*action="[^"]*/household/search"[^>]*>.*?name="_token"\s+value="([^"]+)"`)

// Search runs one lookup. lookupBy is "nic" or "ref"; value is already
// validated and unmasked. Errors never contain value.
func (c *Client) Search(ctx context.Context, lookupBy, value string) (Outcome, error) {
	if lookupBy != "nic" && lookupBy != "ref" {
		return Outcome{}, errors.New("unsupported lookup type")
	}
	jar, err := cookiejar.New(nil)
	if err != nil {
		return Outcome{}, err
	}
	hc := *c.HTTP
	hc.Jar = jar

	form, err := c.do(ctx, &hc, http.MethodGet, nil)
	if err != nil {
		return Outcome{}, err
	}
	m := tokenRE.FindSubmatch(form)
	if m == nil {
		return Outcome{}, ErrPageChanged
	}
	body := url.Values{"_token": {string(m[1])}, "type": {lookupBy}, "search": {value}, "action": {"search"}}
	page, err := c.do(ctx, &hc, http.MethodPost, strings.NewReader(body.Encode()))
	if err != nil {
		return Outcome{}, err
	}
	return parseResult(page)
}

func (c *Client) do(ctx context.Context, hc *http.Client, method string, body io.Reader) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+searchPath, body)
	if err != nil {
		return nil, ErrUnavailable
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "text/html")
	if method == http.MethodPost {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Referer", c.baseURL+searchPath)
	}
	resp, err := hc.Do(req)
	if err != nil {
		return nil, ErrUnavailable
	}
	defer resp.Body.Close()
	// 419 is Laravel's expired CSRF/session; a fresh jar per search makes it a page problem.
	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
		return nil, ErrUnavailable
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%w (status %d)", ErrPageChanged, resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if err != nil {
		return nil, ErrUnavailable
	}
	if len(data) > maxBody {
		return nil, ErrPageChanged
	}
	return data, nil
}
