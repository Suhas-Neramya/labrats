package chat

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/agent/llmagent"
	"google.golang.org/adk/v2/model"
	"google.golang.org/adk/v2/model/gemini"
	"google.golang.org/adk/v2/model/openaimodel"
	"google.golang.org/adk/v2/runner"
	"google.golang.org/adk/v2/session"
	"google.golang.org/adk/v2/tool"
	"google.golang.org/genai"
	"gov-ai/backend/internal/mcpserver"
	"gov-ai/backend/internal/services"
)

type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type Client struct {
	agent    agent.Agent
	provider string
	stop     func()
}

func New(ctx context.Context, key, modelName string) (*Client, error) {
	if key == "" {
		return &Client{}, nil
	}
	m, err := gemini.NewModel(ctx, modelName, &genai.ClientConfig{APIKey: key, Backend: genai.BackendGeminiAPI})
	if err != nil {
		return nil, err
	}
	return NewWithModel(m)
}

// NewWithProvider selects the server-side provider; an absent key keeps demo mode.
func NewWithProvider(ctx context.Context, provider, key, modelName string) (*Client, error) {
	return NewWithProviderAndMCP(ctx, provider, key, modelName, mcpserver.New(mcpserver.DefaultWorker()))
}

func NewWithProviderAndMCP(ctx context.Context, provider, key, modelName string, mcp *mcpserver.Server) (*Client, error) {
	switch provider {
	case "", "gemini":
		if modelName == "" {
			modelName = "gemini-flash-latest"
		}
		if key == "" {
			return &Client{}, nil
		}
		m, err := gemini.NewModel(ctx, modelName, &genai.ClientConfig{APIKey: key, Backend: genai.BackendGeminiAPI})
		if err != nil {
			return nil, err
		}
		return NewWithMCPServer(m, mcp)
	case "openrouter":
		if key == "" {
			return &Client{}, nil
		}
		if modelName == "" {
			modelName = "google/gemini-3.8-flash"
		}
		m, err := openaimodel.NewModel(ctx, modelName, &openaimodel.ClientConfig{
			APIKey: key, BaseURL: "https://openrouter.ai/api/v1", API: openaimodel.APIChatCompletions,
		})
		if err != nil {
			return nil, err
		}
		c, err := NewWithMCPServer(m, mcp)
		if err != nil {
			return nil, err
		}
		c.provider = "openrouter"
		return c, nil
	default:
		return nil, errors.New("AI_PROVIDER must be gemini or openrouter")
	}
}

func NewWithModel(m model.LLM) (*Client, error) {
	return NewWithMCPServer(m, mcpserver.New(mcpserver.DefaultWorker()))
}

func NewWithMCPServer(m model.LLM, server *mcpserver.Server) (*Client, error) {
	mcpCtx, cancel := context.WithCancel(context.Background())
	ts, stop, err := server.NewADKToolset(mcpCtx)
	if err != nil {
		cancel()
		return nil, err
	}
	a, err := llmagent.New(llmagent.Config{
		Name: "citizen_assistant", Model: m,
		Instruction: `You are Gov AI, a helpful assistant for Sri Lankan examination results. Reply in the user's language when possible. Use list_exam_services and get_exam_service for guidance. For an explicitly requested result lookup, collect exam (al/ol/scholarship), year and index number. Explain that these identifiers are sent to the configured AI provider and Department of Examinations, then call start_exam_lookup. Never request passwords or NICs. Do not repeat personal identifiers in your response. A human completes verification in the chat UI. Use get_exam_lookup only with an id returned by start_exam_lookup. Never invent grades, candidate details, publication status or completed actions. For unrelated services explain they are not connected yet. Keep responses concise. Keep the entire workflow in this chat. Never redirect the user to another website. Do not claim a lookup service is unavailable unless a tool actually reports an error; explain the error and offer to retry. After starting a lookup, leave progress and human verification to the in-chat lookup card.`,
		Toolsets:    []tool.Toolset{ts}, GenerateContentConfig: &genai.GenerateContentConfig{MaxOutputTokens: 1500},
	})
	if err != nil {
		cancel()
		stop()
		return nil, err
	}
	return &Client{agent: a, provider: "gemini", stop: func() { cancel(); stop() }}, nil
}

func (c *Client) Mode() string {
	if c.agent == nil {
		return "demo"
	}
	return c.provider
}

func (c *Client) Close() {
	if c.stop != nil {
		c.stop()
		c.stop = nil
	}
}

