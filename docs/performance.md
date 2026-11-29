# Performance and token cost

Measured on 2026-11-30 against commit `3f97053`. Token figures are request bytes divided by four from the scripted-model test, so use them as ratios. They are not provider billing data; no live model was called.

| Model input per chat turn | Before | After | Reduction |
| --- | --- | --- | --- |
| Greeting | 2,223 | 1,097 | 2.0x |
| Exam years, tool still called | 4,615 | 2,363 | 2.0x |
| Exam years, if answered from inlined options | 4,615 | about 1,100 | about 4x |
| Latest news (20-notice fixture) | 9,302 | 2,803 | 3.3x |
| Ten-exchange conversation | 5,327 | 2,031 | 2.6x |
| Identical public question within 5 minutes | 1 or more calls | 0 calls | no model cost |

| Elsewhere | Before | After |
| --- | --- | --- |
| Exam options, repeat request | 53 ms | 5 ms |
| News listing, repeat request | 185 ms | 5 ms |
| First visit, transferred | 547 KB | 135 KB |
| First contentful paint (1.6 Mbps, 150 ms latency) | 1,016 ms | 744 to 808 ms |
| Backend image | 3.73 GB | 93 MB |
| Frontend image | 1.74 GB | 21 MB |

Paint times are single runs and vary.

## Trade-offs

- The agent sees the newest exchanges up to 4,000 bytes, always including the latest. It may forget earlier details in long chats.
- News summaries are cut to 280 characters and lists default to five items, for the agent and for external MCP clients. The UI still shows more.
- Cached answers can be five minutes old, on top of up to five minutes for listings.
- The shorter instruction has not been evaluated against a live model. Try the main scenarios with your provider before release.
- Selected documents are still sent in full (up to 50,000 bytes) every turn. This is the largest remaining cost.

Run `cd backend && go test ./internal/chat -run Budget -v` to reproduce the token figures.
