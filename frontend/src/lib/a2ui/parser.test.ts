import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { MessageProcessor } from '@a2ui/web_core';
import { basicCatalog } from '@a2ui/web_core/catalogs/basic/v1';
import { parseA2UI } from './parser.ts';
import { createRuntime } from './runtime.ts';

// Copies of backend/internal/a2ui/testdata: the golden output of the Go builder
// (Go rewrites both copies with UPDATE_FIXTURES=1) and the A2UI v1.0 spec example.
const fixture = (name: string) => JSON.parse(readFileSync(new URL(`./fixtures/${name}.json`, import.meta.url), 'utf8')) as any[];
const profiles: Record<string, string> = { exam_choose_exam: 'exam', exam_choose_year: 'exam', exam_ready: 'exam', doenets_services: 'doenets', exam_result: 'result' };
const surface = (data: any[]) => data[0].createSurface;
const comp = (data: any[], id: string) => surface(data).components.find((c: any) => c.id === id);
const clone = <T>(value: T): T => JSON.parse(JSON.stringify(value));

test('every v1.0 fixture parses under the policy layer and runs on web_core', () => {
  for (const [name, profile] of Object.entries(profiles)) {
    const data = fixture(name);
    assert.equal(parseA2UI(data)?.profile, profile, name);
    const runtime = createRuntime(data);
    assert.ok(runtime, name);
    runtime.dispose();
  }
});

test('the spec v1.0 example is valid for web_core but is not a trusted GOVAI surface', () => {
  const data = fixture('spec_example');
  assert.deepEqual(new MessageProcessor([basicCatalog]).processMessagesWithErrors(clone(data)), []);
  assert.equal(parseA2UI(data), null);
});

test('v0.9.1 surfaces, the removed h3 variant and bare path bindings are dropped', () => {
  const id = 'exam_lookup_0123456789abcdef01234567';
  const v09 = [
    { version: 'v0.9.1', createSurface: { surfaceId: id, catalogId: 'https://a2ui.org/specification/v0_9/catalogs/basic/catalog.json' } },
    { version: 'v0.9.1', updateComponents: { surfaceId: id, components: [{ id: 'root', component: 'Column', children: [] }] } },
    { version: 'v0.9.1', updateDataModel: { surfaceId: id, path: '/', value: { exam: '', year: '' } } },
  ];
  assert.equal(parseA2UI(v09), null);
  const h3 = fixture('exam_choose_exam'); comp(h3, 'title').variant = 'h3'; assert.equal(parseA2UI(h3), null);
  const bare = fixture('exam_choose_exam'); comp(bare, 'exam').value = { path: '/exam' }; assert.equal(parseA2UI(bare), null);
  const bareChecks = fixture('exam_choose_exam'); const exam = comp(bareChecks, 'exam'); exam.checks = exam['@checks']; delete exam['@checks']; assert.equal(parseA2UI(bareChecks), null);
  const theme = fixture('exam_choose_exam'); surface(theme).theme = {}; assert.equal(parseA2UI(theme), null);
  assert.equal(parseA2UI(null), null);
  assert.equal(parseA2UI([]), null);
  assert.equal(parseA2UI([...fixture('exam_choose_exam'), ...fixture('exam_choose_exam')]), null);
});

