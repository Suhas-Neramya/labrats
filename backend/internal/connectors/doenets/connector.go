package doenets

import (
	"context"
	"errors"

	"gov-ai/backend/internal/connectors/contract"
	"gov-ai/backend/internal/examoptions"
	"gov-ai/backend/internal/lookups"
	"gov-ai/backend/internal/services"
)

// Connector is the Department of Examinations connector: candidate result
// lookups and public Department content. It is the reference connector.
type Connector struct {
	lookups *lookups.Client
	options *examoptions.Client
	content *Client
}

// NewConnector wires the connector. The lookup client's exam options are shared
// with the tools, so a missing options client is created once here.
func NewConnector(worker *lookups.Client, content *Client) *Connector {
	if worker.Options == nil {
		worker.Options = &examoptions.Client{}
	}
	if content == nil {
		content = NewClient(nil)
	}
	return &Connector{lookups: worker, options: worker.Options, content: content}
}

func (c *Connector) Agency() contract.Agency {
	return contract.Agency{
		ID:          "doenets",
		Name:        contract.I18n{En: "Department of Examinations", Si: "විභාග දෙපාර්තමේන්තුව", Ta: "பரீட்சைத் திணைக்களம்"},
		HomeURL:     "https://www.doenets.lk/",
		AccessNotes: "Results use the official result service with human verification. Public content comes from the official site's read-only API.",
	}
}

func (c *Connector) Services() []contract.Service {
	return []contract.Service{
		{
			ID: "exams", AgencyID: "doenets", Category: "education", Kind: contract.KindLookup, Connected: true,
			Title:   contract.I18n{En: "A/L, O/L and Grade 5 Scholarship results"},
			Summary: contract.I18n{En: "Look up examination results on the official result service. The user completes human verification in the chat."},
			Inputs: []contract.InputSpec{
				{Name: "exam", Label: contract.I18n{En: "Examination"}},
				{Name: "year", Label: contract.I18n{En: "Year"}},
				{Name: "indexNumber", Label: contract.I18n{En: "Index number"}, Sensitive: true},
			},
			HumanSteps: []contract.HumanStepKind{contract.StepCaptchaClick},
			Steps: []contract.I18n{
				{En: "Choose examination and year."},
				{En: "Submit index number through the in-chat secure form."},
				{En: "Complete the official portal's human verification."},
				{En: "Review the returned result."},
			},
			OfficialURL: "https://www.doenets.lk/examresults",
			Keywords:    []string{"exam", "examination", "result", "results", "a/l", "o/l", "advanced", "ordinary", "scholarship", "grade 5", "index"},
		},
		{
			ID: "doenets", AgencyID: "doenets", Category: "education", Kind: contract.KindInfo, Connected: true,
			Title:   contract.I18n{En: "Department of Examinations news, calendar and downloads"},
			Summary: contract.I18n{En: "Read public Department content: news, exam calendar, downloads, past papers, reports, statistics and notices."},
			Steps: []contract.I18n{
				{En: "Choose a section such as news, calendar or past papers."},
				{En: "Read the listed items and open the official documents."},
			},
			OfficialURL: "https://www.doenets.lk/",
			Keywords:    []string{"exam", "examination", "calendar", "timetable", "past paper", "past papers", "news", "download", "notice", "statistics"},
		},
	}
}

