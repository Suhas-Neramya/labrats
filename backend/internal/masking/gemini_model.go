package masking

import (
	"context"
	"errors"
	"strings"
	"time"

	"google.golang.org/genai"
)

// DefaultLayer2Model is the small, fast Gemini model used for layer 2.
const DefaultLayer2Model = "gemini-2.5-flash-lite"

type geminiModel struct {
	client *genai.Client
	name   string
}

// NewGeminiModel makes the layer 2 Model over the Gemini API.
func NewGeminiModel(ctx context.Context, apiKey, name string) (Model, error) {
	if apiKey == "" {
		return nil, errors.New("masking layer 2 needs a Gemini API key")
	}
	if name == "" {
		name = DefaultLayer2Model
	}
	c, err := genai.NewClient(ctx, &genai.ClientConfig{APIKey: apiKey, Backend: genai.BackendGeminiAPI})
	if err != nil {
		return nil, err
	}
	return &geminiModel{client: c, name: name}, nil
}

// GenerateJSON sends one request holding only the instruction and the text.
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
		return "", err
	}
	out := strings.TrimSpace(resp.Text())
	if out == "" {
		return "", errors.New("empty answer")
	}
	return out, nil
}
