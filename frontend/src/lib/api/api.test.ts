import { test } from 'node:test';
import assert from 'node:assert/strict';
import { api, APIError, getExamOptions, listDoenetsSections, readDoenetsContent, requestDoenetsForm, requestExamLookupForm } from './index.ts';

test('preserves HTTP status so expired lookup sessions do not request endless CAPTCHA retries', async () => {
  const originalFetch = globalThis.fetch;
  globalThis.fetch = async (input) => input === '/api/health'
    ? new Response(JSON.stringify({ status: 'ok' }))
    : new Response(JSON.stringify({ error: 'Lookup expired. Start a new lookup.' }), { status: 404 });
  try {
    await assert.rejects(api('/api/lookups/expired'), error => error instanceof APIError && error.status === 404 && error.message.includes('expired'));
  } finally { globalThis.fetch = originalFetch; }
});

test('Doenets API helpers use fixed endpoints, encode bounded query values and forward cancellation', async () => {
  const originalFetch = globalThis.fetch;
  const calls: { url: string; method?: string; signal?: AbortSignal; body?: unknown }[] = [];
  globalThis.fetch = async (input, init) => {
    if (input === '/api/health') return new Response(JSON.stringify({ status: 'ok' }));
    calls.push({ url: String(input), method: init?.method, signal: init?.signal as AbortSignal | undefined, body: init?.body });
    return new Response(JSON.stringify(input === '/api/doenets/sections' ? [] : input === '/api/exam-options' ? { source: 'doenets.lk', fetchedAt: '2026-11-24', exams: [] } : input === '/api/services/exams/form' || input === '/api/doenets/form' ? { a2ui: [] } : {
      section: 'notices', source: 'doenets.lk', fetchedAt: '2026-11-24T00:00:00Z', items: [],
    }));
  };
  const controller = new AbortController();
  try {
    assert.deepEqual(await getExamOptions(controller.signal), { source: 'doenets.lk', fetchedAt: '2026-11-24', exams: [] });
    assert.deepEqual(await listDoenetsSections(controller.signal), []);
    assert.equal((await readDoenetsContent('exam-notices', 'A/L & O/L', 'ta', 13, controller.signal)).section, 'notices');
    assert.deepEqual(await requestDoenetsForm(controller.signal), { a2ui: [] });
    assert.deepEqual(await requestExamLookupForm(controller.signal), { a2ui: [] });
    assert.deepEqual(await requestExamLookupForm(controller.signal, { exam: 'ol', year: '2025(2026)' }), { a2ui: [] });
    assert.throws(() => requestExamLookupForm(undefined, { exam: 'ol', year: '2025 (2026)' }), /official year/);
    assert.deepEqual(calls.map(({ url, method }) => ({ url, method })), [
      { url: '/api/exam-options', method: undefined },
      { url: '/api/doenets/sections', method: undefined },
      { url: '/api/doenets/content?section=exam-notices&query=A%2FL+%26+O%2FL&language=ta&limit=13', method: undefined },
      { url: '/api/doenets/form', method: undefined },
      { url: '/api/services/exams/form', method: 'POST' },
      { url: '/api/services/exams/form', method: 'POST' },
    ]);
    assert.deepEqual(JSON.parse(String(calls.at(-1)?.body)), { exam: 'ol', year: '2025(2026)' });
    assert.ok(calls.every((call) => call.signal));
  } finally { globalThis.fetch = originalFetch; }
});

test('Doenets helpers preserve backend errors', async () => {
  const originalFetch = globalThis.fetch;
  globalThis.fetch = async (input) => input === '/api/health'
    ? new Response(JSON.stringify({ status: 'ok' }))
    : new Response(JSON.stringify({ error: 'Unknown section.' }), { status: 404 });
  try {
    await assert.rejects(readDoenetsContent('missing'), (error: unknown) => error instanceof APIError && error.status === 404 && error.message === 'Unknown section.');
  } finally { globalThis.fetch = originalFetch; }
});

test('a plain-text or network failure becomes a readable error, never a JSON parse message', async () => {
  const originalFetch = globalThis.fetch;
  try {
    for (const [reply, status] of [['session unavailable', 500], ['<html>bad gateway</html>', 502]] as const) {
      globalThis.fetch = async (input) => input === '/api/health' ? new Response('{}') : new Response(reply, { status });
      await assert.rejects(api('/api/chat'), error => error instanceof APIError && error.status === status && error.message === 'The service is temporarily unavailable. Please try again shortly.');
    }
    globalThis.fetch = async (input) => input === '/api/health' ? new Response('{}') : new Response('not json', { status: 200 });
    await assert.rejects(api('/api/x'), error => error instanceof APIError && /could not be read/.test(error.message));
    globalThis.fetch = async (input) => { if (input === '/api/health') return new Response('{}'); throw new TypeError('Failed to fetch'); };
    await assert.rejects(api('/api/x'), error => error instanceof APIError && /Could not reach/.test(error.message));
  } finally { globalThis.fetch = originalFetch; }
});
