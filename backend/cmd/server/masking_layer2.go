package main

import (
	"context"
	"log"
	"os"

	"gov-ai/backend/internal/masking"
)

// withLayer2 adds the Gemini classifier and extractor when GOOGLE_API_KEY is set.
// Without a key the chat is in demo mode or on another provider; layer 1 still runs.
func withLayer2(base masking.Masker) masking.Masker {
	key := os.Getenv("GOOGLE_API_KEY")
	if key == "" {
		return base
	}
	model, err := masking.NewGeminiModel(context.Background(), key, os.Getenv("MASKING_MODEL"))
	if err != nil {
		log.Fatal("cannot initialize masking layer 2: ", err)
	}
	m, err := masking.WithLayer2(base, model)
	if err != nil {
		log.Fatal("cannot initialize masking layer 2: ", err)
	}
	return m
}
