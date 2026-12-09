import { createServer } from 'node:http';
import { randomBytes } from 'node:crypto';
import { chromium } from 'playwright';

// Loopback unless the container sets HOST (the Cloud Run worker listens on all interfaces behind IAM).
const HOST = process.env.HOST || '127.0.0.1';
const PORT = Number(process.env.PORT || 8081);
const TARGET = 'https://www.doenets.lk/examresults';
const TTL_MS = 10 * 60_000;
const MAX_LOOKUPS = 4;
const MAX_BODY = 16 * 1024;
const PAGE_TIMEOUT = 25_000;
const RESULT_TIMEOUT = 18_000;
const resultNames = { al: 'G.C.E. (A/L)', ol: 'G.C.E. (O/L)', scholarship: 'Grade 5 Scholarship' };

const json = (res, status, body) => {
  res.writeHead(status, { 'content-type': 'application/json; charset=utf-8', 'cache-control': 'no-store' });
  res.end(JSON.stringify(body));
};
const err = (res, status, message) => json(res, status, { error: message });
const uuid = () => randomBytes(32).toString('base64url');

export function mapScreenshotPoint(rect, width, height, x, y) {
  if (![rect?.x, rect?.y, rect?.width, rect?.height, width, height, x, y].every(Number.isFinite) || width <= 0 || height <= 0 || rect.width <= 0 || rect.height <= 0 || x < 0 || y < 0 || x >= width || y >= height) {
    throw new Error('Input coordinates are outside the CAPTCHA image');
  }
  return { x: rect.x + (x / width) * rect.width, y: rect.y + (y / height) * rect.height };
}

export function parseResult(text, exam, year) {
  const clean = text.replace(/\u00a0/g, ' ').trim();
  if (!clean || /no result|invalid index|not found|error occurred|failed/i.test(clean)) return null;
  const subjects = [];
  const lines = clean.split(/\n+/).map(s => s.trim()).filter(Boolean);
  for (let i = 0; i < lines.length; i++) {
    const line = lines[i];
    const pair = line.match(/^(.+?)\s{2,}([A-FSOW-]{1,3})$/i);
    const tablePair = line.match(/^(.+?)\s*[|:]\s*([A-FSOW-]{1,3})$/i);
    const match = pair || tablePair;
    if (match && !/subject|grade|result/i.test(match[1])) subjects.push({ subject: match[1].trim(), grade: match[2].toUpperCase() });
  }
  const candidateName = lines.find(s => /^(name|student name)\s*:/i.test(s))?.replace(/^[^:]+:\s*/, '');
  return { exam: resultNames[exam], year, subjects, ...(candidateName ? { candidateName } : {}), details: clean.slice(0, 4000) };
}

export function parseOfficialResponse(data, exam, year, indexNumber) {
  if (!data || typeof data !== 'object' || data.errMsge) return null;
  if (String(data.year).trim() !== year || String(data.indexNo).trim() !== indexNumber) {
    throw new Error('The official response does not match the requested year and candidate. No result will be displayed.');
  }
  const subjects = Array.isArray(data.subjectResults) ? data.subjectResults.map(item => {
    if (typeof item.subjectName !== 'string' || !item.subjectName.trim() || !['string', 'number'].includes(typeof item.subjectResult)) throw new Error('The official subject result format has changed.');
    return { subject: item.subjectName.trim().slice(0, 150), grade: String(item.subjectResult).slice(0, 20) };
  }) : [];
  if (exam === 'scholarship' && data.marks != null) subjects.push({ subject: 'Total marks', grade: String(data.marks).slice(0, 20) });
  if (!subjects.length) throw new Error('The official response did not include recognized result fields.');
  const details = ['districtRank', 'islandRank', 'zScore', 'stream', 'status'].filter(key => data[key] != null && data[key] !== '').map(key => `${key}: ${String(data[key]).slice(0, 150)}`).join('\n');
  return { exam: resultNames[exam], year, subjects, ...(typeof data.name === 'string' ? { candidateName: data.name.slice(0, 200) } : {}), ...(details ? { details } : {}) };
}

function failureMessage(pageText) {
  const candidates = pageText.split(/\n+/).map(s => s.trim()).filter(Boolean);
  return candidates.find(s => /invalid|not found|no result|incorrect|error|unable/i.test(s))?.slice(0, 300) || 'The official site did not show a result. Check the details and try again.';
}

