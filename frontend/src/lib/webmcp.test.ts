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
  assert.deepEqual(tools.map((tool) => tool.name), ['list_exam_services', 'get_exam_service', 'start_exam_lookup', 'list_doenets_sections', 'read_doenets_content', 'show_exam_lookup_form', 'show_doenets_services']);
  assert.deepEqual(Object.keys(tools[5].inputSchema.properties as object), ['exam', 'year']);
  assert.deepEqual(Object.keys(tools[6].inputSchema.properties as object), []);
  await assert.rejects(tools[2].execute({ exam: '../private', year: '2024', indexNumber: 'A123' }), /valid index/);
  await assert.rejects(tools[2].execute({ exam: 'al', year: '24', indexNumber: 'A123' }), /valid index/);

  const originalFetch = globalThis.fetch;
  const calls: { url: string; body: string }[] = [];
  globalThis.fetch = async (input, init) => {
    if (input === '/api/health') return new Response(JSON.stringify({ status: 'ok' }));
    calls.push({ url: String(input), body: String(init?.body) });
    return new Response(JSON.stringify({ id: 'capability-123', status: 'awaiting_verification', message: 'Complete the challenge.' }));
  };
  try {
    const result = await tools[2].execute({ exam: 'ol', year: '2025', indexNumber: '12345678' });
    assert.equal(started, 'capability-123');
    assert.deepEqual(calls, [{ url: '/api/lookups', body: JSON.stringify({ exam: 'ol', year: '2025', indexNumber: '12345678' }) }]);
    assert.deepEqual(result, { status: 'awaiting_verification', message: 'The secure lookup is ready in chat. Complete it there.' });
  } finally { globalThis.fetch = originalFetch; controller.abort(); }
});

test('WebMCP public content tools validate inputs and pass content and forms to UI callbacks', async () => {
  const tools: Parameters<ModelContext['registerTool']>[0][] = [];
  const controller = new AbortController();
  const context: ModelContext = { registerTool(tool) { tools.push(tool); } };
  const contents: unknown[] = [];
  const forms: unknown[] = [];
  await registerExamTools(context, controller.signal, () => {}, (content) => contents.push(content), (form) => forms.push(form));

  const originalFetch = globalThis.fetch;
  const calls: { url: string; method?: string; body?: unknown }[] = [];
  globalThis.fetch = async (input, init) => {
    if (input === '/api/health') return new Response(JSON.stringify({ status: 'ok' }));
    const url = String(input);
    calls.push({ url, method: init?.method, body: init?.body });
    if (url === '/api/doenets/sections') return new Response(JSON.stringify([{ id: 'exams', name: 'Exams', description: 'Exam info', mode: 'read' }]));
    if (url.startsWith('/api/doenets/content?')) return new Response(JSON.stringify({ section: 'exams', source: 'doenets.lk', fetchedAt: '2026-11-24T00:00:00Z', items: [{ title: 'Exam dates' }] }));
    if (url === '/api/doenets/form') return new Response(JSON.stringify({ a2ui: [{ version: 'v0.9.1', createSurface: { surfaceId: 'doenets_services_0123456789abcdef01234567' } }] }));
    if (url === '/api/services/exams/form') return new Response(JSON.stringify({ a2ui: [{ version: 'v0.9.1' }] }));
    throw new Error(`Unexpected request: ${url}`);
  };
  try {
    const list = tools[3];
    const read = tools[4];
    const showForm = tools[5];
    const showServices = tools[6];
    assert.deepEqual(await list.execute({}), [{ id: 'exams', name: 'Exams', description: 'Exam info', mode: 'read' }]);
    await assert.rejects(list.execute({ arbitrary: 'url' }), /Unexpected tool arguments/);
    await assert.rejects(read.execute({ section: 'exams', query: 'x'.repeat(201) }), /200 characters or fewer/);
    await assert.rejects(read.execute({ section: '../admin' }), /valid section/);
    await assert.rejects(read.execute({ section: 'exams', language: 'xx' }), /Language/);
    await assert.rejects(read.execute({ section: 'exams', limit: 0 }), /Limit/);
    await assert.rejects(read.execute({ section: 'exams', password: 'secret' }), /Unexpected tool arguments/);
    const content = await read.execute({ section: 'exam-notices', query: 'A/L dates', language: 'si', limit: 7 });
    assert.deepEqual(contents, [content]);
    assert.equal(calls.at(-1)?.url, '/api/doenets/content?section=exam-notices&query=A%2FL+dates&language=si&limit=7');
    assert.deepEqual(await showForm.execute({}), { message: 'The secure examination lookup form is ready in chat. The user must enter their details there.' });
    assert.deepEqual(forms, [[{ version: 'v0.9.1' }]]);
    assert.deepEqual(calls.at(-1), { url: '/api/services/exams/form', method: 'POST', body: undefined });
    await showForm.execute({ exam: 'ol', year: '2025' });
    assert.deepEqual(calls.at(-1), { url: '/api/services/exams/form', method: 'POST', body: JSON.stringify({ exam: 'ol', year: '2025' }) });
    await assert.rejects(showForm.execute({ exam: 'ol', year: '24' }), /four digit year/);
    await assert.rejects(showForm.execute({ indexNumber: '1234567' }), /Unexpected tool arguments/);
    const servicesForm = await showServices.execute({});
    assert.deepEqual(servicesForm, { message: 'The Department of Examinations services form is ready. It can be used to read public official information.' });
    const serviceMessages = forms[2] as unknown as { createSurface: { surfaceId: string } }[];
    assert.match(serviceMessages[0].createSurface.surfaceId, /^doenets_services_[0-9a-f]{24}$/);
    assert.deepEqual(calls.at(-1), { url: '/api/doenets/form', method: undefined, body: undefined });
    await assert.rejects(showServices.execute({ query: 'secret' }), /Unexpected tool arguments/);
  } finally { globalThis.fetch = originalFetch; controller.abort(); }
});
