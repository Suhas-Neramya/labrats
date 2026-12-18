import { test, before, after } from 'node:test';
import assert from 'node:assert/strict';
import { chromium } from 'playwright';
import { preview } from 'vite';

let server, browser, page, url;

before(async () => {
  server = await preview({ preview: { port: 0, host: '127.0.0.1' } });
  url = server.resolvedUrls.local[0];
  browser = await chromium.launch();
  page = await browser.newPage();
  await page.route('**/api/**', (route) => route.fulfill({ status: 200, contentType: 'application/json', body: '[]' }));
});

after(async () => {
  await browser.close();
  await new Promise((resolve) => server.httpServer.close(resolve));
});

for (const [label, viewport] of [['phone', { width: 375, height: 667 }], ['desktop', { width: 1280, height: 800 }]]) {
  test(`all five suggestions are visible and fit on ${label}`, async () => {
    await page.setViewportSize(viewport);
    await page.goto(url);
    const chips = page.locator('.suggestions button');
    await chips.first().waitFor();
    const texts = await chips.allInnerTexts();
    assert.deepEqual(texts.map((s) => s.trim()), [
      'How can I check A/L results?',
      'What do I need to look up O/L results?',
      'Check Grade 5 Scholarship results',
      'I need a copy of my birth certificate',
      'Find my Grama Niladhari officer',
    ]);
    for (const box of await chips.evaluateAll((els) => els.map((e) => { const r = e.getBoundingClientRect(); return { left: r.left, right: r.right, bottom: r.bottom }; }))) {
      assert.ok(box.left >= 0 && box.right <= viewport.width, 'chip stays inside the viewport width');
      assert.ok(box.bottom <= viewport.height, 'chip is above the fold');
    }
    assert.equal(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth), true, 'no horizontal scroll');
  });
}

test('clicking a new suggestion sends its text', async () => {
  await page.setViewportSize({ width: 375, height: 667 });
  await page.route('**/api/chat**', (route) => route.abort());
  await page.goto(url);
  const request = page.waitForRequest((r) => r.url().includes('/api/chat'));
  await page.getByRole('button', { name: 'Find my Grama Niladhari officer' }).click();
  assert.ok((await request).postData()?.includes('Find my Grama Niladhari officer'));
});