export function createManager({ browserType = chromium, targetUrl = TARGET, detailsApiUrl = 'https://result.doenets.lk/result/service/examDetails', now = Date.now } = {}) {
  const entries = new Map();
  let browserPromise;
  let pending = 0;
  const reaper = setInterval(() => { prune().catch(() => {}); }, 30_000);
  reaper.unref();
  const getBrowser = () => browserPromise ||= browserType.launch({ headless: true }).catch(error => { browserPromise = undefined; throw error; });

  async function dispose(entry) {
    entries.delete(entry.id);
    await entry.context.close().catch(() => {});
  }
  async function prune() {
    for (const entry of entries.values()) if (now() - entry.createdAt > TTL_MS) await dispose(entry);
  }

  async function submit(entry) {
    try {
      const page = entry.page;
      const official = new URL(targetUrl).origin === new URL(TARGET).origin;
      const endpoint = { al: 'AlResult', ol: 'OlResult', scholarship: 'GvResult' }[entry.exam];
      const responsePromise = official ? page.waitForResponse(response => {
        const url = new URL(response.url());
        return url.origin === 'https://result.doenets.lk' && url.pathname === `/result/service/${endpoint}`;
      }, { timeout: RESULT_TIMEOUT }).catch(() => null) : Promise.resolve(null);
      await page.locator('button.search-submit-btn').filter({ hasText: 'Submit' }).click({ timeout: 3000 });
      const response = await responsePromise;
      if (official && (!response || !response.ok())) throw new Error('The official site did not return a successful results response. Start a fresh lookup and verify again.');
      const data = response ? await response.json() : null;
      if (data?.errMsge) throw new Error(String(data.errMsge).slice(0, 250));
      await page.waitForFunction(() => !!document.querySelector('.result-close, #official-result') || /invalid|no result|not found|error/i.test(document.body.innerText), null, { timeout: RESULT_TIMEOUT }).catch(() => {});
      const resultElement = page.locator('#official-result, .card.watermark').filter({ has: page.locator('.result-close') }).first();
      if (await resultElement.count() === 0 || !await resultElement.isVisible()) throw new Error('The official page did not display a result. Check the lookup details and try again.');
      const text = await resultElement.innerText();
      const parsed = official ? parseOfficialResponse(data, entry.exam, entry.year, entry.indexNumber) : parseResult(text, entry.exam, entry.year);
      if (!parsed) throw new Error(failureMessage(text));
      if (!official) {
        const subjects = await resultElement.locator('table tr').evaluateAll(rows => rows.map(row => [...row.querySelectorAll('td')].map(cell => cell.innerText.trim())).filter(cells => cells.length >= 2).map(cells => ({ subject: cells[0], grade: cells.at(-1) })).filter(r => r.subject && /^[A-FSOW-]{1,3}$/i.test(r.grade)));
        if (subjects.length) parsed.subjects = subjects;
      }
      entry.result = parsed;
      entry.message = 'Result retrieved from the official Department of Examinations site.';
      entry.status = 'complete';
    } catch (e) {
      entry.status = 'failed';
      entry.message = `The official lookup could not finish: ${e.message}`.slice(0, 400);
    }
  }

  async function snapshot(entry) {
    if (entry.status === 'awaiting_verification') {
      const token = await entry.page.locator('textarea[name="h-captcha-response"]').first().inputValue({ timeout: 700 }).catch(() => '');
      if (token && entry.status === 'awaiting_verification') {
        entry.status = 'loading';
        entry.message = 'Verification completed. Waiting for the official result.';
        void submit(entry);
      }
    }
    return publicState(entry);
  }

  function publicState(entry) {
    return { id: entry.id, status: entry.status, message: entry.message, ...(entry.result ? { result: entry.result } : {}) };
  }

  async function start(request) {
    await prune();
    const { exam, year, indexNumber } = request && typeof request === 'object' ? request : {};
    if (!['al', 'ol', 'scholarship'].includes(exam)) throw Object.assign(new Error('exam must be al, ol, or scholarship'), { status: 400 });
    if (typeof year !== 'string' || !/^\d{4}$/.test(year)) throw Object.assign(new Error('year must be a four digit year'), { status: 400 });
    const indexLength = exam === 'ol' ? 8 : 7;
    if (typeof indexNumber !== 'string' || !new RegExp(`^\\d{${indexLength}}$`).test(indexNumber)) throw Object.assign(new Error(`indexNumber must be ${indexLength} digits for this exam`), { status: 400 });
    if (entries.size + pending >= MAX_LOOKUPS) throw Object.assign(new Error('The browser adapter is at capacity. Try again shortly.'), { status: 429 });
    pending++;
    let entry;
    try {
      const browser = await getBrowser();
      const context = await browser.newContext({ viewport: { width: 1280, height: 1200 }, deviceScaleFactor: 1 });
      const page = await context.newPage();
      page.setDefaultTimeout(10_000);
      const id = uuid();
      entry = { id, exam, year, indexNumber, context, page, createdAt: now(), status: 'loading', message: 'Opening the official exam results page.' };
      entries.set(id, entry);
      void (async () => {
        try {
          const detailsResponse = detailsApiUrl ? page.waitForResponse(response => response.url() === detailsApiUrl && response.ok(), { timeout: 12_000 }).catch(e => e) : Promise.resolve();
          await page.goto(targetUrl, { waitUntil: 'domcontentloaded', timeout: PAGE_TIMEOUT });
          await page.locator('select').nth(0).waitFor({ state: 'visible', timeout: 15_000 });
          const details = await detailsResponse;
          if (details instanceof Error) throw details;
          if (!page.url().startsWith(new URL(targetUrl).origin)) throw new Error('The official page navigated outside its expected origin.');
          const examValue = exam === 'scholarship' ? 'sc' : exam;
          await page.locator('select').nth(0).selectOption(examValue);
          await page.waitForFunction(() => {
            const s = document.querySelectorAll('select')[1];
            return !!s && !s.disabled && [...s.options].some(o => o.value !== 'default' && o.textContent.trim());
          }, null, { timeout: 12_000 });
          const yearSelect = page.locator('select').nth(1);
          const years = await yearSelect.locator('option').evaluateAll(options => options.map(o => o.textContent.trim()).filter(Boolean));
          const selectedYear = years.find(label => label === year || label.startsWith(`${year}(`) || label.endsWith(`(${year})`));
          if (!selectedYear) throw new Error(`The official site offers ${years.join(', ') || 'no years'} for this exam, not ${year}.`);
          await yearSelect.selectOption({ label: selectedYear });
          const indexSelect = page.locator('select').nth(2);
          if (await indexSelect.isEnabled()) await indexSelect.selectOption('index');
          const input = page.locator('input[name="examIndexNo"]');
          await input.fill(indexNumber);
          await page.locator('iframe[title*="hCaptcha"]').first().waitFor({ state: 'attached', timeout: 12_000 });
          entry.status = 'awaiting_verification';
          entry.message = 'Complete the CAPTCHA in the chat to continue. The official result will be shown here after submission.';

        } catch (error) {
          entry.status = 'failed';
          entry.message = `Could not prepare the official results form: ${error.message}`.slice(0, 400);
          await context.close().catch(() => {});
        }
      })();
      return publicState(entry);
    } catch (e) {
      if (entry) await dispose(entry);
      throw Object.assign(new Error(`Could not prepare the official results form: ${e.message}`), { status: 502 });
    } finally { pending--; }
  }

  async function get(id) {
    await prune();
    const entry = entries.get(id);
    if (!entry) throw Object.assign(new Error('Lookup not found or expired'), { status: 404 });
    return snapshot(entry);
  }

  async function verification(id) {
    await prune();
    const entry = entries.get(id);
    if (!entry) throw Object.assign(new Error('Lookup not found or expired'), { status: 404 });
    await snapshot(entry);
    if (entry.status !== 'awaiting_verification') throw Object.assign(new Error('This lookup is no longer waiting for CAPTCHA input'), { status: 409 });
    const frames = entry.page.locator('iframe[title*="hCaptcha"]');
    const count = await frames.count();
    const visible = [];
    for (let i = 0; i < count; i++) {
      const frame = frames.nth(i);
      const box = await frame.boundingBox();
      if (box && box.width > 0 && box.height > 0 && box.x >= 0 && box.y >= 0 && box.x + box.width <= 1280 && box.y + box.height <= 1200) visible.push({ frame, box });
    }
    const item = visible.sort((a, b) => b.box.width * b.box.height - a.box.width * a.box.height)[0];
    if (!item) throw Object.assign(new Error('The official site did not expose a visible CAPTCHA viewport. Reload the lookup and try again.'), { status: 502 });
    const image = await item.frame.screenshot({ type: 'png', timeout: 5000 });
    const rect = { x: item.box.x, y: item.box.y, width: item.box.width, height: item.box.height };
    const geometry = JSON.stringify(rect);
    if (entry.viewport?.geometry !== geometry) entry.viewport = { rect, geometry, viewportId: uuid(), width: Math.round(item.box.width), height: Math.round(item.box.height) };
    return { image: image.toString('base64'), ...entry.viewport };
  }

  async function input(id, body) {
    await prune();
    const entry = entries.get(id);
    if (!entry) throw Object.assign(new Error('Lookup not found or expired'), { status: 404 });
    await snapshot(entry);
    if (entry.status !== 'awaiting_verification') throw Object.assign(new Error('This lookup is no longer waiting for CAPTCHA input'), { status: 409 });
    if (!body || !['click', 'key', 'text'].includes(body.type)) throw Object.assign(new Error('type must be click, key, or text'), { status: 400 });
    if (body.type === 'click') {
      const { rect, width, height, viewportId } = entry.viewport || {};
      if (!rect || body.viewportId !== viewportId) throw Object.assign(new Error('Verification view changed. Wait for the image to refresh and try again.'), { status: 409 });
      const point = mapScreenshotPoint(rect, width, height, body.x, body.y);
      await entry.page.mouse.click(point.x, point.y);
    } else if (body.type === 'text') {
      if (typeof body.text !== 'string' || body.text.length > 500) throw Object.assign(new Error('text must be a string of at most 500 characters'), { status: 400 });
      await entry.page.keyboard.type(body.text, { delay: 20 });
    } else {
      const allowed = new Set(['Enter', 'Tab', 'Backspace', 'Delete', 'ArrowUp', 'ArrowDown', 'ArrowLeft', 'ArrowRight', 'Space']);
      if (typeof body.key !== 'string' || (!allowed.has(body.key) && !/^[a-zA-Z0-9]$/.test(body.key))) throw Object.assign(new Error('key is not an allowed single key'), { status: 400 });
      await entry.page.keyboard.press(body.key);
    }
    return snapshot(entry);
  }

  async function remove(id) {
    const entry = entries.get(id);
    if (entry) await dispose(entry);
  }
  async function close() {
    clearInterval(reaper);
    for (const entry of entries.values()) await dispose(entry);
    if (browserPromise) await (await browserPromise).close().catch(() => {});
  }
  return { start, get, verification, input, remove, close, get size() { return entries.size; } };
}

