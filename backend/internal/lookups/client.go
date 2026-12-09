package lookups

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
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

// resultSurface builds the private result card from a verified result. It is
// nil when the result is too large to display. A non-nil layout the agent
// composed is bound to the result here, on the server; if binding fails the
// standard layout is used.
func resultSurface(r *Result, layout *a2ui.Layout) []json.RawMessage {
	data := a2ui.ResultData{
		Exam: r.Exam, Year: r.Year,
		CandidateName: r.CandidateName, Details: r.Details,
		Subjects: make([]a2ui.ResultSubject, 0, len(r.Subjects)),
	}
	for _, subject := range r.Subjects {
		data.Subjects = append(data.Subjects, a2ui.ResultSubject{Subject: subject.Subject, Grade: subject.Grade})
	}
	if layout != nil {
		surface, err := layout.Bind(data)
		if err == nil {
			return surface
		}
		log.Printf("composed result layout refused (%v); using the standard layout", err)
	}
	surface, err := a2ui.ExamResult(data)
	if err != nil {
		return nil
	}
	return surface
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
	// Layouts supplies the layout the agent composed for the user who starts a lookup.
	Layouts LayoutSource
	native  *nativeService
}

// LayoutSource hands out a composed result layout once, for the owner in ctx.
type LayoutSource interface {
	Take(ctx context.Context) *a2ui.Layout
}

func (c *Client) takeLayout(ctx context.Context) *a2ui.Layout {
	if c.Layouts == nil {
		return nil
	}
	return c.Layouts.Take(ctx)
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
		return &Error{503, "exam lookup worker is unavailable; start the browser adapter on 127.0.0.1:8081"}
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

// validate checks a lookup request against the live official options.
func (c *Client) validate(ctx context.Context, in Request) (Request, error) {
	in.Exam = strings.ToLower(strings.TrimSpace(in.Exam))
	in.Year = strings.TrimSpace(in.Year)
	in.IndexNumber = strings.TrimSpace(in.IndexNumber)
	if !examPattern.MatchString(in.Exam) || !yearPattern.MatchString(in.Year) || !indexPattern.MatchString(in.IndexNumber) || (in.Exam == "ol" && len(in.IndexNumber) != 8) || (in.Exam != "ol" && len(in.IndexNumber) != 7) {
		return Request{}, &Error{400, "exam, year or index number is invalid"}
	}
	options, err := c.examOptions().Fetch(ctx)
	if err != nil {
		return Request{}, &Error{503, "Official examination options are unavailable. No lookup was started; try again shortly."}
	}
	if !options.Supports(in.Exam, in.Year) {
		return Request{}, &Error{400, "The requested exam year is not currently offered. Choose an exact year label from the official options."}
	}
	return in, nil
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
func (c *Client) workerStart(ctx context.Context, in Request) (Lookup, error) {
	var out Lookup
	err := c.request(ctx, http.MethodPost, "/lookups", in, &out)
	if err == nil && (!idPattern.MatchString(out.ID) || !validStatus(out.Status)) {
		return Lookup{}, errors.New("lookup worker returned invalid lookup")
	}
	return out, err
}

func (c *Client) workerGet(ctx context.Context, id string) (Lookup, error) {
	if !idPattern.MatchString(id) {
		return Lookup{}, errors.New("invalid lookup id")
	}
	var out Lookup
	err := c.request(ctx, "GET", "/lookups/"+id, nil, &out)
	if err == nil && (!validStatus(out.Status) || out.ID != id) {
		return Lookup{}, errors.New("lookup worker returned invalid lookup")
	}
	return out, err
}

func (c *Client) workerVerification(ctx context.Context, id string) (Verification, error) {
	if !idPattern.MatchString(id) {
		return Verification{}, errors.New("invalid lookup id")
	}
	var out Verification
	err := c.request(ctx, "GET", "/lookups/"+id+"/verification", nil, &out)
	return out, err
}

func validInput(in Input) bool {
	switch in.Type {
	case "click":
		return in.X >= 0 && in.X <= 4000 && in.Y >= 0 && in.Y <= 4000 && in.Key == "" && in.Text == ""
	case "key":
		return len(in.Key) > 0 && len(in.Key) <= 32 && in.Text == "" && in.X == 0 && in.Y == 0
	case "text":
		return len(in.Text) > 0 && len(in.Text) <= 256 && in.Key == "" && in.X == 0 && in.Y == 0
	}
	return false
}

func (c *Client) workerInput(ctx context.Context, id string, in Input) (Lookup, error) {
	if !idPattern.MatchString(id) || !validInput(in) {
		return Lookup{}, &Error{400, "invalid lookup id or input"}
	}
	var out Lookup
	err := c.request(ctx, "POST", "/lookups/"+id+"/input", in, &out)
	if err == nil && (out.ID != id || !validStatus(out.Status)) {
		return Lookup{}, errors.New("lookup worker returned invalid lookup")
	}
	return out, err
}

func (c *Client) workerDelete(ctx context.Context, id string) error {
	if !idPattern.MatchString(id) {
		return errors.New("invalid lookup id")
	}
	return c.request(ctx, "DELETE", "/lookups/"+id, nil, nil)
}
