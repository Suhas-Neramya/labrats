# Browser worker

A general Playwright worker for portals with no API. It runs one site script per job in its own isolated browser context, with a normal desktop Chrome User-Agent. It hands steps only a person can do back to the caller. It binds only to `127.0.0.1:8081`. DoENETS exam results (`sites/doenets.js`) is the first site; eBMD certificate copy (`sites/ebmd.js`) is the second.

It never solves CAPTCHA challenges or extracts and replays their tokens. A person answers every human step.

## Run

```sh
npm install
npx playwright install chromium
npm start
```

Set `PORT` to change the port; the bind address stays loopback unless `HOST` is set (the container image sets it to `0.0.0.0` for Cloud Run). Requires Node.js 20 or newer.

## API

Callers name a site by id; no request carries a URL or script. A job's main frame may navigate only to its site's origin.

- `POST /jobs`: `{ "site": "doenets", "input": {...} }`; returns `{ id, status, message }`. Unknown site: 404. Input rejected by the site script: 400.
- `GET /jobs/:id`: `{ id, status, message, pending?, result? }`. `status` is `running`, `needs_input`, `done` or `failed`. `pending` is `{ kind, prompt?, image }`, where `kind` is `captcha_click`, `captcha_image`, `otp` or `confirm`; `image` is true when `GET .../step/image` has a picture.
- `GET /jobs/:id/step/image`: `{ image, width, height, viewportId }`, a base64 PNG of the challenge only.
- `POST /jobs/:id/step`: the person's answer, in the shape the pending kind needs:
  - `captcha_click`: `{ "type":"click", "x", "y", "viewportId" }` (coordinates refer to the image), `{ "type":"key", "key" }` or `{ "type":"text", "text" }`. The step ends when the page shows the challenge is solved.
  - `captcha_image`: `{ "type":"text", "text" }`
  - `otp`: `{ "type":"otp", "text" }`
  - `confirm`: `{ "type":"confirm", "confirm": true | false }`
- `DELETE /jobs/:id`: closes the job's browser context.

`/lookups` (`POST`, `GET /:id`, `GET /:id/verification`, `POST /:id/input`, `DELETE /:id`) is the DoENETS wire the Go backend still uses; it runs on the same worker with the old status names.

Job ids are unguessable 256-bit capabilities. Jobs expire after 10 minutes and at most four run at once. Request bodies are limited to 16 KB. Answers are passed to the site script and dropped; they are not stored or logged. An error that is not marked `safe` is replaced by a generic message, because Playwright errors can echo typed values.

## Add a site

Add `sites/<name>.js` exporting `{ id, origin, parse(input), run(ctx, input) }` and one line in `sites/index.js`. `parse` validates input (throw `safe(msg, 400)`); `run` drives `ctx.page`, reports `ctx.progress(msg)`, pauses with `await ctx.ask({ kind, prompt, frame, solved })`, and returns the result. See `worker.js` for the ask kinds and `test/stub-site.js` for a small site. Run a human `confirm` before any submit that changes data.

## Checks

`npm test` needs Chromium (use the Playwright image). Tests use local fixtures only; they never call a live site and never solve a CAPTCHA. A live smoke should stop at the portal's CAPTCHA.

## Limits

The official portals control their layout and challenges. When a page no longer matches, the script fails with an actionable message rather than inventing data.
