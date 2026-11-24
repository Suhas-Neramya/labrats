import { test } from 'node:test';
import assert from 'node:assert/strict';
import { api, APIError } from './api.ts';

test('preserves HTTP status so expired lookup sessions do not request endless CAPTCHA retries', async () => {
  const original = globalThis.fetch;
  globalThis.fetch = async () => new Response(JSON.stringify({ error: 'Lookup expired. Start a new lookup.' }), { status: 404 });
  try {
    await assert.rejects(api('/api/lookups/expired'), error => error instanceof APIError && error.status === 404 && error.message.includes('expired'));
  } finally { globalThis.fetch = original; }
});
