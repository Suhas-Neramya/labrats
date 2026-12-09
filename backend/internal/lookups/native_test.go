package lookups

import (
	"context"
	"encoding/json"
	"gov-ai/backend/internal/jobs"
	"gov-ai/backend/internal/testfixtures"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const fixtureToken = "fixture-human-token-123456789"
const fixtureResult = `{"year":"2025","indexNo":"1234567","name":"Fixture Candidate","subjectResults":[{"subjectName":"Physics","subjectResult":"A"},{"subjectName":"Common General Test","subjectResult":"057"}],"zScore":"1.75","nic":"ignored-private-field"}`

// harness runs the native flow as a job, the way the server does.
type harness struct {
	*jobs.Manager
	now time.Time
}

type view struct {
	ID, Status, Message string
	Surface             string
	Waiting             bool
}

func legacy(j jobs.Job) view {
	status := map[jobs.Status]string{jobs.Running: "loading", jobs.NeedsInput: "awaiting_verification", jobs.Done: "complete", jobs.Failed: "failed", jobs.Expired: "failed"}[j.Status]
	v := view{ID: j.ID, Status: status, Waiting: j.Pending != nil}
	if n := len(j.Progress); n > 0 {
		v.Message = j.Progress[n-1].En
	}
	if j.Surface != nil {
		raw, _ := json.Marshal(j.Surface)
		v.Surface = string(raw)
	}
	return v
}

func (h *harness) CompleteCaptcha(ctx context.Context, id, token string) (view, error) {
	j, err := h.Answer(ctx, id, jobs.Answer{Type: "token", Token: token})
	return legacy(j), err
}

func (h *harness) Get(ctx context.Context, id string) (view, error) {
	j, err := h.Manager.Get(ctx, id)
	return legacy(j), err
}

func (h *harness) Delete(ctx context.Context, id string) error { return h.Cancel(ctx, id) }

func newHarness(client *Client) *harness {
	h := &harness{Manager: jobs.NewManager(jobs.NewMemoryStore()), now: time.Now()}
	h.SetClock(func() time.Time { return h.now })
	h.Register("exams", client.Flow())
	return h
}

func fixtureClient(t *testing.T, handler http.HandlerFunc) *harness {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	client := NewNativeClient()
	client.Options = testfixtures.ExamOptionsClient()
	client.native.baseURL = server.URL + "/"
	return newHarness(client)
}

func startNative(t *testing.T, h *harness) view {
	t.Helper()
	j, err := h.Start(t.Context(), "owner", "exams", Request{Exam: "al", Year: "2025", IndexNumber: "1234567"})
	if err != nil || j.Status != jobs.NeedsInput || j.Pending == nil || j.Pending.Widget == nil || j.Pending.Widget.Type != "hcaptcha" {
		t.Fatalf("job=%+v err=%v", j, err)
	}
	return legacy(j)
}

func TestNativeResultAndDuplicateSubmission(t *testing.T) {
	calls := 0
	client := fixtureClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Method != "GET" || r.URL.Path != "/AlResult" || r.URL.Query().Get("index") != "1234567" || r.URL.Query().Get("h-captcha-response") != fixtureToken {
			t.Errorf("incorrect official request")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(fixtureResult))
	})
	lookup := startNative(t, client)
	if calls != 0 {
		t.Fatal("queried upstream before human verification")
	}
	result, err := client.CompleteCaptcha(t.Context(), lookup.ID, fixtureToken)
	if err != nil || result.Status != "complete" || result.Surface == "" {
		t.Fatalf("result=%+v err=%v", result, err)
	}
	if !strings.Contains(result.Surface, "057") || !strings.Contains(result.Surface, "Fixture Candidate") {
		t.Fatalf("result changed: %+v", result.Surface)
	}
	if _, err := client.CompleteCaptcha(t.Context(), lookup.ID, fixtureToken); err == nil {
		t.Fatal("duplicate submission accepted")
	}
	if calls != 1 {
		t.Fatalf("upstream calls=%d", calls)
	}
	serialized, _ := json.Marshal(result)
	if strings.Contains(string(serialized), fixtureToken) || strings.Contains(string(serialized), "ignored-private-field") {
		t.Fatal("token or unrelated identifier exposed")
	}
}

func TestNativeChallengeRetryAndMismatchedResults(t *testing.T) {
	for _, tc := range []struct{ name, body, status string }{
		{"expired", `{"errMsge":"Invalid captcha response"}`, "awaiting_verification"},
		{"wrong year", strings.Replace(fixtureResult, `"2025"`, `"2024"`, 1), "failed"},
		{"wrong candidate", strings.Replace(fixtureResult, `"1234567"`, `"7654321"`, 1), "failed"},
		{"no result", `{"errMsge":"No result found"}`, "failed"},
		{"malformed", `{"year":"2025"}`, "failed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := tc.body
			client := fixtureClient(t, func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(body)) })
			lookup := startNative(t, client)
			result, err := client.CompleteCaptcha(t.Context(), lookup.ID, fixtureToken)
			if err != nil || result.Status != tc.status || result.Surface != "" {
				t.Fatalf("result=%+v err=%v", result, err)
			}
			if tc.status == "awaiting_verification" {
				body = fixtureResult
				result, err = client.CompleteCaptcha(t.Context(), lookup.ID, "fresh-human-token-123456789")
				if err != nil || result.Status != "complete" {
					t.Fatalf("retry failed: %+v %v", result, err)
				}
			}
		})
	}
}

