import { test, before, after } from 'node:test';
import assert from 'node:assert/strict';
import { chromium } from 'playwright';
import { preview } from 'vite';

const NIC = '199123405678';
const HANDLE = '⟦pii:nic:472c795ac32b70031c38ec18aae9fdca⟧';
const CHAT = { id: 'chat-1', messages: [{ role: 'user', content: `My NIC is ${HANDLE}` }, { role: 'assistant', content: `Thanks. I will use ${HANDLE} only through the protected form.` }], lookup: null, updatedAt: 1 };
let server, browser, url;

before(async () => {
  server = await preview({ preview: { port: 0, host: '127.0.0.1' } });
  url = server.resolvedUrls.local[0];
  browser = await chromium.launch();
});
after(async () => {
  await browser.close();
  await new Promise((resolve) => server.httpServer.close(resolve));
});

// The server's masked copy of the chat comes back from /api/chats, as after a reload.
async function reload(resolve) {
  const seen = { puts: [], chats: [], resolves: [] };
  const context = await browser.newContext({ viewport: { width: 1000, height: 800 } });
  await context.addInitScript(() => { try { localStorage.setItem('gov-ai.active-chat', 'chat-1'); } catch {} });
  const page = await context.newPage();
  await page.route('**/api/**', (route) => {
    const request = route.request();
    const path = new URL(request.url()).pathname;
    const json = (body, status = 200) => route.fulfill({ status, contentType: 'application/json', body: JSON.stringify(body) });
    if (path === '/api/chats' && request.method() === 'GET') return json([CHAT]);
    if (path === '/api/chats/chat-1' && request.method() === 'PUT') { seen.puts.push(request.postData() ?? ''); return route.fulfill({ status: 204 }); }
    if (path === '/api/sensitive-values/resolve') { seen.resolves.push(request.postData() ?? ''); return resolve(route); }
    if (path === '/api/chat') { seen.chats.push(request.postData() ?? ''); return json({ message: 'Noted.' }); }
    return json([]);
  });
  await page.goto(url);
  return { page, context, seen };
}

const ok = (route) => route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ values: { [HANDLE]: { kind: 'nic', value: NIC } } }) });

test('after a reload the person sees their own value, kept only in memory', async () => {
  const { page, context, seen } = await reload(ok);
  const bubble = page.locator('.user-message');
  await bubble.getByText(NIC).waitFor({ timeout: 5000 });
  assert.deepEqual(JSON.parse(seen.resolves[0]), { chatId: 'chat-1', handles: [HANDLE] });

  // The assistant's echo is a lock chip, never the value or the raw token.
  const reply = page.locator('.message:not(.user-message)').first();
  await reply.getByText('🔒 NIC').waitFor();
  assert.ok(!(await reply.innerText()).includes(NIC));
  assert.ok(!(await page.locator('body').innerText()).includes('⟦'));

  // Nothing in browser storage holds the value.
  const stored = await page.evaluate(async () => {
    const dump = [JSON.stringify({ ...localStorage }), JSON.stringify({ ...sessionStorage })];
    for (const { name } of (await indexedDB.databases?.()) ?? []) dump.push(name);
    return dump.join('|');
  });
  assert.ok(!stored.includes(NIC));
  assert.ok((await context.storageState()).origins.every((o) => !JSON.stringify(o).includes(NIC)));

  // Saving and chatting send placeholders, not the resolved value.
  await page.locator('#message').fill('thanks');
  await page.keyboard.press('Enter');
  await page.getByText('Noted.').waitFor({ timeout: 5000 });
  assert.ok(seen.chats.length === 1 && seen.chats[0].includes(HANDLE) && !seen.chats[0].includes(NIC));
  assert.ok(seen.puts.length >= 1);
  for (const body of seen.puts) assert.ok(body.includes(HANDLE) && !body.includes(NIC), body);
  await context.close();
});

for (const [name, response] of Object.entries({
  'a server error': (route) => route.fulfill({ status: 500, contentType: 'application/json', body: '{"error":"x"}' }),
  'an expired handle': (route) => route.fulfill({ status: 200, contentType: 'application/json', body: '{"values":{}}' }),
  'an unreadable reply': (route) => route.fulfill({ status: 200, contentType: 'text/html', body: '<html>' }),
})) {
  test(`${name} shows a lock chip, never the raw token`, async () => {
    const { page, context } = await reload(response);
    await page.locator('.user-message').getByText('🔒 NIC').waitFor({ timeout: 5000 });
    const text = await page.locator('body').innerText();
    assert.ok(!text.includes('⟦') && !text.includes('pii:') && !text.includes(NIC));
    await context.close();
  });
}
