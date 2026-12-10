package masking

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"time"
	"unicode/utf8"
)

// DefaultSidecarTimeout bounds one call to the local models. Past it the message is refused.
const DefaultSidecarTimeout = 8 * time.Second

const maxSidecarReply = 4 << 20

// Sidecar calls the local PII model service (pii-sidecar/server.py): the gate on /gate and the extractor on /extract.
// The address is fixed configuration, never something a tool or the model chooses.
type Sidecar struct {
	base    string
	timeout time.Duration
	client  *http.Client
}

var (
	_ Gate      = (*Sidecar)(nil)
	_ Extractor = (*Sidecar)(nil)
)

// NewSidecar checks the base URL and builds a client that never follows redirects.
func NewSidecar(baseURL string, timeout time.Duration) (*Sidecar, error) {
	u, err := url.Parse(baseURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, errors.New("PII_SIDECAR_URL must be an http(s) URL")
	}
	if timeout <= 0 {
		timeout = DefaultSidecarTimeout
	}
	return &Sidecar{
		base:    u.Scheme + "://" + u.Host,
		timeout: timeout,
		client: &http.Client{
			// No proxy: the text must go to the sidecar and nowhere else, whatever HTTP_PROXY says.
			Transport:     &http.Transport{Proxy: nil},
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}, nil
}

func (s *Sidecar) post(ctx context.Context, path, text string, into any) error {
	ctx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()
	body, err := json.Marshal(map[string]string{"text": text})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.base+path, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := s.client.Do(req)
	if err != nil {
		return fmt.Errorf("pii sidecar %s: %w", path, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("pii sidecar %s: status %d", path, resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxSidecarReply+1))
	if err != nil || len(raw) > maxSidecarReply {
		return fmt.Errorf("pii sidecar %s: unreadable reply", path)
	}
	if err := json.Unmarshal(raw, into); err != nil {
		return fmt.Errorf("pii sidecar %s: unreadable reply", path)
	}
	return nil
}

// Score implements Gate.
func (s *Sidecar) Score(ctx context.Context, text string) (float64, error) {
	var r struct {
		Score *float64 `json:"score"`
	}
	if err := s.post(ctx, "/gate", text, &r); err != nil {
		return 0, err
	}
	if r.Score == nil || math.IsNaN(*r.Score) || *r.Score < 0 || *r.Score > 1 {
		return 0, errors.New("pii sidecar /gate: no valid score")
	}
	return *r.Score, nil
}

// Extract implements Extractor. The service counts offsets in code points; Span offsets are bytes.
func (s *Sidecar) Extract(ctx context.Context, text string) ([]Span, error) {
	var r struct {
		Spans *[]struct {
			Start int    `json:"start"`
			End   int    `json:"end"`
			Label string `json:"label"`
		} `json:"spans"`
	}
	if err := s.post(ctx, "/extract", text, &r); err != nil {
		return nil, err
	}
	if r.Spans == nil {
		return nil, errors.New("pii sidecar /extract: no spans field")
	}
	byteAt := make([]int, 0, utf8.RuneCountInString(text)+1)
	for i := range text {
		byteAt = append(byteAt, i)
	}
	byteAt = append(byteAt, len(text))
	out := make([]Span, 0, len(*r.Spans))
	for _, sp := range *r.Spans {
		if sp.Start < 0 || sp.End >= len(byteAt) || sp.Start >= sp.End {
			return nil, errors.New("pii sidecar /extract: span outside the text")
		}
		out = append(out, Span{Start: byteAt[sp.Start], End: byteAt[sp.End], Label: sp.Label})
	}
	return out, nil
}
