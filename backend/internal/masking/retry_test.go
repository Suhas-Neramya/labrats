package masking

import (
	"context"
	"errors"
	"testing"
	"time"

	"google.golang.org/genai"
)

type seqModel struct {
	errs  []error
	calls int
}

func (s *seqModel) GenerateJSON(context.Context, string, string) (string, error) {
	i := s.calls
	s.calls++
	if i < len(s.errs) && s.errs[i] != nil {
		return "", s.errs[i]
	}
	return `{"sensitive":false}`, nil
}

func TestRetryModel(t *testing.T) {
	timeout := genai.APIError{Code: 504, Status: "DEADLINE_EXCEEDED"}
	cases := []struct {
		name      string
		errs      []error
		wantCalls int
		wantErr   bool
	}{
		{"transient then ok", []error{timeout}, 2, false},
		{"transient twice fails closed", []error{timeout, timeout, nil}, 2, true},
		{"unavailable retried", []error{genai.APIError{Code: 503, Status: "UNAVAILABLE"}}, 2, false},
		{"404 not retried", []error{genai.APIError{Code: 404, Status: "NOT_FOUND"}}, 1, true},
		{"plain error not retried", []error{errors.New("boom")}, 1, true},
	}
	for _, c := range cases {
		m := &seqModel{errs: c.errs}
		_, err := retryModel{inner: m, backoff: time.Millisecond}.GenerateJSON(t.Context(), "i", "t")
		if m.calls != c.wantCalls || (err != nil) != c.wantErr {
			t.Errorf("%s: calls=%d err=%v", c.name, m.calls, err)
		}
	}
}
