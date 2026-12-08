# Relax AGENTS.md rule 8 (no prompt or tool changes)

Type: grilling
Status: resolved

## Question

Rule 8 forbids changing the prompt, agent tools, or what the model receives without explicit approval. Masking, GOVAIMCP and A2UI all have to change these. What replaces the rule (for example prompt changes need eval tests plus one reviewer), and who signs off?

## Answer

Decided by the user on 2026-12-08: replace rule 8. Prompt and tool changes are allowed when the chat tests pass and one teammate reviews the PR.
