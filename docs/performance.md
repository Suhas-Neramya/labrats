# Performance

Measured on 2026-11-30 against commit `3f97053`.

| | Before | After |
| --- | --- | --- |
| Exam options HTTP route, repeat request | 53 ms | 5 ms |
| News listing HTTP route, repeat request | 185 ms | 5 ms |
| First visit, transferred | 547 KB | 135 KB |
| First contentful paint (1.6 Mbps, 150 ms latency) | 1,016 ms | 744 to 808 ms |
| Backend image | 3.73 GB | 93 MB |
| Frontend image | 1.74 GB | 21 MB |

Paint times are single runs and vary.

## Scope

- Only the HTTP routes used by the UI are cached: one minute for exam options, five for listings. The chat agent, MCP tools and lookup start read live.
- The system prompt, agent tools, conversation history and replies are unchanged from `3f97053`, so model token use per turn is unchanged too.
