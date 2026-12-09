package services

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"gov-ai/backend/internal/a2ui"
	"gov-ai/backend/internal/examoptions"
)

type Exam struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func Exams() []Exam {
	return []Exam{{"al", "G.C.E. Advanced Level"}, {"ol", "G.C.E. Ordinary Level"}, {"scholarship", "Grade 5 Scholarship"}}
}

type ExamLookupForm struct {
	ServiceID      string             `json:"serviceId"`
	Connected      bool               `json:"connected"`
	RequiredFields []string           `json:"requiredFields"`
	MissingFields  []string           `json:"missingFields"`
	AvailableYears []examoptions.Year `json:"availableYears,omitempty"`
	Notice         string             `json:"notice,omitempty"`
	A2UI           []json.RawMessage  `json:"a2ui"`
}

// PrepareExamLookup validates public context and builds the trusted form and its
// metadata. Candidate identifiers are deliberately not accepted as arguments.
func PrepareExamLookup(exam, year string, options examoptions.Options) (ExamLookupForm, error) {
	return PrepareExamLookupFor("", exam, year, options)
}

// PrepareExamLookupFor is PrepareExamLookup for an existing form surface: with a
// surfaceID the A2UI field holds update messages for it instead of a new surface.
func PrepareExamLookupFor(surfaceID, exam, year string, options examoptions.Options) (ExamLookupForm, error) {
	if surfaceID != "" && !a2ui.ValidExamSurfaceID(surfaceID) {
		return ExamLookupForm{}, errors.New("invalid exam form context")
	}
	exam = strings.ToLower(strings.TrimSpace(exam))
	year = strings.TrimSpace(year)
	requestedYear := year
	if len(requestedYear) > 32 {
		requestedYear = strings.ToValidUTF8(requestedYear[:32], "") + "…"
	}
	if exam != "" && exam != "al" && exam != "ol" && exam != "scholarship" {
		return ExamLookupForm{}, errors.New("exam must be al, ol, or scholarship")
	}
	notice := ""
	if exam != "" {
		if _, offered := options.Find(exam); !offered {
			exam, year = "", ""
			notice = "This examination is not currently offered by the official result service. Choose from the available official examinations."
		}
	}
	if year != "" && (exam == "" || !options.Supports(exam, year)) {
		year = ""
		if exam != "" {
			var offered []string
			if selected, ok := options.Find(exam); ok {
				for _, item := range selected.Years {
					offered = append(offered, item.Label)
				}
			}
			notice = fmt.Sprintf("Requested year %q is not currently offered for this examination. Supported year labels: %s. Choose one to continue.", requestedYear, strings.Join(offered, ", "))
		}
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
	var availableYears []examoptions.Year
	if selected, ok := options.Find(exam); ok {
		availableYears = selected.Years
	}
	messages := []json.RawMessage(nil)
	if surfaceID != "" {
		var err error
		if messages, err = a2ui.ExamLookupUpdate(surfaceID, exam, year, notice, options.Exams, availableYears); err != nil {
			return ExamLookupForm{}, err
		}
	} else {
		messages = a2ui.ExamLookup(exam, year, notice, options.Exams, availableYears)
	}
	return ExamLookupForm{
		ServiceID: "exams", Connected: true,
		RequiredFields: []string{"exam", "year", "indexNumber"}, MissingFields: missing,
		AvailableYears: availableYears, Notice: notice,
		A2UI: messages,
	}, nil
}

type Guide struct {
	Status           string   `json:"status"`
	Exam             string   `json:"exam"`
	URL              string   `json:"url,omitempty"`
	Steps            []string `json:"steps"`
	Notice           string   `json:"notice"`
	YearAvailability string   `json:"yearAvailability"`
}

func ExamGuide(id string, options examoptions.Options) (Guide, error) {
	exam, ok := options.Find(strings.ToLower(strings.TrimSpace(id)))
	if !ok {
		return Guide{}, errors.New("choose an exam currently offered by the official result service")
	}
	labels := make([]string, 0, len(exam.Years))
	for _, year := range exam.Years {
		labels = append(labels, year.Label)
	}
	return Guide{Status: "interactive_lookup_available", Exam: exam.Name, Steps: []string{"Select an exact offered year label in the protected form.", "Enter your index number in the secure lookup form.", "Complete human verification in the chat window.", "Review the result returned by the Department of Examinations."}, Notice: "Your index number is sent directly to the official results portal. It is not included in the model conversation.", YearAvailability: "Currently offered by the official service at " + options.Source + ": " + strings.Join(labels, ", ") + ". Historical availability is not implied."}, nil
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

func Register(mux *http.ServeMux, optionClients ...*examoptions.Client) {
	var optionClient *examoptions.Client
	if len(optionClients) > 0 {
		optionClient = optionClients[0]
	}
	if optionClient == nil {
		optionClient = &examoptions.Client{}
	}
	mux.HandleFunc("GET /api/exam-options", func(w http.ResponseWriter, r *http.Request) {
		options, err := optionClient.Cached(r.Context())
		if err != nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "official examination options are unavailable"})
			return
		}
		writeJSON(w, http.StatusOK, options)
	})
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
			Exam      string `json:"exam"`
			Year      string `json:"year"`
			SurfaceID string `json:"surfaceId"`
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
		if input.SurfaceID != "" && !a2ui.ValidExamSurfaceID(input.SurfaceID) {
			writeJSON(w, 400, map[string]string{"error": "invalid exam form context"})
			return
		}
		options, err := optionClient.Cached(r.Context())
		if err != nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "official examination options are unavailable"})
			return
		}
		form, err := PrepareExamLookupFor(input.SurfaceID, input.Exam, input.Year, options)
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