test('unknown components, properties, surfaces and catalogs are dropped', () => {
  const mutations: Array<[string, (data: any[]) => void]> = [
    ['exam_choose_exam', data => { comp(data, 'title').component = 'HTML'; }],
    ['exam_choose_exam', data => { comp(data, 'title').onclick = 'alert(1)'; }],
    ['exam_choose_exam', data => { comp(data, 'title').url = 'javascript:alert(1)'; }],
    ['exam_choose_exam', data => { data[0].createSurface.surfaceId = 'rogue_0123456789abcdef01234567'; }],
    ['exam_choose_exam', data => { data[0].createSurface.catalogId = 'https://evil.example/catalog.json'; }],
    ['exam_choose_exam', data => { data[0].version = '1.1'; }],
    ['exam_choose_exam', data => { data[0].extra = true; }],
    ['exam_choose_exam', data => { surface(data).components[0].children.push('missing'); }],
    ['exam_choose_exam', data => { surface(data).components[0].children.push('root'); }],
    ['exam_choose_exam', data => { surface(data).components.push({ id: 'orphan', component: 'Text', text: 'x', variant: 'body' }); }],
    ['exam_choose_exam', data => { comp(data, 'title').text = 'x'.repeat(501); }],
    ['exam_choose_exam', data => { comp(data, 'exam').options[0].value = 'bad'; }],
    ['exam_choose_exam', data => { comp(data, 'exam').options[1].label = comp(data, 'exam').options[0].label; }],
    ['exam_choose_exam', data => { comp(data, 'exam')['@checks'] = []; }],
    ['exam_choose_exam', data => { comp(data, 'exam')['@checks'][0].condition['@call'] = 'openUrl'; }],
    ['exam_choose_exam', data => { comp(data, 'prepare').action.event.name = 'runJavascript'; }],
    ['exam_choose_exam', data => { comp(data, 'prepare').action.event.context.exam = 'al'; }],
    ['exam_choose_exam', data => { comp(data, 'prepare').action.event.context.secret = { '@path': '/secret' }; }],
    ['exam_choose_exam', data => { surface(data).dataModel.exam = ['al']; }],
    ['exam_choose_year', data => { comp(data, 'index')['@checks'][0].condition.args.pattern = '.*'; }],
    ['exam_choose_year', data => { comp(data, 'index')['@checks'][0].condition.args.pattern = '^\\d{7}$'; }],
    ['exam_choose_year', data => { delete comp(data, 'index')['@checks']; }],
    ['exam_choose_year', data => { surface(data).dataModel.year = ['2025']; }],
    ['exam_choose_year', data => { surface(data).dataModel.indexNumber = '87654321'; }],
    ['exam_choose_year', data => { comp(data, 'year').options[0].value = '2030-01'; }],
    ['exam_ready', data => { surface(data).dataModel.year = []; }],
    ['exam_ready', data => { comp(data, 'submit').action.event.name = 'prepareExamLookup'; }],
    ['exam_ready', data => { comp(data, 'index').variant = 'obscured'; }],
    ['doenets_services', data => { comp(data, 'section').options.pop(); }],
    ['doenets_services', data => { comp(data, 'section').options[0].value = 'secret'; }],
    ['doenets_services', data => { comp(data, 'continue').action.event.name = 'submitAnything'; }],
    ['doenets_services', data => { comp(data, 'query').value = { '@path': '/secret' }; }],
    ['doenets_services', data => { surface(data).dataModel.query = 'x'.repeat(201); }],
    ['doenets_services', data => { comp(data, 'query')['@checks'] = [{ condition: { '@call': 'required', args: { value: { '@path': '/query' } } }, message: 'x' }]; }],
    ['exam_result', data => { surface(data).components.push({ id: 'go', component: 'Button', child: 'title', variant: 'primary', action: { event: { name: 'submitExamLookup', context: {} } } }); surface(data).components[0].children.push('go'); }],
    ['exam_result', data => { comp(data, 'title').component = 'TextField'; }],
    ['exam_result', data => { surface(data).dataModel.leak = 'x'; }],
    ['exam_result', data => { comp(data, 'details').text = 'é'.repeat(2001); }],
  ];
  for (const [name, mutate] of mutations) {
    const data = fixture(name);
    mutate(data);
    assert.equal(parseA2UI(data), null, `${name}: ${mutate}`);
  }
});

test('the exam form validates the index number with the server-built @checks', () => {
  const runtime = createRuntime(fixture('exam_ready'))!;
  const index = runtime.surface.components.get('index')!;
  assert.deepEqual(runtime.surface.model, { exam: ['ol'], year: ['2025(2026)'], indexNumber: '' });
  assert.deepEqual(runtime.failures(index), ['Enter a valid index number.']);
  runtime.set('/indexNumber', '1234567');
  assert.deepEqual(runtime.failures(index), ['Enter a valid index number.'], 'O/L needs 8 digits');
  runtime.set('/indexNumber', '12345678');
  assert.deepEqual(runtime.failures(index), []);
  assert.deepEqual(runtime.context(runtime.surface.components.get('submit')!), { exam: ['ol'], year: ['2025(2026)'], indexNumber: '12345678' });
});

test('year labels and values are copied exactly and never auto-selected', () => {
  const data = fixture('exam_choose_year');
  assert.deepEqual(comp(data, 'year').options.map((o: any) => [o.label, o.value]), [['2025', '2025'], ['2025(2026)', '2025(2026)']]);
  const runtime = createRuntime(data)!;
  assert.deepEqual(runtime.get('/year'), []);
  assert.deepEqual(runtime.failures(runtime.surface.components.get('year')!), ['Choose an offered year.']);
  runtime.set('/year', ['2025(2026)']);
  assert.deepEqual(runtime.failures(runtime.surface.components.get('year')!), []);
});

test('the service browser resolves its action context from the data model', () => {
  const runtime = createRuntime(fixture('doenets_services'))!;
  runtime.set('/query', 'past papers');
  runtime.set('/language', ['si']);
  assert.deepEqual(runtime.context(runtime.surface.components.get('continue')!), { section: ['news'], query: 'past papers', language: ['si'] });
});

test('the result surface is read-only and carries no model', () => {
  const parsed = parseA2UI(fixture('exam_result'))!;
  assert.deepEqual(parsed.model, {});
  assert.ok([...parsed.components.values()].every(c => ['Column', 'Row', 'Text'].includes(c.component)));
});
