package lookups

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

const captchaSiteKey = "883479e0-e276-482c-915f-00b65eaa4356"
const officialBaseURL = "https://result.doenets.lk/result/service/"

type Error struct {
	Status  int
	Message string
}

func (e *Error) Error() string { return e.Message }

type nativeEntry struct {
	request Request
	lookup  Lookup
	expires time.Time
}
type nativeService struct {
	mu      sync.Mutex
	entries map[string]*nativeEntry
	baseURL string
	now     func() time.Time
}

func NewNativeClient() *Client {
	return &Client{native: &nativeService{entries: make(map[string]*nativeEntry), baseURL: officialBaseURL, now: time.Now}, HTTP: &http.Client{Timeout: 20 * time.Second}}
}

func (s *nativeService) prune() {
	for id, entry := range s.entries {
		if !s.now().Before(entry.expires) {
			delete(s.entries, id)
		}
	}
}

func (s *nativeService) start(request Request) (Lookup, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.prune()
	// shortcut: process-local sessions, use shared storage when running multiple Go replicas.
	if len(s.entries) >= 1000 {
		return Lookup{}, &Error{429, "Lookup capacity reached. Try again shortly."}
	}
	var random [32]byte
	if _, err := rand.Read(random[:]); err != nil {
		return Lookup{}, fmt.Errorf("could not create lookup")
	}
	id := base64.RawURLEncoding.EncodeToString(random[:])
	lookup := Lookup{ID: id, Status: "awaiting_verification", Message: "Complete verification below to retrieve your results.", Verification: &Captcha{Type: "hcaptcha", SiteKey: captchaSiteKey}}
	s.entries[id] = &nativeEntry{request: request, lookup: lookup, expires: s.now().Add(10 * time.Minute)}
	return lookup, nil
}

func (s *nativeService) get(id string) (Lookup, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.prune()
	entry := s.entries[id]
	if entry == nil {
		return Lookup{}, &Error{404, "Lookup expired or was closed. Start a new lookup."}
	}
	return entry.lookup, nil
}

func (s *nativeService) submit(ctx context.Context, client *http.Client, id, token string) (Lookup, error) {
	s.mu.Lock()
	s.prune()
	entry := s.entries[id]
	if entry == nil {
		s.mu.Unlock()
		return Lookup{}, &Error{404, "Lookup expired or was closed. Start a new lookup."}
	}
	if entry.lookup.Status != "awaiting_verification" {
		s.mu.Unlock()
		return Lookup{}, &Error{409, "This lookup is already submitting or finished."}
	}
	entry.lookup.Status = "loading"
	request := entry.request
	s.mu.Unlock()

	result, message, retry := s.fetch(ctx, client, request, token)
	s.mu.Lock()
	defer s.mu.Unlock()
	// Deleting or expiring a lookup while the request is running must not resurrect it.
	if s.entries[id] != entry || !s.now().Before(entry.expires) {
		delete(s.entries, id)
		return Lookup{}, &Error{404, "Lookup expired or was closed."}
	}
	entry.lookup.Message = message
	if result != nil {
		entry.lookup.Status = "complete"
		entry.lookup.Result = result
		entry.lookup.Verification = nil
	} else if retry {
		entry.lookup.Status = "awaiting_verification"
	} else {
		entry.lookup.Status = "failed"
		entry.lookup.Verification = nil
	}
	return entry.lookup, nil
}

