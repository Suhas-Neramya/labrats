import { test } from 'node:test';
import assert from 'node:assert/strict';
import { loadHCaptcha } from './hcaptcha.ts';
import type { HCaptcha } from './hcaptcha.ts';

test('loads one SDK script for multiple widgets and reuses the ready API', async () => {
  const root = globalThis as unknown as Record<string, unknown>;
  const originalWindow = root.window, originalDocument = root.document;
  const api = { render() { return 'widget'; }, reset() {}, remove() {} } satisfies HCaptcha;
  let added = 0;
  root.window = {};
  root.document = {
    createElement() { return { remove() {}, src: '', async: false, onerror: undefined }; },
    head: { append(script: { src: string }) {
      added++;
      assert.equal(script.src, 'https://js.hcaptcha.com/1/api.js?onload=govaiHCaptchaReady&render=explicit');
      queueMicrotask(() => { window.hcaptcha = api; window.govaiHCaptchaReady?.(); });
    } },
  };
  try {
    const first = loadHCaptcha(), second = loadHCaptcha();
    assert.equal(first, second);
    assert.equal(await first, api);
    assert.equal(await loadHCaptcha(), api);
    assert.equal(added, 1);
  } finally {
    if (originalWindow === undefined) delete root.window; else root.window = originalWindow;
    if (originalDocument === undefined) delete root.document; else root.document = originalDocument;
  }
});
