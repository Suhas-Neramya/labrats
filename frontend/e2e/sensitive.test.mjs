import { test, before, after } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { chromium } from 'playwright';
import { preview } from 'vite';

const surface = JSON.parse(readFileSync(new URL('../src/lib/a2ui/fixtures/sensitive_value.json', import.meta.url), 'utf8'));
let server, browser, url;
const bodies = { chat: '', reveal: '' };

before(async () => {
  server = await preview({ preview: { port: 0, host: '127.0.0.1' } });
  url = server.resolvedUrls.local[0];
  browser = await chromium.launch();
});

after(async () => {
  await browser.close();
  await new Promise((resolve) => server.httpServer.close(resolve));
});

async function ask(reveal) {
  const page = await browser.newPage({ viewport: { width: 1000, height: 800 } });
  await page.route('**/api/**', (route) => {
    const path = new URL(route.request().url()).pathname;
    if (path === '/api/chat') bodies.chat = route.request().postData() ?? '';
    if (path === '/api/sensitive-values/reveal') bodies.reveal = route.request().postData() ?? '';
    if (path === '/api/chat') return route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ message: "Your value is shown below, only to you. I can't see it.", a2ui: surface }) });
    if (path === '/api/sensitive-values/reveal') return route.fulfill(reveal);
    return route.fulfill({ status: 200, contentType: 'application/json', body: '[]' });
  });
  await page.goto(url);
  await page.locator('#message').fill('what was my NIC');
  await page.keyboard.press('Enter');
  return page;
}

test('the revealed value appears below the reply', async () => {
  const page = await ask({ status: 200, contentType: 'application/json', body: JSON.stringify({ kind: 'nic', value: '199123405678' }) });
  await page.getByText('199123405678').waitFor({ timeout: 5000 });
  assert.deepEqual(JSON.parse(bodies.reveal), { handle: '⟦pii:nic:0123456789abcdef0123456789abcdef⟧' });
  assert.ok(!bodies.chat.includes('199123405678'));
  await page.close();
});

test('a failed reveal shows an inline error, not nothing', async () => {
  const page = await ask({ status: 404, contentType: 'application/json', body: '{"error":"value not found for this session"}' });
  await page.getByRole('alert').filter({ hasText: 'could not be shown' }).waitFor({ timeout: 5000 });
  assert.equal(await page.getByText('199123405678').count(), 0);
  await page.close();
});
