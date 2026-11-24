package services

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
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
		A2UI []json.RawMessage `json:"a2ui"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil || len(response.A2UI) < 3 {
		t.Fatalf("invalid a2ui response: %s %v", w.Body, err)
	}
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("POST", "/api/services/ird/form", nil))
	if w.Code != 409 {
		t.Fatalf("unconnected form status=%d", w.Code)
	}
}
