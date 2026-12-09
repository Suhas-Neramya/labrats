import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { APIError } from '../api/client.ts';
import { parseA2UI } from './parser.ts';
import { isSensitiveField, protectedInputType, commitProtected, createProtectedWriter, isProtectedGone, postProtected, protectedPaths } from './protected.ts';

test('ProtectedField never writes its value into the data model, only the handle', async () => {
  const writes: [string, string][] = [];
  const secret = 'correct-horse-battery';
  const result = await commitProtected({
    tool: 'demo_login', path: '/password', value: secret,
    setModel: (path, handle) => writes.push([path, handle]),
    post: async (tool, field, value) => { assert.deepEqual([tool, field, value], ['demo_login', 'password', secret]); return '⟦vault:0123456789abcdef0123456789abcdef⟧'; },
  });
  assert.deepEqual(result, { ok: true });
  assert.ok(writes.length > 0);
  for (const [, written] of writes) assert.ok(!written.includes(secret));
  assert.deepEqual(writes.at(-1), ['/password', '⟦vault:0123456789abcdef0123456789abcdef⟧']);
});

test('a failed post leaves an empty handle and reports an error without the value', async () => {
  const writes: string[] = [];
  const secret = '199012345678';
  const result = await commitProtected({
    tool: 'demo_login', path: '/nic', value: secret, setModel: (_, handle) => writes.push(handle),
    post: async () => { throw new Error('The value could not be stored safely. Try again.'); },
  });
  assert.equal(result.ok, false);
  assert.ok(!JSON.stringify(result).includes(secret));
  assert.deepEqual(writes, ['']);
});

test('clearing the field clears the handle without calling the backend', async () => {
  let called = false;
  const writes: string[] = [];
  await commitProtected({ tool: 'demo_login', path: '/nic', value: '', setModel: (_, handle) => writes.push(handle), post: async () => { called = true; return 'x'; } });
  assert.equal(called, false);
  assert.deepEqual(writes, ['']);
});

test('postProtected posts the value to the fixed route and returns only the handle', async () => {
  const original = globalThis.fetch;
  const calls: { url: string; body?: unknown }[] = [];
  globalThis.fetch = async (input, init) => {
    if (input === '/api/health') return new Response(JSON.stringify({ status: 'ok' }));
    calls.push({ url: String(input), body: init?.body });
    return new Response(JSON.stringify({ handle: '⟦pii:field:abc⟧' }));
  };
  try {
    assert.equal(await postProtected('demo_login', 'nic', '199012345678'), '⟦pii:field:abc⟧');
    assert.deepEqual(calls, [{ url: '/api/protected/demo_login/nic', body: JSON.stringify({ value: '199012345678' }) }]);
    await assert.rejects(postProtected('../x', 'nic', 'v'), /Unknown protected field/);
    await assert.rejects(postProtected('demo_login', 'a/b', 'v'), /Unknown protected field/);
  } finally { globalThis.fetch = original; }
});

test('a slow store of an older value cannot put its handle in the model after a newer edit', async () => {
  const model: Record<string, string> = {};
  const releases: Record<string, () => void> = {};
  const writer = createProtectedWriter('demo_login', (path, handle) => { model[path] = handle; }, (_tool, _field, value) =>
    new Promise<string>(resolve => { releases[value] = () => resolve('handle-' + value); }));
  const first = writer.commit('/nic', 'A');
  const second = writer.commit('/nic', 'B');
  releases.B();
  await second;
  releases.A();
  await first;
  assert.equal(model['/nic'], 'handle-B');
  const clear = writer.commit('/nic', '');
  await clear;
  assert.equal(model['/nic'], '');
  await writer.settled();
});

test('a 410 from the form route means the stored values are gone; other errors are not', () => {
  assert.equal(isProtectedGone(new APIError('A protected value is no longer available.', 410)), true);
  assert.equal(isProtectedGone(new APIError('Check the form.', 422)), false);
  assert.equal(isProtectedGone(new Error('x')), false);
});

test('the protected fields of a form are found by their obscured variant', () => {
  const data = JSON.parse(readFileSync(new URL('./fixtures/form_doenets_lookup.json', import.meta.url), 'utf8'));
  assert.deepEqual(protectedPaths(parseA2UI(data)!), ['/indexNumber']);
});

test('a sensitive field renders as visible text with the lock, and a secret stays masked', () => {
  assert.equal(protectedInputType(true), 'text');
  assert.equal(protectedInputType(false), 'password');
  assert.equal(isSensitiveField({ id: 'sf3', variant: 'obscured' }), true);
  assert.equal(isSensitiveField({ id: 'f2', variant: 'obscured' }), false);
  // The prefix alone never unmasks a field that is not protected, and nothing changes the plain field.
  assert.equal(isSensitiveField({ id: 'sf1', variant: 'shortText' }), false);
});

test('the generated lookup form keeps the sensitive field protected: obscured variant, empty handle, handle-only binding', () => {
  const data = JSON.parse(readFileSync(new URL('./fixtures/form_doenets_lookup.json', import.meta.url), 'utf8'));
  const surface = parseA2UI(data)!;
  const field = surface.components.get('sf3')!;
  assert.equal(field.variant, 'obscured');
  assert.equal(isSensitiveField(field), true);
  assert.equal(surface.model.indexNumber, '');
  assert.deepEqual(protectedPaths(surface), ['/indexNumber']);
});
