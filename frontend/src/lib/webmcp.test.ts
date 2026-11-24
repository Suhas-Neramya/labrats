import { test } from 'node:test';
import assert from 'node:assert/strict';
import { scalePoint } from './api.ts';
import { registerExamTools } from './webmcp.ts';
import type { ModelContext } from './webmcp.ts';

test('maps scaled and out-of-bounds pointer coordinates to screenshot pixels', () => {
  assert.deepEqual(scalePoint(150, 100, { left: 50, top: 50, width: 200, height: 100 }, { width: 800, height: 400 }), { x: 400, y: 200 });
  assert.deepEqual(scalePoint(0, 0, { left: 50, top: 50, width: 200, height: 100 }, { width: 800, height: 400 }), { x: 0, y: 0 });
  assert.deepEqual(scalePoint(1000, 1000, { left: 50, top: 50, width: 200, height: 100 }, { width: 800, height: 400 }), { x: 799, y: 399 });
});

test('unsupported browsers retain the ordinary UI', async () => {
  assert.equal(await registerExamTools(undefined, new AbortController().signal, () => {}), false);
});

test('registers the real exam tools, validates arguments and starts the official lookup', async () => {
  const tools: Parameters<ModelContext['registerTool']>[0][] = [];
  const controller = new AbortController();
  const context: ModelContext = { registerTool(tool, options) {
    assert.equal(options.signal, controller.signal);
    tools.push(tool);
  } };
  let started = '';
  assert.equal(await registerExamTools(context, controller.signal, (lookup) => { started = lookup.id; }), true);
  assert.deepEqual(tools.map((tool) => tool.name), ['list_exam_services', 'get_exam_service', 'start_exam_lookup']);
  await assert.rejects(tools[2].execute({ exam: '../private', year: '2024', indexNumber: 'A123' }), /valid index/);
  await assert.rejects(tools[2].execute({ exam: 'al', year: '24', indexNumber: 'A123' }), /valid index/);

  const originalFetch = globalThis.fetch;
  const calls: { url: string; body: string }[] = [];
  globalThis.fetch = async (input, init) => {
    calls.push({ url: String(input), body: String(init?.body) });
    return new Response(JSON.stringify({ id: 'capability-123', status: 'awaiting_verification', message: 'Complete the challenge.' }));
  };
  try {
    const result = await tools[2].execute({ exam: 'ol', year: '2025', indexNumber: '12345678' });
    assert.equal(started, 'capability-123');
    assert.deepEqual(calls, [{ url: '/api/lookups', body: JSON.stringify({ exam: 'ol', year: '2025', indexNumber: '12345678' }) }]);
    assert.equal((result as { status: string }).status, 'awaiting_verification');
  } finally { globalThis.fetch = originalFetch; controller.abort(); }
});
