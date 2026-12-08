package examoptions

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"
)

const OfficialURL = "https://result.doenets.lk/result/service/examDetails"

var yearLabelPattern = regexp.MustCompile(`^(19|20)[0-9]{2}(\((19|20)[0-9]{2}\))?$`)

type Year struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

type Exam struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Years []Year `json:"years"`
}

type Options struct {
	Source    string    `json:"source"`
	FetchedAt time.Time `json:"fetchedAt"`
	Exams     []Exam    `json:"exams"`
}

// cacheTTL bounds how stale displayed choices may be. Failures are never cached.
const cacheTTL = time.Minute

type Client struct {
	HTTP *http.Client

	mu      sync.Mutex
	cached  Options
	expires time.Time
}

// Cached returns choices fetched within the last minute, fetching when needed.
// Use Fetch for decisions that must see the current official value, such as
// starting a candidate lookup. Callers must not modify the returned slices.
func (c *Client) Cached(ctx context.Context) (Options, error) {
	if c == nil {
		return c.Fetch(ctx)
	}
	if options, ok := c.Peek(); ok {
		return options, nil
	}
	options, err := c.Fetch(ctx)
	if err != nil {
		return Options{}, err
	}
	c.mu.Lock()
	c.cached, c.expires = options, time.Now().Add(cacheTTL)
	c.mu.Unlock()
	return options, nil
}

// Peek returns unexpired cached choices without any network access.
func (c *Client) Peek() (Options, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.cached, time.Now().Before(c.expires)
}

type officialResponse struct {
	ALName string `json:"desAlResult"`
	ALYear string `json:"yearAlResult"`
	OLName string `json:"desOlResult"`
	OLYear string `json:"yearOlResult"`
	G5Name string `json:"desGvResult"`
	G5Year string `json:"yearGvResult"`
}

func (c *Client) Fetch(ctx context.Context) (Options, error) {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, OfficialURL, nil)
	if err != nil {
		return Options{}, err
	}
	client := &http.Client{Timeout: 8 * time.Second, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if req.URL.Scheme != "https" || req.URL.Host != "result.doenets.lk" || req.URL.Path != "/result/service/examDetails" || req.URL.RawQuery != "" || req.URL.Fragment != "" {
			return errors.New("official exam options redirect denied")
		}
		return http.ErrUseLastResponse
	}}
	if c != nil && c.HTTP != nil {
		copy := *c.HTTP
		copy.Timeout = 8 * time.Second
		copy.Jar = nil
		copy.CheckRedirect = func(req *http.Request, via []*http.Request) error {
			if req.URL.Scheme != "https" || req.URL.Host != "result.doenets.lk" || req.URL.Path != "/result/service/examDetails" || req.URL.RawQuery != "" || req.URL.Fragment != "" {
				return errors.New("official exam options redirect denied")
			}
			return http.ErrUseLastResponse
		}
		client = &copy
	}
	resp, err := client.Do(req)
	if err != nil {
		return Options{}, fmt.Errorf("official exam options unavailable: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return Options{}, fmt.Errorf("official exam options returned HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, (64<<10)+1))
	if err != nil {
		return Options{}, fmt.Errorf("official exam options could not be read: %w", err)
	}
	if len(body) > 64<<10 {
		return Options{}, errors.New("official exam options response exceeds 64 KiB")
	}
	var raw officialResponse
	if err := json.Unmarshal(body, &raw); err != nil {
		return Options{}, fmt.Errorf("invalid official exam options: %w", err)
	}
	exams := make([]Exam, 0, 3)
	for _, item := range []struct{ id, name, year string }{{"al", raw.ALName, raw.ALYear}, {"ol", raw.OLName, raw.OLYear}, {"scholarship", raw.G5Name, raw.G5Year}} {
		name, label := item.name, item.year
		if name == "" || name != strings.TrimSpace(name) || len(name) > 200 || label == "" || label != strings.TrimSpace(label) || len(label) > 32 || !yearLabelPattern.MatchString(label) {
			continue
		}
		exams = append(exams, Exam{ID: item.id, Name: name, Years: []Year{{Label: label, Value: label}}})
	}
	if len(exams) == 0 {
		return Options{}, errors.New("official exam options contained no valid offered entries")
	}
	return Options{Source: OfficialURL, FetchedAt: time.Now().UTC(), Exams: exams}, nil
}

func (o Options) Find(id string) (Exam, bool) {
	for _, exam := range o.Exams {
		if exam.ID == id {
			return exam, true
		}
	}
	return Exam{}, false
}

func (o Options) Supports(examID, year string) bool {
	exam, ok := o.Find(examID)
	if !ok {
		return false
	}
	for _, offered := range exam.Years {
		if offered.Value == year {
			return true
		}
	}
	return false
}
