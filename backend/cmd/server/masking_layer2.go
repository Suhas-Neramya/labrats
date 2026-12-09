package main

import (
	"context"
	"log"
	"os"

	"gov-ai/backend/internal/masking"
)

func withLayer2(base masking.Masker) masking.Masker {
	key := os.Getenv("GOOGLE_API_KEY")
	if key == "" {
		if os.Getenv("AI_PROVIDER") == "openrouter" && os.Getenv("OPENROUTER_API_KEY") != "" {
			log.Fatal("masking layer 2 needs GOOGLE_API_KEY even when chat runs on OpenRouter")
		}
		log.Print("masking layer 2 is off: GOOGLE_API_KEY is not set, only layer 1 runs")
		return base
	}
	model, err := masking.NewGeminiModel(context.Background(), key, masking.Layer2ModelFromEnv(os.Getenv))
	if err != nil {
		log.Fatal("cannot initialize masking layer 2: ", err)
	}
	m, err := masking.WithLayer2(base, model)
	if err != nil {
		log.Fatal("cannot initialize masking layer 2: ", err)
	}
	return m
}
