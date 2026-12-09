import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { parseA2UI } from './parser.ts';
import { createRuntime } from './runtime.ts';
import { advanceForm, fetchFormStep, formValues, parseFormEvent, submitForm } from './forms.ts';

// Copy of the Go builder's output for the DoENETS lookup schema (backend/internal/a2ui/testdata).
const fixture = () => JSON.parse(readFileSync(new URL('./fixtures/form_doenets_lookup.json', import.meta.url), 'utf8')) as any[];
const comp = (data: any[], id: string) => data[0].createSurface.components.find((c: any) => c.id === id);

test('the generated DoENETS lookup form parses as a form surface and runs on web_core', () => {
  const data = fixture();
  assert.equal(parseA2UI(data)?.profile, 'form');
  const runtime = createRuntime(data)!;
  assert.ok(runtime);
  const submit = comp(data, 'submit');
  assert.deepEqual(Object.keys(runtime.context(submit)).sort(), ['exam', 'indexNumber', 'year']);
  runtime.dispose();
});

test('schema checks surface as field errors until the values are valid', () => {
  const runtime = createRuntime(fixture())!;
  const index = comp(fixture(), 'sf3');
  // sf3 is a protected field: it only checks that a handle exists; the server checks the real value.
  assert.deepEqual(runtime.failures(runtime.surface.components.get('sf3')!), ['Index number is required.']);
  runtime.set('/indexNumber', '⟦pii:field:0123456789abcdef0123456789abcdef⟧');
  assert.deepEqual(runtime.failures(runtime.surface.components.get('sf3')!), []);
  assert.ok(index);
  runtime.set('/exam', ['ol']);
  assert.deepEqual(runtime.failures(runtime.surface.components.get('f1')!), []);
  runtime.dispose();
});

test('form surfaces that step outside the allowed shape are dropped', () => {
  const mutations: Array<[string, (data: any[]) => void]> = [
    ['unknown component', data => { comp(data, 'title').component = 'HTML'; }],
    ['extra key', data => { comp(data, 'f2').onclick = 'x'; }],
    ['literal context', data => { comp(data, 'submit').action.event.context.year = '2025'; }],
    ['missing context field', data => { delete comp(data, 'submit').action.event.context.year; }],
    ['context for another path', data => { comp(data, 'submit').action.event.context.year = { '@path': '/exam' }; }],
    ['bad event name', data => { comp(data, 'submit').action.event.name = 'runJavascript'; }],
    ['event with a url-like tool', data => { comp(data, 'submit').action.event.name = 'submit:../x'; }],
    ['unknown check call', data => { comp(data, 'sf3')['@checks'][0].condition['@call'] = 'openUrl'; }],
    ['uncompilable pattern', data => { comp(data, 'f2')['@checks'].push({ condition: { '@call': 'regex', args: { value: { '@path': '/year' }, pattern: '([' } }, message: 'x' }); }],
    ['oversized pattern', data => { comp(data, 'f2')['@checks'].push({ condition: { '@call': 'regex', args: { value: { '@path': '/year' }, pattern: 'a'.repeat(301) } }, message: 'x' }); }],
    ['check bound to another field', data => { comp(data, 'sf3')['@checks'][0].condition.args.value = { '@path': '/year' }; }],
    ['nested path', data => { comp(data, 'f2').value = { '@path': '/a/b' }; }],
    ['model value outside the options', data => { data[0].createSurface.dataModel.exam = ['mba']; }],
    ['model missing a field', data => { delete data[0].createSurface.dataModel.year; }],
    ['model with an extra key', data => { data[0].createSurface.dataModel.extra = 'x'; }],
    ['duplicate option', data => { comp(data, 'f1').options[1].value = 'al'; }],
    ['protected field that starts with a value', data => { data[0].createSurface.dataModel.indexNumber = '1234567'; }],
    ['protected field with a pattern check', data => { comp(data, 'sf3')['@checks'].push({ condition: { '@call': 'regex', args: { value: { '@path': '/indexNumber' }, pattern: '^a$' } }, message: 'x' }); }],
    ['plain field turned obscured with a value', data => { comp(data, 'f2').variant = 'obscured'; data[0].createSurface.dataModel.year = '2025'; }],
    ['wrong surface id', data => { data[0].createSurface.surfaceId = 'formx_0123456789abcdef01234567'; }],
    ['column children as a list template', data => { comp(data, 'root').children = { componentId: 'f1', path: '/rows' }; }],
    ['second button', data => { data[0].createSurface.components.push({ ...comp(data, 'submit'), id: 'again' }); }],
    ['orphan', data => { data[0].createSurface.components.push({ id: 'orphan', component: 'Text', text: 'x', variant: 'body' }); }],
  ];
  for (const [name, mutate] of mutations) {
    const data = fixture();
    mutate(data);
    assert.equal(parseA2UI(data), null, name);
  }
});

