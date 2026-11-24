package testfixtures

import (
	"io"
	"net/http"
	"strings"

	"gov-ai/backend/internal/examoptions"
)

const ExamOptionsJSON = `{"desAlResult":"G.C.E.(A/L) EXAMINATION-(After Rescrutiny)","yearAlResult":"2025","desOlResult":"G.C.E. (O/L) EXAMINATION(After Rescrutiny)","yearOlResult":"2025(2026)","desGvResult":"Grade 5 Scholarship Examination-(After Appeals)","yearGvResult":"2026"}`

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func ExamOptionsClient() *examoptions.Client {
	return &examoptions.Client{HTTP: &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.String() != examoptions.OfficialURL {
			return nil, io.ErrUnexpectedEOF
		}
		return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(ExamOptionsJSON)), Request: r}, nil
	})}}
}
