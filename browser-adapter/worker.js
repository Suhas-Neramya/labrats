// General browser worker. It runs one site script per job in its own isolated
// browser context and hands steps only a person can do back to the caller.
//
// A site script is a module `{ id, origin, parse(input), run(ctx, input) }`:
//   parse(input)   validates the caller's input; throws safe(msg, 400) when bad.
//   run(ctx, input) drives the page and returns a result object. ctx has
//     page          the Playwright page (a normal desktop browser context)
//     progress(msg) sets the job's short status line
//     ask(step)     pauses as needs_input until the person answers
//   ask({ kind, prompt, frame, solved }):
//     captcha_click  frame (locator) is shown as an image; the person's clicks
//                    are forwarded to the page; solved() ends the wait.
//     captcha_image  frame is shown; the person's text answer is returned.
//     otp            the person's code is returned as { text }.
//     confirm        returns { confirm: boolean }.
// Answers are passed to the script and dropped: never stored or logged.
//
// Callers name a site by id. No request carries a URL or script, and the page's
// main frame may navigate only to the site's own origin.

import { randomBytes } from 'node:crypto';
import { chromium } from 'playwright';

const TTL_MS = 10 * 60_000;
const MAX_JOBS = 4;
const POLL_MS = 300;
const VIEWPORT = { width: 1280, height: 1200 };
const KINDS = new Set(['captcha_click', 'captcha_image', 'otp', 'confirm']);
const KEYS = new Set(['Enter', 'Tab', 'Backspace', 'Delete', 'ArrowUp', 'ArrowDown', 'ArrowLeft', 'ArrowRight', 'Space']);

/** An error whose message may be shown to the user. Playwright errors may echo typed values, so others are hidden. */
export const safe = (message, status) => Object.assign(new Error(message), { safe: true, ...(status ? { status } : {}) });
const fail = (status, message) => Object.assign(new Error(message), { status });
const newId = () => randomBytes(32).toString('base64url');
const notFound = () => fail(404, 'Job not found or expired');

export function desktopUserAgent(browserVersion) {
  const major = String(browserVersion).split('.')[0];
  return `Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/${major}.0.0.0 Safari/537.36`;
}

export function mapScreenshotPoint(rect, width, height, x, y) {
  if (![rect?.x, rect?.y, rect?.width, rect?.height, width, height, x, y].every(Number.isFinite) || width <= 0 || height <= 0 || rect.width <= 0 || rect.height <= 0 || x < 0 || y < 0 || x >= width || y >= height) {
    throw new Error('Input coordinates are outside the CAPTCHA image');
  }
  return { x: rect.x + (x / width) * rect.width, y: rect.y + (y / height) * rect.height };
}

