# Exam results browser worker

This local Playwright worker owns one isolated browser context per lookup and binds only to `127.0.0.1:8081`. It opens the fixed official Department of Examinations page at `https://www.doenets.lk/examresults`, selects the requested exam and year, fills the index number, then pauses for a person to complete the official hCaptcha. It submits only after hCaptcha supplies a response token in that same page context.

It does not solve CAPTCHA challenges or extract/replay their verification tokens. `GET /lookups/:id/verification` returns a PNG screenshot clipped to the visible hCaptcha iframe. Click coordinates refer to that image and are mapped back to its browser rectangle. Include the returned `viewportId` with clicks so stale images cannot be mapped to a changed challenge viewport. If the iframe is hidden, off-screen, or otherwise cannot be captured as a CAPTCHA-only viewport, the worker returns an error. Screenshot bytes are not included in lookup state and should only be fetched by the chat UI.

## Run

```sh
npm install
npx playwright install chromium
npm start
```

Set `PORT` to change the port; the bind address stays loopback unless `HOST` is set (the container image sets it to `0.0.0.0` for Cloud Run). Requires Node.js 20 or newer.

## API

- `POST /lookups` — JSON `{ "exam": "al" | "ol" | "scholarship", "year": "2025", "indexNumber": "..." }`; returns `id`, `status`, `message`.
- `GET /lookups/:id` — current status and, only when obtained, the real result fields.
- `GET /lookups/:id/verification` — `{ image, width, height, viewportId }`, where `image` is base64 PNG for the CAPTCHA iframe only.
- `POST /lookups/:id/input` — `{ "type":"click", "x":number, "y":number, "viewportId":"..." }`, `{ "type":"key", "key":"Enter" }`, or `{ "type":"text", "text":"..." }`.
- `DELETE /lookups/:id` — closes that lookup's browser context.

Lookups use unguessable 256-bit capability IDs, expire after 10 minutes, and are limited to four active contexts. Requests have a 16 KB body limit; page navigation and result waits are bounded. The worker accepts no target URL or script from callers. Closing or expiring a lookup destroys its context and cookies.

## Checks

`npm test` runs local Playwright fixture checks for the prepared form, CAPTCHA image coordinate mapping and interaction, result extraction, invalid input, and unknown lookup IDs. The fixture uses a local test iframe; it is not a CAPTCHA solver. A live smoke should stop at the portal's CAPTCHA screen and must not submit a lookup without a human completing it.

## Limits

Form preparation and submission run in the background; clients poll status so slow navigation does not consume a long HTTP request. The official JSON response must match the requested year and index number, and the result card must be visible before reporting success.

The official portal controls available exam years, form behavior, hCaptcha layout, and result markup. If those change, the worker fails with an actionable message rather than inventing result data. Subject extraction is based on visible result table cells; candidate names are taken from the visible result text. This worker handles only the index lookup path.