func (c *Connector) Tools() []contract.Tool {
	return []contract.Tool{
		contract.NewTool("doenets_list_sections", "List public Department of Examinations website sections and clearly identify read, protected lookup, and external-only workflows.", func(context.Context, struct{}) (any, error) {
			return map[string]any{"sections": ListSections()}, nil
		}),
		contract.NewTool("doenets_read_content", "Read current public Department of Examinations content from the verified official site. Supports published news, calendar, downloads, past papers, reports, statistics, notices and services. Never submits forms or performs candidate-result searches.", func(ctx context.Context, in struct {
			Section  string `json:"section"`
			Query    string `json:"query,omitempty"`
			Language string `json:"language,omitempty"`
			Limit    int    `json:"limit,omitempty"`
		}) (any, error) {
			return c.content.Read(ctx, in.Section, in.Query, in.Language, in.Limit)
		}),
		contract.NewTool("doenets_list_exam_services", "List examinations currently offered by the official result service. For exact year labels, use doenets_get_exam_options.", func(ctx context.Context, _ struct{}) (any, error) {
			options, err := c.options.Fetch(ctx)
			if err != nil {
				return nil, err
			}
			return map[string]any{"services": options.Exams}, nil
		}),
		contract.NewTool("doenets_get_exam_options", "Fetch the current official exam names and exact offered year labels from the Department of Examinations. Use to answer availability questions. This is read-only and does not start a candidate lookup.", func(ctx context.Context, _ struct{}) (any, error) {
			return c.options.Fetch(ctx)
		}),
		contract.NewTool("doenets_get_exam_service", "Read examination guidance and currently offered official year labels for al, ol or scholarship. Use for information questions; does not start a lookup or show a form.", func(ctx context.Context, in struct {
			Exam string `json:"exam"`
		}) (any, error) {
			options, err := c.options.Fetch(ctx)
			if err != nil {
				return nil, err
			}
			return services.ExamGuide(in.Exam, options)
		}),
		c.startLookupTool(),
		contract.NewTool("doenets_get_exam_lookup", "Read status of a started lookup. Private candidate details are displayed directly in the app, never returned to the agent.", func(ctx context.Context, in struct {
			ID string `json:"id"`
		}) (any, error) {
			out, err := c.lookups.Get(ctx, in.ID)
			if err != nil {
				return nil, err
			}
			return map[string]any{"id": out.ID, "status": out.Status, "message": "Lookup status updated. Any private results are available only in the app result card."}, nil
		}),
	}
}

// startLookupTool is the lookup start tool with the checks its form shows. The
// index number is marked sensitive, so the generated form collects it in the
// protected field and the agent never sees it. The year stays free text with a
// shape check: Start still matches it to the official labels live.
func (c *Connector) startLookupTool() contract.Tool {
	tool := contract.NewTool("doenets_start_exam_lookup", "Start a results lookup on the fixed Department of Examinations portal. Requires an exact official offered year label and numeric index number (8 digits for O/L; 7 for A/L or scholarship). Never use passwords or NICs. The user completes human verification in the chat UI.", func(ctx context.Context, in lookups.Request) (any, error) {
		return c.lookups.Start(ctx, in)
	})
	props := tool.InputSchema.Properties
	props["exam"].Title, props["exam"].Enum = "Examination", []any{"al", "ol", "scholarship"}
	props["year"].Title, props["year"].Pattern = "Year", `^\d{4}(\(\d{4}\))?$`
	props["indexNumber"].Title, props["indexNumber"].Pattern = "Index number", `^\d{7,8}$`
	props["indexNumber"].Extra = map[string]any{"x-govai-protected": "sensitive"}
	return tool
}

// ServiceForm returns the trusted forms: the exam lookup form for "exams" and
// the public service browser for "doenets".
func (c *Connector) ServiceForm(ctx context.Context, serviceID string, args map[string]any) (contract.Result, error) {
	switch serviceID {
	case "doenets":
		return contract.Result{Data: map[string]any{"serviceId": "doenets", "connected": true, "a2ui": Form()}}, nil
	case "exams":
		var in struct {
			Exam string `json:"exam"`
			Year string `json:"year"`
		}
		if err := contract.Decode(args, &in); err != nil {
			return contract.Result{}, err
		}
		options, err := c.options.Fetch(ctx)
		if err != nil {
			return contract.Result{}, err
		}
		form, err := services.PrepareExamLookup(in.Exam, in.Year, options)
		return contract.Result{Data: form}, err
	}
	return contract.Result{}, errors.New("unknown service id")
}