export function createWorker({ sites, browserType = chromium, now = Date.now } = {}) {
  const jobs = new Map();
  let browserPromise;
  let pending = 0;
  const reaper = setInterval(() => { prune().catch(() => {}); }, 30_000);
  reaper.unref();
  const active = () => [...jobs.values()].filter(job => job.status === 'running' || job.status === 'needs_input').length;
  const getBrowser = () => browserPromise ||= browserType.launch({ headless: true }).catch(error => { browserPromise = undefined; throw error; });

  async function dispose(job) {
    jobs.delete(job.id);
    stopAsking(job, new Error('Job closed'));
    await job.context.close().catch(() => {});
  }
  async function prune() {
    for (const job of jobs.values()) if (now() - job.createdAt > TTL_MS) await dispose(job);
  }
  function stopAsking(job, error) {
    const step = job.step;
    job.step = undefined;
    if (!step) return;
    clearTimeout(step.timer);
    step.reject(error);
  }

  function publicState(job) {
    return {
      id: job.id, status: job.status, message: job.message,
      ...(job.step ? { pending: { kind: job.step.kind, ...(job.step.prompt ? { prompt: job.step.prompt } : {}), image: Boolean(job.step.frame) } } : {}),
      ...(job.result ? { result: job.result } : {}),
    };
  }

  function ask(job, step) {
    if (!KINDS.has(step?.kind)) throw new Error(`Unknown human step kind: ${step?.kind}`);
    if (step.kind === 'captcha_click' && typeof step.solved !== 'function') throw new Error('captcha_click needs solved()');
    if (step.kind.startsWith('captcha') && !step.frame) throw new Error(`${step.kind} needs a frame`);
    return new Promise((resolve, reject) => {
      const entry = { kind: step.kind, prompt: step.prompt, frame: step.frame, resolve: value => { stopWaiting(); resolve(value); }, reject };
      const stopWaiting = () => { if (job.step !== entry) return; job.step = undefined; job.status = 'running'; clearTimeout(entry.timer); };
      job.step = entry;
      job.status = 'needs_input';
      if (step.solved) {
        const tick = async () => {
          if (job.step !== entry) return;
          if (await step.solved().catch(() => false)) return entry.resolve({ type: 'token' });
          if (job.step === entry) entry.timer = setTimeout(tick, POLL_MS);
        };
        entry.timer = setTimeout(tick, POLL_MS);
      }
    });
  }

  async function run(job, site, input) {
    const ctx = { page: job.page, progress: message => { job.message = String(message).slice(0, 400); }, ask: step => ask(job, step) };
    try {
      job.result = await site.run(ctx, input);
      job.status = 'done';
    } catch (e) {
      if (!jobs.has(job.id)) return;
      job.status = 'failed';
      job.message = (e.safe ? e.message : 'The portal step did not work. Use the official portal instead.').slice(0, 400);
    } finally {
      // A finished job keeps only its status and result; the browser context is not needed any more.
      await job.context.close().catch(() => {});
    }
  }

  async function start(request) {
    await prune();
    const { site: siteId, input } = request && typeof request === 'object' ? request : {};
    if (typeof siteId !== 'string' || !Object.hasOwn(sites, siteId)) throw fail(404, 'Unknown site');
    const site = sites[siteId];
    const parsed = site.parse(input);
    if (active() + pending >= MAX_JOBS) throw fail(429, 'The browser worker is at capacity. Try again shortly.');
    pending++;
    let job;
    try {
      const browser = await getBrowser();
      const context = await browser.newContext({ viewport: VIEWPORT, deviceScaleFactor: 1, userAgent: desktopUserAgent(browser.version()), locale: 'en-US' });
      const page = await context.newPage();
      page.setDefaultTimeout(10_000);
      context.on('page', popup => { if (popup !== page) void popup.close(); });
      await context.route('**/*', route => {
        const req = route.request();
        let leaves = false;
        if (req.isNavigationRequest() && req.frame() === page.mainFrame()) {
          try { leaves = new URL(req.url()).origin !== site.origin; } catch { leaves = true; }
        }
        return leaves ? route.abort('blockedbyclient') : route.continue();
      });
      job = { id: newId(), context, page, createdAt: now(), status: 'running', message: 'Opening the official site.' };
      jobs.set(job.id, job);
      void run(job, site, parsed);
      return publicState(job);
    } catch (e) {
      if (job) await dispose(job);
      throw fail(502, `Could not start the browser job: ${e.message}`);
    } finally { pending--; }
  }

  const find = async id => {
    await prune();
    const job = jobs.get(id);
    if (!job) throw notFound();
    return job;
  };
  const waitingStep = (job, kinds) => {
    if (!job.step || (kinds && !kinds.includes(job.step.kind))) throw fail(409, 'This job is not waiting for that input');
    return job.step;
  };

  async function get(id) { return publicState(await find(id)); }

  async function image(id) {
    const job = await find(id);
    const step = waitingStep(job, ['captcha_click', 'captcha_image']);
    const frames = step.frame;
    const count = await frames.count();
    const visible = [];
    for (let i = 0; i < count; i++) {
      const frame = frames.nth(i);
      const box = await frame.boundingBox();
      if (box && box.width > 0 && box.height > 0 && box.x >= 0 && box.y >= 0 && box.x + box.width <= VIEWPORT.width && box.y + box.height <= VIEWPORT.height) visible.push({ frame, box });
    }
    const item = visible.sort((a, b) => b.box.width * b.box.height - a.box.width * a.box.height)[0];
    if (!item) throw fail(502, 'The official site did not expose a visible CAPTCHA viewport. Reload the lookup and try again.');
    const png = await item.frame.screenshot({ type: 'png', timeout: 5000 });
    const rect = { x: item.box.x, y: item.box.y, width: item.box.width, height: item.box.height };
    const geometry = JSON.stringify(rect);
    if (job.viewport?.geometry !== geometry) job.viewport = { rect, geometry, viewportId: newId(), width: Math.round(rect.width), height: Math.round(rect.height) };
    const { width, height, viewportId } = job.viewport;
    return { image: png.toString('base64'), width, height, viewportId };
  }

  async function answer(id, body) {
    const job = await find(id);
    const step = waitingStep(job);
    const type = body?.type;
    const text = () => {
      if (typeof body.text !== 'string' || body.text.length === 0 || body.text.length > 500) throw fail(400, 'text must be 1 to 500 characters');
      return body.text;
    };
    if (step.kind === 'otp' || step.kind === 'captcha_image') {
      if (type !== (step.kind === 'otp' ? 'otp' : 'text')) throw fail(400, `This step needs an answer of type ${step.kind === 'otp' ? 'otp' : 'text'}`);
      step.resolve({ type, text: text() });
    } else if (step.kind === 'confirm') {
      if (type !== 'confirm' || typeof body.confirm !== 'boolean') throw fail(400, 'This step needs { type: "confirm", confirm: boolean }');
      step.resolve({ type, confirm: body.confirm });
    } else if (type === 'click') {
      const { rect, width, height, viewportId } = job.viewport || {};
      if (!rect || body.viewportId !== viewportId) throw fail(409, 'Verification view changed. Wait for the image to refresh and try again.');
      let point;
      try { point = mapScreenshotPoint(rect, width, height, body.x, body.y); } catch (e) { throw fail(400, e.message); }
      await job.page.mouse.click(point.x, point.y);
    } else if (type === 'text') {
      await job.page.keyboard.type(text(), { delay: 20 });
    } else if (type === 'key') {
      if (typeof body.key !== 'string' || (!KEYS.has(body.key) && !/^[a-zA-Z0-9]$/.test(body.key))) throw fail(400, 'key is not an allowed single key');
      await job.page.keyboard.press(body.key);
    } else throw fail(400, 'type must be click, key, or text');
    return publicState(job);
  }

  async function remove(id) {
    const job = jobs.get(id);
    if (job) await dispose(job);
  }
  async function close() {
    clearInterval(reaper);
    for (const job of jobs.values()) await dispose(job);
    if (browserPromise) await (await browserPromise).close().catch(() => {});
  }
  return { start, get, image, answer, remove, close, get size() { return jobs.size; } };
}
