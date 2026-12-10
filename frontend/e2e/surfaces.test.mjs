import { test, before, after, beforeEach } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { chromium } from 'playwright';
import { preview } from 'vite';

const fixture = (name) => JSON.parse(readFileSync(new URL(`../src/lib/a2ui/fixtures/surfaces/${name}.json`, import.meta.url), 'utf8'));
let server, browser, page, url, errors, warnings, requests;

before(async () => {
  server = await preview({ preview: { port: 0, host: '127.0.0.1' } });
  url = server.resolvedUrls.local[0];
  browser = await chromium.launch();
});
after(async () => {
  await browser.close();
  await new Promise((resolve) => server.httpServer.close(resolve));
});

const json = (route, body, status = 200) => route.fulfill({ status, contentType: 'application/json', body: JSON.stringify(body) });

async function open(api) {
  page = await browser.newPage({ viewport: { width: 1000, height: 900 } });
  errors = []; warnings = []; requests = [];
  page.on('pageerror', (error) => errors.push(error.message));
  page.on('console', (message) => { if (message.type() === 'warning') warnings.push(message.text()); });
  await page.route('**/api/**', (route) => {
    const { pathname } = new URL(route.request().url());
    const key = `${route.request().method()} ${pathname}`;
    requests.push(key);
    if (pathname === '/api/health') return json(route, { status: 'ok' });
    const handler = api[key];
    if (handler === undefined) return json(route, []);
    return json(route, typeof handler === 'function' ? handler() : handler);
  });
  await page.goto(url);
  await page.locator('#message').waitFor();
}

async function say(text) {
  await page.locator('#message').fill(text);
  await page.locator('.send-button').click();
}

const closePage = () => page?.close();
beforeEach(closePage);
after(closePage);

test('replacing the service browser with the exam form draws the new form without an error', async () => {
  await open({
    'POST /api/chat': { message: 'Complete the required fields below.', a2ui: fixture('chat_doenets_services') },
    'POST /api/services/exams/form': { a2ui: fixture('chat_a2ui_exam_choose_exam') },
  });
  await say('show services');
  await page.getByRole('combobox', { name: 'Government service' }).click();
  await page.getByRole('option', { name: /^Examination results/ }).click();
  await page.getByRole('button', { name: 'Continue' }).click();
  await page.getByRole('heading', { name: 'Start an examination results lookup' }).waitFor();
  await page.getByRole('combobox', { name: 'Examination' }).waitFor();
  assert.deepEqual(errors, []);
});

test('the PIN answer resumes polling, and the finished eBMD receipt is shown', async () => {
  let answered = false;
  await open({
    'POST /api/chat': { message: 'Your lookup has started. Follow its status and complete any verification in the card below.', jobId: 'job_fixture' },
    'GET /api/jobs/job_fixture': () => answered ? fixture('job_ebmd_done') : fixture('job_ebmd_otp'),
    'POST /api/jobs/job_fixture/step': () => { answered = true; return fixture('job_ebmd_running'); },
  });
  await say('request a birth certificate');
  await page.getByLabel('Enter the 6 character PIN sent to your phone.').fill('ABC123');
  await page.getByRole('button', { name: 'Submit PIN' }).click();
  await page.getByText('Request ID: BC-2026-0001').waitFor({ timeout: 8000 });
  assert.deepEqual(errors, []);
});

for (const kind of ['payment_handoff', 'upload']) {
  test(`a ${kind} step shows its prompt and never asks for a captcha image`, async () => {
    const job = fixture(`job_step_${kind}`);
    await open({
      'POST /api/chat': { message: 'Your lookup has started.', jobId: 'job_fixture' },
      'GET /api/jobs/job_fixture': job,
    });
    await say('start');
    await page.getByText(job.pending.prompt.en).waitFor();
    if (job.pending.url) assert.equal(await page.getByRole('link', { name: job.pending.url }).count(), 1);
    assert.ok(!requests.some((request) => request.endsWith('/step/image')), 'the card asked for a captcha image');
    assert.equal(await page.getByText('Loading the verification challenge').count(), 0);
  });
}

test('a result card the chat does not show is reported, not silently dropped', async () => {
  await open({ 'POST /api/chat': { message: 'Your results are shown below.', a2ui: fixture('job_lookups_result_standard').surface } });
  await say('show my results');
  await page.getByText('I could not display that form safely.').waitFor();
  assert.ok(warnings.some((text) => text.includes('surface dropped')), 'no console.warn for the dropped surface');
});

test('a finished lookup shows the result card, not only its heading', async () => {
  await open({
    'POST /api/chat': { message: 'Your lookup has started.', jobId: 'job_fixture' },
    'GET /api/jobs/job_fixture': fixture('job_lookups_result_standard'),
  });
  await say('start');
  await page.getByText('Physics').waitFor();
  await page.getByText('Chemistry').waitFor();
});

test('a revealed value stays under the reply that produced it as the chat goes on', async () => {
  await open({
    'POST /api/chat': () => requests.filter((request) => request === 'POST /api/chat').length === 1
      ? { message: "Your value is shown below, only to you. I can't see it.", a2ui: fixture('chat_a2ui_sensitive_value') }
      : { message: 'You are welcome.' },
    'POST /api/sensitive-values/reveal': { kind: 'nic', value: '199123405678' },
  });
  await say('what was my NIC');
  await page.getByText('199123405678').waitFor();
  await say('Thank you');
  await page.getByText('You are welcome.').first().waitFor();
  await say('Thanks again');
  await page.getByText('You are welcome.').nth(1).waitFor();
  const order = await page.evaluate(() => {
    const top = (text) => [...document.querySelectorAll('.chat-scroll *')].filter((el) => el.children.length === 0 && el.textContent.includes(text)).map((el) => el.getBoundingClientRect().top)[0];
    return { reply: top('only to you'), value: top('199123405678'), next: top('Thank you') };
  });
  assert.ok(order.reply < order.value && order.value < order.next, `the card moved: ${JSON.stringify(order)}`);
});
