package lookups

import (
	"encoding/json"
	"gov-ai/backend/internal/testfixtures"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const fixtureToken = "fixture-human-token-123456789"
const fixtureResult = `{"year":"2025","indexNo":"1234567","name":"Fixture Candidate","subjectResults":[{"subjectName":"Physics","subjectResult":"A"},{"subjectName":"Common General Test","subjectResult":"057"}],"zScore":"1.75","nic":"ignored-private-field"}`

func fixtureClient(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	client := NewNativeClient()
	client.Options = testfixtures.ExamOptionsClient()
	client.native.baseURL = server.URL + "/"
	return client
}

func startNative(t *testing.T, client *Client) Lookup {
	t.Helper()
	lookup, err := client.Start(t.Context(), Request{Exam: "al", Year: "2025", IndexNumber: "1234567"})
	if err != nil || lookup.Status != "awaiting_verification" || lookup.Verification == nil || lookup.Verification.Type != "hcaptcha" {
		t.Fatalf("lookup=%+v err=%v", lookup, err)
	}
	return lookup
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
	if err != nil || result.Status != "complete" || result.Result == nil {
		t.Fatalf("result=%+v err=%v", result, err)
	}
	if result.Result.Subjects[1].Grade != "057" || result.Result.CandidateName != "Fixture Candidate" {
		t.Fatalf("result changed: %+v", result.Result)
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
			if err != nil || result.Status != tc.status || result.Result != nil {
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
	client := NewNativeClient()
	client.Options = testfixtures.ExamOptionsClient()
	now := time.Now()
	client.native.now = func() time.Time { return now }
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
	now = now.Add(11 * time.Minute)
	if _, err := client.Get(t.Context(), lookup.ID); err == nil {
		t.Fatal("expired lookup accessible")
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
			if err != nil || result.Status != "failed" || result.Result != nil || result.Verification != nil || !strings.HasPrefix(result.Message, "Invalid index number.") {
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
