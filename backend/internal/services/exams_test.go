package services

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestExamGuides(t *testing.T) {
	for _, exam := range Exams() {
		guide, err := ExamGuide(exam.ID)
		if err != nil || guide.URL != "" || guide.Status != "interactive_lookup_available" || len(guide.Steps) != 4 {
			t.Fatalf("invalid lookup guide: %+v %v", guide, err)
		}
	}
	if _, err := ExamGuide("https://attacker.example"); err == nil {
		t.Fatal("unsupported exam accepted")
	}
}

func TestCatalogAndPlanKeepUnconnectedServicesHonest(t *testing.T) {
	if len(Catalog()) != 4 {
		t.Fatalf("catalog size=%d", len(Catalog()))
	}
	for _, id := range []string{"ird", "police", "registrar"} {
		p, err := Plan(id, "check status")
		if err != nil || p.Connected || len(p.Steps) == 0 {
			t.Fatalf("plan for %s: %+v %v", id, p, err)
		}
	}
	if _, err := Plan("not-a-service", "pay tax"); err == nil {
		t.Fatal("unknown service accepted")
	}
	if _, err := Plan("ird", " "); err == nil {
		t.Fatal("empty task accepted")
	}
}

func TestServiceFormOnlyReturnsTrustedExamForm(t *testing.T) {
	mux := http.NewServeMux()
	Register(mux)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("POST", "/api/services/exams/form", nil))
	if w.Code != 200 {
		t.Fatalf("form status=%d body=%s", w.Code, w.Body)
	}
	var response struct {
		A2UI           []json.RawMessage `json:"a2ui"`
		RequiredFields []string          `json:"requiredFields"`
		MissingFields  []string          `json:"missingFields"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil || len(response.A2UI) != 3 {
		t.Fatalf("invalid a2ui response: %s %v", w.Body, err)
	}
	if !equalStrings(response.RequiredFields, []string{"exam", "year", "indexNumber"}) || !equalStrings(response.MissingFields, []string{"exam", "year", "indexNumber"}) {
		t.Fatalf("unexpected default form metadata: %+v", response)
	}
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("POST", "/api/services/exams/form", strings.NewReader(`{"exam":"al","year":"2025"}`)))
	if w.Code != 200 {
		t.Fatalf("known context form status=%d body=%s", w.Code, w.Body)
	}
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil || !equalStrings(response.MissingFields, []string{"indexNumber"}) {
		t.Fatalf("known context metadata=%+v err=%v", response, err)
	}
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("POST", "/api/services/exams/form", strings.NewReader(`{"exam":"al","year":"2025","indexNumber":"1234567"}`)))
	if w.Code != 400 {
		t.Fatalf("protected/arbitrary form value status=%d", w.Code)
	}
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("POST", "/api/services/exams/form", strings.NewReader(`{"exam":"bad","year":"2025"}`)))
	if w.Code != 400 {
		t.Fatalf("invalid exam status=%d", w.Code)
	}
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("POST", "/api/services/exams/form", strings.NewReader(`{"exam":"al","year":"2025x"}`)))
	if w.Code != 400 {
		t.Fatalf("invalid year status=%d", w.Code)
	}
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("POST", "/api/services/ird/form", nil))
	if w.Code != 409 {
		t.Fatalf("unconnected form status=%d", w.Code)
	}
}

func TestPrepareExamLookupValidatesPublicContext(t *testing.T) {
	form, err := PrepareExamLookup("al", "2025")
	if err != nil || !equalStrings(form.MissingFields, []string{"indexNumber"}) {
		t.Fatalf("known context: %+v %v", form, err)
	}
	for _, tc := range []struct{ exam, year string }{{"bad", "2025"}, {"ol", "1899"}, {"scholarship", "20x5"}, {"al", "25"}} {
		if _, err := PrepareExamLookup(tc.exam, tc.year); err == nil {
			t.Fatalf("accepted invalid context exam=%q year=%q", tc.exam, tc.year)
		}
	}
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
