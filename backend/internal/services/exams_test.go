package services

import (
	"encoding/json"
	"gov-ai/backend/internal/a2ui"
	"gov-ai/backend/internal/testfixtures"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestExamGuides(t *testing.T) {
	options, err := testfixtures.ExamOptionsClient().Fetch(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, exam := range Exams() {
		guide, err := ExamGuide(exam.ID, options)
		if err != nil || guide.URL != "" || guide.Status != "interactive_lookup_available" || len(guide.Steps) != 4 || !strings.Contains(guide.YearAvailability, options.Source) {
			t.Fatalf("invalid lookup guide: %+v %v", guide, err)
		}
	}
	if _, err := ExamGuide("https://attacker.example", options); err == nil {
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
	Register(mux, testfixtures.ExamOptionsClient())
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
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil || len(response.A2UI) != 1 {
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
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"notice":"Requested year`) {
		t.Fatalf("mismatching year should return a notice and supported options, status=%d body=%s", w.Code, w.Body)
	}
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("POST", "/api/services/ird/form", nil))
	if w.Code != 409 {
		t.Fatalf("unconnected form status=%d", w.Code)
	}
}

func TestPrepareExamLookupValidatesPublicContext(t *testing.T) {
	options, err := testfixtures.ExamOptionsClient().Fetch(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	form, err := PrepareExamLookup("al", "2025", options)
	if err != nil || !equalStrings(form.MissingFields, []string{"indexNumber"}) {
		t.Fatalf("known context: %+v %v", form, err)
	}
	for _, tc := range []struct{ exam, year string }{{"bad", "2025"}} {
		if _, err := PrepareExamLookup(tc.exam, tc.year, options); err == nil {
			t.Fatalf("accepted invalid context exam=%q year=%q", tc.exam, tc.year)
		}
	}
	mismatch, err := PrepareExamLookup("ol", "2025", options)
	if err != nil || mismatch.A2UI == nil || mismatch.Notice == "" || len(mismatch.AvailableYears) != 1 || mismatch.AvailableYears[0].Value != "2025(2026)" {
		t.Fatalf("mismatching year did not return official choices and notice: %+v %v", mismatch, err)
	}
	unknown, err := PrepareExamLookup("", "2025", options)
	if err != nil || unknown.Notice != "" || len(unknown.MissingFields) == 0 {
		t.Fatalf("unknown exam stage should defer year selection: %+v %v", unknown, err)
	}
}

func TestPrepareExamLookupBoundsTheYearItEchoesInItsNotice(t *testing.T) {
	options, err := testfixtures.ExamOptionsClient().Fetch(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, year := range []string{strings.Repeat("9", 3900), strings.Repeat("\x00", 1000), strings.Repeat("é", 2000)} {
		form, err := PrepareExamLookup("al", year, options)
		if err != nil || form.A2UI == nil || form.Notice == "" || len(form.Notice) > 600 {
			t.Fatalf("oversized year was not handled: notice=%d err=%v", len(form.Notice), err)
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

func TestServiceFormUpdatesAnExistingSurface(t *testing.T) {
	mux := http.NewServeMux()
	Register(mux, testfixtures.ExamOptionsClient())
	const id = "exam_lookup_0123456789abcdef01234567"
	post := func(body string) (int, []json.RawMessage) {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("POST", "/api/services/exams/form", strings.NewReader(body)))
		var response struct {
			A2UI []json.RawMessage `json:"a2ui"`
		}
		_ = json.Unmarshal(w.Body.Bytes(), &response)
		return w.Code, response.A2UI
	}
	kinds := func(messages []json.RawMessage) []string {
		var out []string
		for _, raw := range messages {
			var m map[string]json.RawMessage
			_ = json.Unmarshal(raw, &m)
			for k, v := range m {
				if k != "version" {
					out = append(out, k)
					if k != "createSurface" && !strings.Contains(string(v), `"surfaceId":"`+id+`"`) {
						t.Fatalf("%s targets another surface: %s", k, v)
					}
				}
			}
		}
		return out
	}
	code, messages := post(`{"exam":"ol","surfaceId":"` + id + `"}`)
	if code != 200 || !equalStrings(kinds(messages), []string{"updateComponents", "updateDataModel", "updateDataModel"}) || a2ui.Validate(messages) != nil {
		t.Fatalf("update response: %d %s", code, messages)
	}
	code, messages = post(`{"exam":"ol"}`)
	if code != 200 || !equalStrings(kinds(messages), []string{"createSurface"}) {
		t.Fatalf("create response: %d %s", code, messages)
	}
	if code, _ = post(`{"exam":"ol","surfaceId":"nope"}`); code != 400 {
		t.Fatalf("bad surface id status=%d", code)
	}
	code, messages = post(`{"exam":"ol","year":"1999","surfaceId":"` + id + `"}`)
	joined := string(messages[0]) + string(messages[2])
	if code != 200 || !strings.Contains(string(messages[2]), `"path":"/year"`) && strings.Contains(string(messages[2]), `"value":[]}`) || !strings.Contains(joined, "Requested year") {
		t.Fatalf("unoffered year: %d %s", code, joined)
	}
}
