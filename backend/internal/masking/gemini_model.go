package masking

import (
	"context"
	"errors"
	"log"
	"strings"
	"time"

	"google.golang.org/genai"
)

// DefaultLayer2Model is the small, fast Gemini model used for layer 2.
// MASKING_LAYER2_MODEL overrides it.
const DefaultLayer2Model = "gemini-3.5-flash-lite"

// Layer2ModelFromEnv returns the configured layer 2 model name, or the default.
func Layer2ModelFromEnv(getenv func(string) string) string {
	if v := strings.TrimSpace(getenv("MASKING_LAYER2_MODEL")); v != "" {
		return v
	}
	return DefaultLayer2Model
}

type geminiModel struct {
	client *genai.Client
	name   string
}

// NewGeminiModel makes the layer 2 Model over the Gemini API.
func NewGeminiModel(ctx context.Context, apiKey, model string) (Model, error) {
	if strings.TrimSpace(model) == "" {
		model = DefaultLayer2Model
	}
	if apiKey == "" {
		return nil, errors.New("masking layer 2 needs a Gemini API key")
	}
	c, err := genai.NewClient(ctx, &genai.ClientConfig{APIKey: apiKey, Backend: genai.BackendGeminiAPI})
	if err != nil {
		return nil, err
	}
	return &geminiModel{client: c, name: model}, nil
}

func (g *geminiModel) GenerateJSON(ctx context.Context, instruction, text string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	temp := float32(0)
	resp, err := g.client.Models.GenerateContent(ctx, g.name, genai.Text(text), &genai.GenerateContentConfig{
		SystemInstruction: genai.NewContentFromText(instruction, genai.RoleUser),
		ResponseMIMEType:  "application/json",
		Temperature:       &temp,
	})
	if err != nil {
		// Log the model and status only: never the message text or the key.
		var apiErr genai.APIError
		if errors.As(err, &apiErr) {
			log.Printf("masking layer 2 request failed: model=%s status=%d", g.name, apiErr.Code)
		} else {
			log.Printf("masking layer 2 request failed: model=%s error=%T", g.name, err)
		}
		return "", err
	}
	return resp.Text(), nil
}