export function createHttpServer(manager = createManager()) {
  const server = createServer(async (req, res) => {
    let hostname;
    try { hostname = new URL(`http://${req.headers.host}`).hostname; } catch { return err(res, 400, 'Invalid host'); }
    if (!['127.0.0.1', 'localhost'].includes(hostname)) return err(res, 403, 'Loopback host required');
    if (req.headers.origin && req.headers.origin !== `http://${req.headers.host}`) return err(res, 403, 'Cross-origin request denied');
    if (req.method === 'POST' && req.headers['content-type']?.split(';')[0] !== 'application/json') return err(res, 415, 'Use application/json');
    const url = new URL(req.url, 'http://127.0.0.1');
    const parts = url.pathname.split('/').filter(Boolean);
    const api = parts[0] === 'lookups';
    if (!api) return err(res, 404, 'Not found');
    try {
      if (req.method === 'POST' && parts.length === 1) {
        const body = await readJson(req);
        return json(res, 202, await manager.start(body));
      }
      if (parts.length >= 2 && parts.length <= 3) {
        const id = parts[1];
        if (!/^[A-Za-z0-9_-]{40,64}$/.test(id)) return err(res, 404, 'Lookup not found or expired');
        if (req.method === 'GET' && parts.length === 2) return json(res, 200, await manager.get(id));
        if (req.method === 'GET' && parts.length === 3 && parts[2] === 'verification') {
          const v = await manager.verification(id);
          return json(res, 200, { image: v.image, width: v.width, height: v.height, viewportId: v.viewportId });
        }
        if (req.method === 'POST' && parts.length === 3 && parts[2] === 'input') return json(res, 200, await manager.input(id, await readJson(req)));
        if (req.method === 'DELETE' && parts.length === 2) {
          await manager.remove(id);
          return json(res, 200, { id, status: 'failed', message: 'Lookup closed.' });
        }
      }
      return err(res, 405, 'Method not allowed');
    } catch (e) {
      return err(res, e.status || 502, e.status ? e.message : `Browser worker error: ${e.message}`);
    }
  });
  server.headersTimeout = 15_000;
  server.requestTimeout = 30_000;
  server.timeout = 60_000;
  return server;
}

async function readJson(req) {
  const chunks = [];
  let size = 0;
  for await (const chunk of req) {
    size += chunk.length;
    if (size > MAX_BODY) throw Object.assign(new Error('Request body exceeds 16 KB'), { status: 413 });
    chunks.push(chunk);
  }
  try { return JSON.parse(Buffer.concat(chunks).toString('utf8')); }
  catch { throw Object.assign(new Error('Request body must be valid JSON'), { status: 400 }); }
}

if (process.argv[1] && new URL(import.meta.url).pathname === process.argv[1]) {
  const manager = createManager();
  const server = createHttpServer(manager);
  server.listen(PORT, HOST, () => console.log(`Exam results browser worker listening on http://${HOST}:${PORT}`));
  const stop = async () => { server.close(); await manager.close(); process.exit(0); };
  process.on('SIGINT', stop);
  process.on('SIGTERM', stop);
}
