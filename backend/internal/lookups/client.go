package lookups

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"

	"gov-ai/backend/internal/a2ui"
	"gov-ai/backend/internal/examoptions"
)

type Request struct {
	Exam        string `json:"exam"`
	Year        string `json:"year"`
	IndexNumber string `json:"indexNumber"`
}
type Subject struct {
	Subject string `json:"subject"`
	Grade   string `json:"grade"`
}
type Result struct {
	Exam          string    `json:"exam"`
	Year          string    `json:"year"`
	Subjects      []Subject `json:"subjects"`
	CandidateName string    `json:"candidateName,omitempty"`
	Details       string    `json:"details,omitempty"`
}
type Lookup struct {
	ID           string            `json:"id"`
	Status       string            `json:"status"`
	Message      string            `json:"message,omitempty"`
	Result       *Result           `json:"result,omitempty"`
	A2UI         []json.RawMessage `json:"a2ui,omitempty"`
	Verification *Captcha          `json:"verification,omitempty"`
}

// WithResultSurface decorates an HTTP lookup response using only a verified
// complete result. Worker supplied surfaces are discarded; oversized display
// data remains available through Result without an A2UI surface.
func (l Lookup) WithResultSurface() Lookup { return l.WithComposedSurface(nil) }

// WithComposedSurface is WithResultSurface for a lookup whose agent composed a
// layout. The layout is bound to the verified result here, on the server. If
// binding fails, the standard layout is used.
func (l Lookup) WithComposedSurface(layout *a2ui.Layout) Lookup {
	l.A2UI = nil
	if l.Status != "complete" || l.Result == nil {
		return l
	}
	data := a2ui.ResultData{
		Exam: l.Result.Exam, Year: l.Result.Year,
		CandidateName: l.Result.CandidateName, Details: l.Result.Details,
		Subjects: make([]a2ui.ResultSubject, 0, len(l.Result.Subjects)),
	}
	for _, subject := range l.Result.Subjects {
		data.Subjects = append(data.Subjects, a2ui.ResultSubject{Subject: subject.Subject, Grade: subject.Grade})
	}
	if layout != nil {
		if messages, err := layout.Bind(data); err == nil {
			l.A2UI = messages
			return l
		}
	}
	l.A2UI, _ = a2ui.ExamResult(data)
	return l
}

type Captcha struct {
	Type    string `json:"type"`
	SiteKey string `json:"siteKey"`
}
type Verification struct {
	Image      string `json:"image"`
	Width      int    `json:"width"`
	Height     int    `json:"height"`
	ViewportID string `json:"viewportId"`
}
type Input struct {
	Type       string `json:"type"`
	X          int    `json:"x,omitempty"`
	Y          int    `json:"y,omitempty"`
	Key        string `json:"key,omitempty"`
	Text       string `json:"text,omitempty"`
	ViewportID string `json:"viewportId,omitempty"`
}

type Client struct {
	BaseURL string
	HTTP    *http.Client
	Options *examoptions.Client
	native  *nativeService
}

var idPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{16,128}$`)
var indexPattern = regexp.MustCompile(`^[0-9]{7,8}$`)
var examPattern = regexp.MustCompile(`^(al|ol|scholarship)$`)
var yearPattern = regexp.MustCompile(`^(19|20)[0-9]{2}(\((19|20)[0-9]{2}\))?$`)

func (c *Client) httpClient() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return &http.Client{Timeout: 12 * time.Second}
}
func (c *Client) request(ctx context.Context, method, path string, body any, out any) error {
	if !strings.HasPrefix(c.BaseURL, "http://127.0.0.1:") && !strings.HasPrefix(c.BaseURL, "http://localhost:") {
		return errors.New("lookup worker must use a loopback HTTP address")
	}
	var reader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(c.BaseURL, "/")+path, reader)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.httpClient().Do(req)
	if err != nil {
		return fmt.Errorf("exam lookup worker unavailable: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var e struct {
			Error string `json:"error"`
		}
		_ = json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&e)
		if e.Error == "" {
			e.Error = http.StatusText(resp.StatusCode)
		}
		return fmt.Errorf("lookup worker (%d): %s", resp.StatusCode, e.Error)
	}
	if out != nil {
		if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(out); err != nil {
			return fmt.Errorf("invalid lookup worker response: %w", err)
		}
	}
	return nil
}
func (c *Client) Start(ctx context.Context, in Request) (Lookup, error) {
	in.Exam = strings.ToLower(strings.TrimSpace(in.Exam))
	in.Year = strings.TrimSpace(in.Year)
	in.IndexNumber = strings.TrimSpace(in.IndexNumber)
	if !examPattern.MatchString(in.Exam) || !yearPattern.MatchString(in.Year) || !indexPattern.MatchString(in.IndexNumber) || (in.Exam == "ol" && len(in.IndexNumber) != 8) || (in.Exam != "ol" && len(in.IndexNumber) != 7) {
		return Lookup{}, errors.New("exam, year or index number is invalid")
	}
	options, err := c.examOptions().Fetch(ctx)
	if err != nil {
		return Lookup{}, &Error{503, "Official examination options are unavailable. No lookup was started; try again shortly."}
	}
	if !options.Supports(in.Exam, in.Year) {
		return Lookup{}, &Error{400, "The requested exam year is not currently offered. Choose an exact year label from the official options."}
	}
	if c.native != nil {
		return c.native.start(in)
	}
	var out Lookup
	err = c.request(ctx, http.MethodPost, "/lookups", in, &out)
	if err == nil && (!idPattern.MatchString(out.ID) || !validStatus(out.Status)) {
		return Lookup{}, errors.New("lookup worker returned invalid lookup")
	}
	return out, err
}

func (c *Client) examOptions() *examoptions.Client {
	if c.Options != nil {
		return c.Options
	}
	return &examoptions.Client{}
}
func validStatus(s string) bool {
	return s == "loading" || s == "awaiting_verification" || s == "complete" || s == "failed"
}
func (c *Client) Get(ctx context.Context, id string) (Lookup, error) {
	if !idPattern.MatchString(id) {
		return Lookup{}, errors.New("invalid lookup id")
	}
	if c.native != nil {
		return c.native.get(id)
	}
	var out Lookup
	err := c.request(ctx, "GET", "/lookups/"+id, nil, &out)
	if err == nil && (!validStatus(out.Status) || out.ID != id) {
		return Lookup{}, errors.New("lookup worker returned invalid lookup")
	}
	return out, err
}
func (c *Client) Verification(ctx context.Context, id string) (Verification, error) {
	if !idPattern.MatchString(id) {
		return Verification{}, errors.New("invalid lookup id")
	}
	if c.native != nil {
		return Verification{}, &Error{409, "This lookup uses a native CAPTCHA in chat."}
	}
	var out Verification
	err := c.request(ctx, "GET", "/lookups/"+id+"/verification", nil, &out)
	return out, err
}
func (c *Client) Input(ctx context.Context, id string, in Input) (Lookup, error) {
	if c.native != nil {
		return Lookup{}, &Error{409, "Complete the native CAPTCHA directly in chat."}
	}
	valid := false
	switch in.Type {
	case "click":
		valid = in.X >= 0 && in.X <= 4000 && in.Y >= 0 && in.Y <= 4000 && in.Key == "" && in.Text == ""
	case "key":
		valid = len(in.Key) > 0 && len(in.Key) <= 32 && in.Text == "" && in.X == 0 && in.Y == 0
	case "text":
		valid = len(in.Text) > 0 && len(in.Text) <= 256 && in.Key == "" && in.X == 0 && in.Y == 0
	}
	if !idPattern.MatchString(id) || !valid {
		return Lookup{}, errors.New("invalid lookup id or input")
	}
	var out Lookup
	err := c.request(ctx, "POST", "/lookups/"+id+"/input", in, &out)
	if err == nil && (out.ID != id || !validStatus(out.Status)) {
		return Lookup{}, errors.New("lookup worker returned invalid lookup")
	}
	return out, err
}
func (c *Client) Delete(ctx context.Context, id string) error {
	if !idPattern.MatchString(id) {
		return errors.New("invalid lookup id")
	}
	if c.native != nil {
		c.native.mu.Lock()
		delete(c.native.entries, id)
		c.native.mu.Unlock()
		return nil
	}
	return c.request(ctx, "DELETE", "/lookups/"+id, nil, nil)
}

func (c *Client) CompleteCaptcha(ctx context.Context, id, token string) (Lookup, error) {
	if !idPattern.MatchString(id) || len(token) < 20 || len(token) > 24000 {
		return Lookup{}, &Error{400, "Invalid lookup or verification token. Complete a fresh challenge."}
	}
	if c.native == nil {
		return Lookup{}, &Error{409, "This lookup uses browser verification."}
	}
	return c.native.submit(ctx, c.httpClient(), id, token)
}
