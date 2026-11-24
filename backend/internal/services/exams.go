package services

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"gov-ai/backend/internal/a2ui"
)

type Exam struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func Exams() []Exam {
	return []Exam{{"al", "G.C.E. Advanced Level"}, {"ol", "G.C.E. Ordinary Level"}, {"scholarship", "Grade 5 Scholarship"}}
}

type ExamLookupForm struct {
	ServiceID      string            `json:"serviceId"`
	Connected      bool              `json:"connected"`
	RequiredFields []string          `json:"requiredFields"`
	MissingFields  []string          `json:"missingFields"`
	A2UI           []json.RawMessage `json:"a2ui"`
}

// PrepareExamLookup validates public context and builds the trusted form and its
// metadata. Candidate identifiers are deliberately not accepted as arguments.
func PrepareExamLookup(exam, year string) (ExamLookupForm, error) {
	exam = strings.ToLower(strings.TrimSpace(exam))
	year = strings.TrimSpace(year)
	if exam != "" && exam != "al" && exam != "ol" && exam != "scholarship" {
		return ExamLookupForm{}, errors.New("exam must be al, ol, or scholarship")
	}
	if year != "" && (len(year) != 4 || (year[:2] != "19" && year[:2] != "20") || !digits(year)) {
		return ExamLookupForm{}, errors.New("year must be a four-digit year beginning with 19 or 20")
	}
	missing := make([]string, 0, 3)
	if exam == "" {
		missing = append(missing, "exam")
	}
	if year == "" {
		missing = append(missing, "year")
	}
	// Index number is protected UI state and is never supplied by the model.
	missing = append(missing, "indexNumber")
	return ExamLookupForm{
		ServiceID: "exams", Connected: true,
		RequiredFields: []string{"exam", "year", "indexNumber"}, MissingFields: missing,
		A2UI: a2ui.ExamLookup(exam, year),
	}, nil
}

func digits(value string) bool {
	for _, r := range value {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

type Guide struct {
	Status string   `json:"status"`
	Exam   string   `json:"exam"`
	URL    string   `json:"url,omitempty"`
	Steps  []string `json:"steps"`
	Notice string   `json:"notice"`
}

func ExamGuide(id string) (Guide, error) {
	for _, exam := range Exams() {
		if exam.ID == strings.ToLower(strings.TrimSpace(id)) {
			return Guide{Status: "interactive_lookup_available", Exam: exam.Name, Steps: []string{"Select the examination and available year in chat.", "Enter your index number in the secure lookup form.", "Complete human verification in the chat window.", "Review the result returned by the Department of Examinations."}, Notice: "Your index number is sent directly to the official results portal. It is not included in the model conversation."}, nil
		}
	}
	return Guide{}, errors.New("choose al, ol, or scholarship")
}

type Service struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Connected   bool   `json:"connected"`
	Description string `json:"description"`
}
type ServicePlan struct {
	ServiceID string   `json:"serviceId"`
	Connected bool     `json:"connected"`
	Steps     []string `json:"steps"`
	Notice    string   `json:"notice"`
}

func Catalog() []Service {
	return []Service{
		{"exams", "Department of Examinations", true, "Interactive results lookup with native human verification."},
		{"ird", "Inland Revenue Department", false, "Service discovery only; no verified integration is configured."},
		{"police", "Sri Lanka Police", false, "Service discovery only; no verified integration is configured."},
		{"registrar", "Registrar General's Department", false, "Service discovery only; no verified integration is configured."},
	}
}
func Plan(serviceID, task string) (ServicePlan, error) {
	serviceID = strings.ToLower(strings.TrimSpace(serviceID))
	task = strings.TrimSpace(task)
	if task == "" || len(task) > 500 {
		return ServicePlan{}, errors.New("task must contain 1 to 500 characters")
	}
	for _, s := range Catalog() {
		if s.ID == serviceID {
			if s.ID == "exams" {
				return ServicePlan{ServiceID: s.ID, Connected: true, Steps: []string{"Choose examination and year.", "Submit index number through the in-chat secure form.", "Complete the official portal's human verification.", "Review the returned result."}, Notice: "Only the connected examinations workflow can perform the requested action."}, nil
			}
			return ServicePlan{ServiceID: s.ID, Connected: false, Steps: []string{"Review the official department's service information.", "Contact or visit the department through its official channel."}, Notice: s.Description}, nil
		}
	}
	return ServicePlan{}, errors.New("unknown service id")
}

func Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/services", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, 200, Catalog()) })
	mux.HandleFunc("GET /api/services/{serviceId}/plan", func(w http.ResponseWriter, r *http.Request) {
		p, err := Plan(r.PathValue("serviceId"), r.URL.Query().Get("task"))
		if err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, 200, p)
	})
	mux.HandleFunc("POST /api/services/{serviceId}/form", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Origin") != "" && r.Header.Get("Origin") != "http://"+r.Host && r.Header.Get("Origin") != "https://"+r.Host {
			writeJSON(w, 403, map[string]string{"error": "cross-origin request denied"})
			return
		}
		if r.PathValue("serviceId") != "exams" {
			writeJSON(w, 409, map[string]string{"error": "service is not connected"})
			return
		}
		var input struct {
			Exam string `json:"exam"`
			Year string `json:"year"`
		}
		if r.Body != nil {
			decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
			decoder.DisallowUnknownFields()
			if err := decoder.Decode(&input); err != nil && err != io.EOF {
				writeJSON(w, 400, map[string]string{"error": "invalid exam form context"})
				return
			} else if err == nil {
				var extra any
				if err := decoder.Decode(&extra); err != io.EOF {
					writeJSON(w, 400, map[string]string{"error": "invalid exam form context"})
					return
				}
			}
		}
		form, err := PrepareExamLookup(input.Exam, input.Year)
		if err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, 200, form)
	})
}
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