test('form events name the tool, and only submit or next are accepted', () => {
  assert.deepEqual(parseFormEvent('submit:doenets_start_lookup'), { action: 'submit', tool: 'doenets_start_lookup' });
  assert.deepEqual(parseFormEvent('next:demo_apply'), { action: 'next', tool: 'demo_apply' });
  for (const bad of ['submit:', 'submit:Bad', 'run:demo', 'submit:a/b', 'prepareExamLookup']) assert.equal(parseFormEvent(bad), null, bad);
});

test('picker lists are flattened and values trimmed', () => {
  assert.deepEqual(formValues({ exam: ['al'], year: ' 2025 ', empty: [] }), { exam: 'al', year: '2025', empty: '' });
});

test('multi-step forms keep earlier values until the last step submits them all', () => {
  const first = advanceForm({ step: 0, values: {} }, { name: 'A' }, { action: 'next', tool: 'demo_apply' });
  assert.deepEqual(first, { progress: { step: 1, values: { name: 'A' } } });
  const last = advanceForm(first.progress, { district: 'Kandy' }, { action: 'submit', tool: 'demo_apply' });
  assert.deepEqual(last.submit, { name: 'A', district: 'Kandy' });
});

test('submitForm posts values to the fixed form route and returns the note and surface', async () => {
  const originalFetch = globalThis.fetch;
  const calls: { url: string; method?: string; body?: unknown }[] = [];
  globalThis.fetch = async (input, init) => {
    if (input === '/api/health') return new Response(JSON.stringify({ status: 'ok' }));
    calls.push({ url: String(input), method: init?.method, body: init?.body });
    return new Response(JSON.stringify({ note: 'The user submitted the demo_lookup form.' }));
  };
  try {
    const result = await submitForm('demo_lookup', { indexNumber: '1234567' });
    assert.equal(result.note, 'The user submitted the demo_lookup form.');
    assert.deepEqual(calls, [{ url: '/api/forms/demo_lookup/submit', method: 'POST', body: JSON.stringify({ values: { indexNumber: '1234567' } }) }]);
    assert.throws(() => submitForm('../admin', {}), /Unknown service form/);
  } finally { globalThis.fetch = originalFetch; }
});

test('a generated form changes in place with updateDataModel and updateComponents on its stable id', async () => {
  const { foldUpdates } = await import('./updates.ts');
  const data = fixture();
  const id = data[0].createSurface.surfaceId;
  const model = foldUpdates(data, [{ version: '1.0', updateDataModel: { surfaceId: id, path: '/exam', value: ['al'] } }]);
  assert.equal(model?.kind, 'updated');
  assert.deepEqual((parseA2UI((model as any).snapshot) as any).model.exam, ['al']);
  const text = { id: 'title', component: 'Text', text: '### Changed', variant: 'body' };
  const components = foldUpdates(data, [{ version: '1.0', updateComponents: { surfaceId: id, components: [text] } }]);
  assert.equal(components?.kind, 'updated');
  // a value outside the picker's options is refused and the surface stays as it was
  assert.equal(foldUpdates(data, [{ version: '1.0', updateDataModel: { surfaceId: id, path: '/exam', value: ['zzz'] } }]), null);
  assert.equal(foldUpdates(data, [{ version: '1.0', updateDataModel: { surfaceId: id, path: '/other', value: ['al'] } }]), null);
});

test('fetchFormStep asks the fixed step route and refuses unusable names and steps', async () => {
  const originalFetch = globalThis.fetch;
  const urls: string[] = [];
  globalThis.fetch = async (input) => {
    if (input === '/api/health') return new Response(JSON.stringify({ status: 'ok' }));
    urls.push(String(input));
    return new Response(JSON.stringify({ a2ui: fixture() }));
  };
  try {
    assert.equal((await fetchFormStep('demo_apply', 1)).length, 1);
    assert.deepEqual(urls, ['/api/forms/demo_apply/steps/1']);
    await assert.rejects(fetchFormStep('../x', 1), /Unknown service form/);
    await assert.rejects(fetchFormStep('demo_apply', -1), /Unknown service form/);
  } finally { globalThis.fetch = originalFetch; }
});