func TestNativeExpiryDeletionAndInvalidToken(t *testing.T) {
	native := NewNativeClient()
	native.Options = testfixtures.ExamOptionsClient()
	client := newHarness(native)
	lookup := startNative(t, client)
	if _, err := client.CompleteCaptcha(t.Context(), lookup.ID, "short"); err == nil {
		t.Fatal("accepted invalid token")
	}
	if err := client.Delete(t.Context(), lookup.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := client.Get(t.Context(), lookup.ID); err == nil {
		t.Fatal("deleted lookup accessible")
	}
	lookup = startNative(t, client)
	client.now = client.now.Add(11 * time.Minute)
	if expired, err := client.Get(t.Context(), lookup.ID); err != nil || expired.Status != "failed" || expired.Waiting {
		t.Fatalf("expired lookup still open: %+v %v", expired, err)
	}
	if _, err := client.CompleteCaptcha(t.Context(), lookup.ID, fixtureToken); err == nil {
		t.Fatal("expired lookup accepted an answer")
	}
}

func TestInvalidIndexResponseIsNotReportedAsCAPTCHAOrServiceFailure(t *testing.T) {
	const response = `{"examination":null,"year":null,"name":null,"indexNo":null,"nic":null,"districtRank":null,"errMsge":"Invalid Index/NIC Number. Please check your index/NIC number and try again.","islandRank":null,"marks":null,"status":null,"stream":null,"studentInfo":[],"subjectResults":[],"zScore":null}`
	for _, code := range []int{200, 400, 403, 500} {
		t.Run(http.StatusText(code), func(t *testing.T) {
			calls := 0
			client := fixtureClient(t, func(w http.ResponseWriter, r *http.Request) {
				calls++
				w.WriteHeader(code)
				_, _ = w.Write([]byte(response))
			})
			lookup := startNative(t, client)
			result, err := client.CompleteCaptcha(t.Context(), lookup.ID, fixtureToken)
			if err != nil || result.Status != "failed" || result.Surface != "" || result.Waiting || !strings.HasPrefix(result.Message, "Invalid index number.") {
				t.Fatalf("result=%+v err=%v", result, err)
			}
			if _, err := client.CompleteCaptcha(t.Context(), lookup.ID, "fresh-human-token-123456789"); err == nil {
				t.Fatal("invalid index offered another CAPTCHA instead of requiring corrected details")
			}
			if calls != 1 {
				t.Fatalf("upstream called %d times", calls)
			}
		})
	}
}

func TestNativeHTTPFailuresDistinguishCAPTCHAFromServiceErrors(t *testing.T) {
	for _, tc := range []struct {
		name                  string
		code                  int
		body, status, message string
	}{
		{"captcha 400", 400, `{"errMsge":"Invalid captcha response"}`, "awaiting_verification", "rejected or expired the CAPTCHA"},
		{"captcha 403", 403, `{"error":"expired-input-response"}`, "awaiting_verification", "rejected or expired the CAPTCHA"},
		{"access denied", 403, `<html>Access denied</html>`, "failed", "HTTP 403"},
		{"rate limit", 429, `Too many requests`, "awaiting_verification", "HTTP 429"},
		{"server error", 503, `<html>Unavailable</html>`, "awaiting_verification", "HTTP 503"},
		{"plain captcha", 200, `Invalid captcha`, "awaiting_verification", "rejected or expired the CAPTCHA"},
		{"valid result text", 200, strings.Replace(fixtureResult, "Fixture Candidate", "Invalid captcha candidate", 1), "complete", "Results received"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			code, body := tc.code, tc.body
			client := fixtureClient(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(code); _, _ = w.Write([]byte(body)) })
			lookup := startNative(t, client)
			result, err := client.CompleteCaptcha(t.Context(), lookup.ID, fixtureToken)
			if err != nil || result.Status != tc.status || !strings.Contains(result.Message, tc.message) {
				t.Fatalf("result=%+v err=%v", result, err)
			}
			if tc.status == "awaiting_verification" {
				code, body = 200, fixtureResult
				retried, err := client.CompleteCaptcha(t.Context(), lookup.ID, "fresh-human-token-123456789")
				if err != nil || retried.ID != lookup.ID || retried.Status != "complete" {
					t.Fatalf("retry lost lookup details: %+v %v", retried, err)
				}
			}
		})
	}
}

func TestNativeConcurrentSubmitAndDelete(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	client := fixtureClient(t, func(w http.ResponseWriter, r *http.Request) {
		close(entered)
		<-release
		_, _ = w.Write([]byte(fixtureResult))
	})
	lookup := startNative(t, client)
	done := make(chan error, 1)
	go func() { _, err := client.CompleteCaptcha(t.Context(), lookup.ID, fixtureToken); done <- err }()
	<-entered
	if _, err := client.CompleteCaptcha(t.Context(), lookup.ID, fixtureToken); err == nil {
		t.Fatal("concurrent submission accepted")
	}
	if err := client.Delete(t.Context(), lookup.ID); err != nil {
		t.Fatal(err)
	}
	close(release)
	if err := <-done; err == nil {
		t.Fatal("deleted lookup resurrected by upstream response")
	}
}

func TestNativeDoesNotForwardTokensOnRedirect(t *testing.T) {
	followed := false
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { followed = true }))
	defer other.Close()
	client := fixtureClient(t, func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, other.URL, 302) })
	lookup := startNative(t, client)
	result, err := client.CompleteCaptcha(t.Context(), lookup.ID, fixtureToken)
	if err != nil || followed || result.Status != "failed" || strings.Contains(result.Message, fixtureToken) {
		t.Fatalf("redirect handling failed: %+v %v", result, err)
	}
}
