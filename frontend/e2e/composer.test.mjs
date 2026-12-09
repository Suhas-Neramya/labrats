// Browser check for the chat composer. Needs `npm run build` first and a Playwright browser
// (run it in the Playwright image; see `make check`). The API is mocked; no network is used.
import { test, before, after } from 'node:test';
import assert from 'node:assert/strict';
import { chromium } from 'playwright';
import { preview } from 'vite';

let server, browser, page, url;

before(async () => {
  server = await preview({ preview: { port: 0, host: '127.0.0.1' } });
  url = server.resolvedUrls.local[0];
  browser = await chromium.launch();
  page = await browser.newPage({ viewport: { width: 1000, height: 800 } });
  await page.route('**/api/**', (route) => route.fulfill({ status: 200, contentType: 'application/json', body: '[]' }));
  await page.goto(url);
  await page.locator('#message').waitFor();
});

after(async () => {
  await browser?.close();
  await new Promise((resolve) => server?.httpServer.close(resolve));
});

async function opensChooser(action) {
  const chooser = page.waitForEvent('filechooser', { timeout: 700 }).then(() => true, () => false);
  await action();
  return chooser;
}

test('clicking inside the text field never opens the file picker', async () => {
  const box = await page.locator('#message').boundingBox();
  const plus = await page.locator('.attach-button').boundingBox();
  const points = [[box.x + 1, box.y + box.height / 2], [box.x + 20, box.y + box.height / 2], [box.x + 60, box.y + box.height / 2], [box.x + box.width / 2, box.y + box.height / 2], [box.x + box.width - 2, box.y + box.height - 2]];
  for (const [x, y] of points) {
    const opened = await opensChooser(() => page.mouse.click(x, y));
    assert.equal(opened, false, `file chooser opened at ${Math.round(x)},${Math.round(y)}`);
    assert.equal(await page.evaluate(() => document.activeElement?.id), 'message');
    await page.locator('body').click({ position: { x: 5, y: 5 } });
  }
});

test('the + button is at least 40x40 and opens the picker by mouse and keyboard', async () => {
  const plus = page.locator('.attach-button');
  const box = await plus.boundingBox();
  assert.ok(box.width >= 40 && box.height >= 40, `button is ${box.width}x${box.height}`);
  assert.equal(await opensChooser(() => plus.click()), true);
  await plus.focus();
  assert.equal(await opensChooser(() => page.keyboard.press('Enter')), true);
  await plus.focus();
  assert.equal(await opensChooser(() => page.keyboard.press('Space')), true);
});

test('Tab moves from the + button to the text field', async () => {
  await page.locator('.attach-button').focus();
  await page.keyboard.press('Tab');
  assert.equal(await page.evaluate(() => document.activeElement?.id), 'message');
});