func (s *nativeService) fetch(ctx context.Context, client *http.Client, input Request, token string) (*Result, string, bool) {
	endpoint := map[string]string{"al": "AlResult", "ol": "OlResult", "scholarship": "GvResult"}[input.Exam]
	u, err := url.Parse(s.baseURL + endpoint)
	if err != nil {
		return nil, "The results service configuration is invalid.", false
	}
	query := u.Query()
	query.Set("index", input.IndexNumber)
	query.Set("h-captcha-response", token)
	if input.Exam != "scholarship" {
		query.Set("nic", "")
	}
	u.RawQuery = query.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, "Could not prepare the results request.", false
	}
	// The upstream API requires the token in its query; never log or return this URL.
	bounded := *client
	bounded.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	response, err := bounded.Do(req)
	if err != nil {
		return nil, "The official service did not respond. Complete a fresh challenge to retry.", true
	}
	defer response.Body.Close()
	body, readErr := io.ReadAll(io.LimitReader(response.Body, (1<<20)+1))
	if readErr != nil || len(body) > 1<<20 {
		return nil, "The official response could not be read. Complete a fresh challenge to retry.", true
	}
	var data officialResponse
	decodeErr := json.Unmarshal(body, &data)
	detail := strings.ToLower(data.Error)
	if decodeErr == nil && (strings.Contains(detail, "invalid index") || strings.Contains(detail, "index number is invalid")) {
		return nil, "Invalid index number. Please check your index number and start a new lookup with the corrected number.", false
	}
	captchaRejected := strings.Contains(detail, "captcha") || strings.Contains(detail, "verification")
	if response.StatusCode != http.StatusOK || data.Error != "" || decodeErr != nil {
		lowerBody := strings.ToLower(string(body))
		for _, phrase := range []string{"invalid captcha", "captcha failed", "captcha error", "captcha expired", "expired captcha", "invalid-input-response", "expired-input-response", "invalid-or-already-seen-response"} {
			captchaRejected = captchaRejected || strings.Contains(lowerBody, phrase)
		}
	}
	if captchaRejected && response.StatusCode < 500 && response.StatusCode != http.StatusTooManyRequests {
		return nil, "The official service rejected or expired the CAPTCHA. Complete the new challenge below; your lookup details are unchanged.", true
	}
	if response.StatusCode != http.StatusOK {
		switch {
		case response.StatusCode == http.StatusTooManyRequests:
			return nil, "The official service is rate-limiting requests (HTTP 429). Wait a little, then complete a new challenge to retry the same lookup.", true
		case response.StatusCode >= 500:
			return nil, fmt.Sprintf("The official service is temporarily unavailable (HTTP %d). Wait a little, then complete a new challenge to retry. This does not establish that your CAPTCHA was wrong.", response.StatusCode), true
		default:
			return nil, fmt.Sprintf("The official service refused the results request (HTTP %d). This does not establish a CAPTCHA failure. Start a new lookup later; no result has been displayed.", response.StatusCode), false
		}
	}
	if decodeErr != nil {
		return nil, "The official response format was not recognized. No result has been displayed.", false
	}
	if data.Error != "" {
		return nil, "The official portal could not find results for these details. Check the exam, year and index number and start a new lookup.", false
	}
	result, err := parseOfficial(data, input)
	if err != nil {
		return nil, err.Error(), false
	}
	return result, "Results received from the Department of Examinations.", false
}

type officialResponse struct {
	Year     json.RawMessage `json:"year"`
	Index    json.RawMessage `json:"indexNo"`
	Name     string          `json:"name"`
	Error    string          `json:"errMsge"`
	Subjects []struct {
		Name  string          `json:"subjectName"`
		Grade json.RawMessage `json:"subjectResult"`
	} `json:"subjectResults"`
	Marks        json.RawMessage `json:"marks"`
	DistrictRank json.RawMessage `json:"districtRank"`
	IslandRank   json.RawMessage `json:"islandRank"`
	ZScore       json.RawMessage `json:"zScore"`
	Stream       json.RawMessage `json:"stream"`
}

func scalar(raw json.RawMessage) string {
	var value any
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	if d.Decode(&value) != nil {
		return ""
	}
	switch value := value.(type) {
	case string:
		return strings.TrimSpace(value)
	case json.Number:
		return value.String()
	}
	return ""
}

func parseOfficial(data officialResponse, input Request) (*Result, error) {
	if scalar(data.Year) != input.Year || scalar(data.Index) != input.IndexNumber {
		return nil, fmt.Errorf("The official response does not match the requested year and candidate. This endpoint serves published results only; no mismatched result has been displayed.")
	}
	names := map[string]string{"al": "G.C.E. Advanced Level", "ol": "G.C.E. Ordinary Level", "scholarship": "Grade 5 Scholarship"}
	result := &Result{Exam: names[input.Exam], Year: input.Year, CandidateName: data.Name, Subjects: []Subject{}}
	if len(data.Subjects) > 100 || len(data.Name) > 500 {
		return nil, fmt.Errorf("The official result format was not recognized.")
	}
	for _, subject := range data.Subjects {
		grade := scalar(subject.Grade)
		if strings.TrimSpace(subject.Name) == "" || len(subject.Name) > 150 || grade == "" || len(grade) > 20 {
			return nil, fmt.Errorf("The official subject result format was not recognized.")
		}
		result.Subjects = append(result.Subjects, Subject{Subject: subject.Name, Grade: grade})
	}
	if input.Exam == "scholarship" && scalar(data.Marks) != "" {
		result.Subjects = append(result.Subjects, Subject{Subject: "Total marks", Grade: scalar(data.Marks)})
	}
	if len(result.Subjects) == 0 {
		return nil, fmt.Errorf("The official response did not include recognized result fields.")
	}
	var details []string
	for _, field := range []struct {
		name  string
		value json.RawMessage
	}{{"District rank", data.DistrictRank}, {"Island rank", data.IslandRank}, {"Z-score", data.ZScore}, {"Stream", data.Stream}} {
		if text := scalar(field.value); text != "" && len(text) < 200 {
			details = append(details, field.name+": "+text)
		}
	}
	result.Details = strings.Join(details, "\n")
	return result, nil
}