func Validate(messages []Message) error {
	if len(messages) == 0 || len(messages) > 21 || len(messages)%2 == 0 {
		return errors.New("send up to 21 alternating messages, ending with a user message")
	}
	for i, m := range messages {
		role := "user"
		if i%2 == 1 {
			role = "assistant"
		}
		if m.Role != role || strings.TrimSpace(m.Content) == "" || len(m.Content) > 8000 {
			return errors.New("invalid message role or content (maximum 8000 bytes each)")
		}
	}
	return nil
}

func (c *Client) Reply(ctx context.Context, messages []Message) (string, error) {
	answer, _, err := c.ReplyWithLookup(ctx, messages)
	return answer, err
}

func (c *Client) ReplyWithLookup(ctx context.Context, messages []Message) (string, string, error) {
	if err := Validate(messages); err != nil {
		return "", "", err
	}
	if c.agent == nil {
		last := strings.ToLower(messages[len(messages)-1].Content)
		id := ""
		switch {
		case strings.Contains(last, "a/l"), strings.Contains(last, "advanced"):
			id = "al"
		case strings.Contains(last, "o/l"), strings.Contains(last, "ordinary"):
			id = "ol"
		case strings.Contains(last, "scholarship"), strings.Contains(last, "grade 5"):
			id = "scholarship"
		}
		if id == "" {
			return "Demo mode · I can guide you to the official examination results portal. Ask about G.C.E. A/L, G.C.E. O/L, or Grade 5 Scholarship. Add an API key for the selected provider to enable AI conversation. No results are retrieved in this prototype.", "", nil
		}
		g, _ := services.ExamGuide(id)
		return fmt.Sprintf("Demo mode · For %s, AI lookup is not enabled in demo mode. Configure an AI provider to start a lookup and complete verification inside the chat. No results have been retrieved here. The portal determines which results are available.", g.Exam), "", nil
	}
	// Each request owns its session; histories are bounded and never shared between visitors.
	svc := session.InMemoryService()
	s, err := svc.Create(ctx, &session.CreateRequest{AppName: "gov_ai", UserID: "visitor"})
	if err != nil {
		return "", "", err
	}
	for _, msg := range messages[:len(messages)-1] {
		role, author := "user", "user"
		if msg.Role == "assistant" {
			role, author = "model", c.agent.Name()
		}
		ev := session.NewEvent(ctx, "")
		ev.Author = author
		ev.LLMResponse.Content = genai.NewContentFromText(msg.Content, genai.Role(role))
		if err := svc.AppendEvent(ctx, s.Session, ev); err != nil {
			return "", "", err
		}
	}
	r, err := runner.New(runner.Config{AppName: "gov_ai", Agent: c.agent, SessionService: svc})
	if err != nil {
		return "", "", err
	}
	var response strings.Builder
	lookupID := ""
	for ev, err := range r.Run(ctx, "visitor", s.Session.ID(), genai.NewContentFromText(messages[len(messages)-1].Content, genai.RoleUser), agent.RunConfig{MaxLLMCalls: 4}) {
		if err != nil {
			return "", "", err
		}
		if ev != nil && ev.Content != nil {
			for _, p := range ev.Content.Parts {
				if p.FunctionResponse != nil && p.FunctionResponse.Name == "start_exam_lookup" {
					lookupID = findLookupID(p.FunctionResponse.Response)
					if lookupID != "" {
						return "Your lookup has started. Follow its status and complete any verification in the card below.", lookupID, nil
					}
				}
			}
		}
		if ev != nil && ev.IsFinalResponse() && ev.Content != nil {
			for _, p := range ev.Content.Parts {
				if !p.Thought {
					response.WriteString(p.Text)
				}
			}
		}
	}
	if response.Len() == 0 {
		return "", "", errors.New("model returned no text")
	}
	return response.String(), lookupID, nil
}

func findLookupID(value any) string {
	switch v := value.(type) {
	case map[string]any:
		if failed, _ := v["isError"].(bool); failed {
			return ""
		}
		if id, ok := v["id"].(string); ok && len(id) >= 16 {
			switch v["status"] {
			case "loading", "awaiting_verification", "complete", "failed":
				return id
			}
		}
		for _, child := range v {
			if id := findLookupID(child); id != "" {
				return id
			}
		}
	case []any:
		for _, child := range v {
			if id := findLookupID(child); id != "" {
				return id
			}
		}
	}
	return ""
}
