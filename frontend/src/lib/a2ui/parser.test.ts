import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { MessageProcessor } from '@a2ui/web_core';
import { basicCatalog } from '@a2ui/web_core/catalogs/basic/v1';
import { parseA2UI } from './parser.ts';
import { createRuntime } from './runtime.ts';
import { foldUpdates } from './updates.ts';

// Copies of backend/internal/a2ui/testdata: the golden output of the Go builder
// (Go rewrites both copies with UPDATE_FIXTURES=1) and the A2UI v1.0 spec example.
const fixture = (name: string) => JSON.parse(readFileSync(new URL(`./fixtures/${name}.json`, import.meta.url), 'utf8')) as any[];
const profiles: Record<string, string> = { exam_choose_exam: 'exam', exam_choose_year: 'exam', exam_ready: 'exam', doenets_services: 'doenets', exam_result: 'result', exam_result_composed: 'result', sensitive_value: 'sensitive' };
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
    ['exam_choose_year', data => { surface(data).dataModel.year = ['2031']; }],
    ['exam_choose_year', data => { surface(data).dataModel.index = '87654321'; }],
    ['exam_choose_year', data => { comp(data, 'year').options[0].value = '2030-01'; }],
    ['exam_ready', data => { surface(data).dataModel.year = ['2031']; }],
    ['exam_ready', data => { surface(data).dataModel.exam = ['al']; }],
    ['exam_choose_exam', data => { delete surface(data).dataModel.index; }],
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
  assert.deepEqual(runtime.surface.model, { exam: ['ol'], year: ['2025(2026)'], index: '' });
  assert.deepEqual(runtime.failures(index), ['Enter a valid index number.']);
  runtime.set('/index', '1234567');
  assert.deepEqual(runtime.failures(index), ['Enter a valid index number.'], 'O/L needs 8 digits');
  runtime.set('/index', '12345678');
  assert.deepEqual(runtime.failures(index), []);
  assert.deepEqual(runtime.context(runtime.surface.components.get('submit')!), { exam: ['ol'], year: ['2025(2026)'], index: '12345678' });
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

// Live surface updates: the same surface changes in place; nothing else may.
const ID = 'exam_lookup_0123456789abcdef01234567';
const msg = (type: string, payload: object) => ({ version: '1.0', [type]: { surfaceId: ID, ...payload } });
const toOl = () => fixture('update_components').map((m: any) => ({ version: '1.0', ...m })).concat([msg('updateDataModel', { path: '/exam', value: ['ol'] }), msg('updateDataModel', { path: '/year', value: [] })]);

test('update fixtures are v1.0 messages for one surface', () => {
  for (const name of ['update_components', 'update_data_model', 'delete_surface']) {
    for (const m of fixture(name)) { assert.equal(m.version, '1.0', name); assert.equal(Object.values(m).find(v => typeof v === 'object')!['surfaceId' as never], ID, name); }
  }
});

test('updateComponents and updateDataModel change the same surface and prune what is no longer reachable', () => {
  const folded = foldUpdates(fixture('exam_choose_exam'), toOl());
  assert.equal(folded?.kind, 'updated');
  const next = parseA2UI((folded as any).snapshot)!;
  assert.equal(next.surfaceId, ID);
  assert.deepEqual(next.model, { exam: ['ol'], year: [], index: '' });
  assert.ok(next.components.has('year') && next.components.has('index'));
  assert.ok(!next.components.has('prepare') && !next.components.has('prepare_label'), 'orphans pruned');
  assert.equal((next.components.get('index') as any)['@checks'][0].condition.args.pattern, '^\\d{8}$');
});

test('the live runtime applies the update in place, keeps typed values and re-runs @checks', () => {
  const runtime = createRuntime(fixture('exam_ready'))!;   // O/L, year chosen
  runtime.set('/index', '1234567');
  const before = fixture('exam_ready');
  // Switch to A/L: index rule is 7 digits; the typed value is kept and now passes.
  const al = [msg('updateComponents', { components: [
    { id: 'index', component: 'TextField', label: 'Index number', variant: 'shortText', value: { '@path': '/index' }, '@checks': [{ condition: { '@call': 'regex', args: { value: { '@path': '/index' }, pattern: '^\\d{7}$' } }, message: 'Enter a valid index number.' }] },
    { id: 'index_hint', component: 'Text', text: 'Index numbers for this examination have 7 digits.', variant: 'caption' },
  ] }), msg('updateDataModel', { path: '/exam', value: ['al'] })];
  assert.deepEqual(runtime.failures(runtime.surface.components.get('index')!), ['Enter a valid index number.']);
  assert.equal(runtime.apply(al), true);
  assert.deepEqual(runtime.get('/exam'), ['al']);
  assert.equal(runtime.get('/index'), '1234567', 'typed value kept');
  assert.deepEqual(runtime.failures(runtime.surface.components.get('index')!), [], 'check re-run with the new rule');
  assert.deepEqual(runtime.values().year, ['2025(2026)'], 'a still-valid year is kept');
  assert.equal(before[0].createSurface.surfaceId, runtime.surface.surfaceId);
  runtime.dispose();
});

test('a year the new options no longer offer is cleared on the live surface', () => {
  const runtime = createRuntime(fixture('exam_choose_year'))!;
  runtime.set('/year', ['2025']);
  const yearPicker = { ...runtime.surface.components.get('year')!, options: [{ label: '2025(2026)', value: '2025(2026)' }] };
  assert.equal(runtime.apply([msg('updateComponents', { components: [yearPicker] })]), true);
  assert.deepEqual(runtime.get('/year'), []);
  runtime.dispose();
});

test('invalid, unknown-component, foreign-surface and misplaced updates are dropped and change nothing', () => {
  const base = fixture('exam_ready');
  const bad: Array<[string, unknown]> = [
    ['unknown component', [msg('updateComponents', { components: [{ id: 'evil', component: 'HTML', text: 'x' }] })]],
    ['other surface', [{ version: '1.0', updateDataModel: { surfaceId: 'exam_lookup_aaaaaaaaaaaaaaaaaaaaaaaa', path: '/exam', value: ['al'] } }]],
    ['unknown surface', [{ version: '1.0', updateDataModel: { surfaceId: 'rogue_0123456789abcdef01234567', path: '/exam', value: ['al'] } }]],
    ['createSurface in a batch', [fixture('exam_choose_exam')[0]]],
    ['v0.9', [{ version: 'v0.9.1', updateDataModel: { surfaceId: ID, path: '/exam', value: ['al'] } }]],
    ['unoffered exam', [msg('updateDataModel', { path: '/exam', value: ['rogue'] })]],
    ['unoffered year', [msg('updateDataModel', { path: '/year', value: ['1999'] })]],
    ['unknown model key', [msg('updateDataModel', { path: '/secret', value: 'x' })]],
    ['index written by server', [msg('updateDataModel', { path: '/index', value: '12345678' })]],
    ['literal binding', [msg('updateComponents', { components: [{ ...(base[0].createSurface.components.find((c: any) => c.id === 'index')), value: 'x' }] })]],
    ['changed button event', [msg('updateComponents', { components: [{ ...(base[0].createSurface.components.find((c: any) => c.id === 'submit')), action: { event: { name: 'openUrl', context: {} } } }] })]],
    ['extra key', [{ ...msg('updateDataModel', { path: '/exam', value: ['al'] }), extra: 1 }]],
    ['empty', []],
    ['not an array', { updateDataModel: {} }],
    ['too many', Array.from({ length: 21 }, () => msg('updateDataModel', { path: '/exam', value: ['ol'] }))],
    ['delete not last', [msg('deleteSurface', {}), msg('updateDataModel', { path: '/exam', value: ['ol'] })]],
  ];
  for (const [name, updates] of bad) {
    assert.equal(foldUpdates(base, updates), null, name);
    const runtime = createRuntime(base)!;
    assert.equal(runtime.apply(updates as any), false, `${name} (runtime)`);
    assert.deepEqual(runtime.values().exam, ['ol'], `${name}: surface unchanged`);
    runtime.dispose();
  }
  assert.equal(foldUpdates([], [msg('updateDataModel', { path: '/exam', value: ['al'] })]), null, 'no surface to update');
});

test('deleteSurface removes the surface', () => {
  assert.deepEqual(foldUpdates(fixture('exam_ready'), fixture('delete_surface')), { kind: 'deleted' });
  assert.equal(foldUpdates(fixture('exam_ready'), [msg('deleteSurface', { extra: 1 })]), null);
});

test('a whole-model updateDataModel replaces the model and picker values are re-checked', () => {
  const ok = foldUpdates(fixture('exam_ready'), [msg('updateDataModel', { value: { exam: ['ol'], year: [], index: '' } })]);
  assert.equal(ok?.kind, 'updated');
  assert.equal(foldUpdates(fixture('exam_ready'), [msg('updateDataModel', { value: { exam: ['ol'] } })]), null);
});

test('updates fold onto a proxied snapshot, as Svelte $state holds it in the browser', () => {
  const proxied = new Proxy(fixture('exam_choose_exam'), {});
  const deep = (value: any): any => value && typeof value === 'object' ? new Proxy(Array.isArray(value) ? value.map(deep) : Object.fromEntries(Object.entries(value).map(([k, v]) => [k, deep(v)])), {}) : value;
  assert.throws(() => structuredClone(deep(fixture('exam_choose_exam'))), 'structuredClone refuses proxies');
  assert.equal(foldUpdates(deep(fixture('exam_choose_exam')), deep(toOl()))?.kind, 'updated');
  assert.equal(foldUpdates(proxied, toOl())?.kind, 'updated');
});

// Agent-composed result layouts: the tree binds values by path; the data model holds them.
test('a composed result layout parses, carries its data and runs on web_core', () => {
  const parsed = parseA2UI(fixture('exam_result_composed'))!;
  assert.equal(parsed.profile, 'result');
  assert.equal(parsed.data?.subjects.length, 2);
  assert.ok([...parsed.components.values()].every(c => ['Column', 'Row', 'Text', 'Card', 'List', 'Divider'].includes(c.component)));
  const tree = JSON.stringify([...parsed.components.values()]);
  for (const value of ['Nimali', 'Physics', 'Z-score']) assert.ok(!tree.includes(value), `component tree holds ${value}`);
});

test('composed result layouts that break the policy are dropped whole', () => {
  const edits: [string, (data: any[]) => void][] = [
    ['unknown path', data => { comp(data, 'exam').text = { '@path': '/index' }; }],
    ['item path outside the list', data => { comp(data, 'exam').text = { '@path': 'grade' }; }],
    ['binding to the list', data => { comp(data, 'exam').text = { '@path': '/result/subjects' }; }],
    ['template over another path', data => { comp(data, 'subjects').children.path = '/result/name'; }],
    ['nested extra key', data => { comp(data, 'exam').action = {}; }],
    ['button', data => { surface(data).components.push({ id: 'go', component: 'Button', child: 'title', variant: 'primary', action: { event: { name: 'submitExamLookup', context: {} } } }); }],
    ['image', data => { comp(data, 'rule').component = 'Image'; }],
    ['bad enum', data => { comp(data, 'body').align = 'weird'; }],
    ['unstyled enum value', data => { comp(data, 'who').justify = 'spaceAround'; }],
    ['call as text', data => { comp(data, 'exam').text = { '@call': 'formatString', args: { value: '${/index}' } }; }],
    ['extra model key', data => { surface(data).dataModel.index = '1234567'; }],
    ['subject missing grade', data => { delete surface(data).dataModel.result.subjects[0].grade; }],
    ['too many subjects', data => { surface(data).dataModel.result.subjects = Array.from({ length: 51 }, () => ({ subject: 'a', grade: 'b' })); }],
    ['orphan', data => { surface(data).components.push({ id: 'orphan', component: 'Text', text: 'x', variant: 'body' }); }],
  ];
  for (const [name, edit] of edits) {
    const data = clone(fixture('exam_result_composed'));
    edit(data);
    assert.equal(parseA2UI(data), null, name);
  }
});

test('bindings are refused on a surface that has no data model, and outside the result profile', () => {
  const data = clone(fixture('exam_result_composed'));
  surface(data).dataModel = {};
  assert.equal(parseA2UI(data), null);
  const form = clone(fixture('exam_ready'));
  comp(form, 'title') && (comp(form, 'title').text = { '@path': '/result/name' });
  assert.equal(parseA2UI(form), null);
  const card = clone(fixture('exam_ready'));
  surface(card).components.push({ id: 'rule', component: 'Divider' });
  assert.equal(parseA2UI(card), null);
});

test('a composed result surface stays static: data model and component updates are refused', () => {
  const data = fixture('exam_result_composed');
  const id = surface(data).surfaceId;
  const update = (type: string, payload: object) => [{ version: '1.0', [type]: { surfaceId: id, ...payload } }];
  assert.equal(foldUpdates(data, update('updateDataModel', { path: '/result/name', value: 'x' })), null);
  assert.equal(foldUpdates(data, update('updateDataModel', { value: clone(surface(data).dataModel) })), null);
  assert.equal(foldUpdates(data, update('updateComponents', { components: [{ id: 'exam', component: 'Text', text: 'x', variant: 'body' }] })), null);
  assert.equal(foldUpdates(data, update('updateComponents', { components: [{ id: 'x', component: 'Image', url: 'https://x.test/a.png' }] })), null);
  assert.equal(foldUpdates(data, update('deleteSurface', {}))?.kind, 'deleted');
});

test('a sensitive-value surface carries only a placeholder handle, never a value', () => {
  const data = fixture('sensitive_value');
  assert.deepEqual(parseA2UI(data)?.model, { handle: '⟦pii:nic:0123456789abcdef0123456789abcdef⟧' });
  for (const [name, mutate] of Object.entries({
    'a raw value as the handle': (d: any[]) => { surface(d).dataModel.handle = '912345678V'; },
    'a value already in the model': (d: any[]) => { surface(d).dataModel.value = '912345678V'; },
    'literal text where the binding is': (d: any[]) => { comp(d, 'value').text = '912345678V'; },
    'a text field': (d: any[]) => { surface(d).components.push({ id: 'x', component: 'TextField', label: 'x', variant: 'shortText', value: { '@path': '/value' } }); },
  })) {
    const copy = clone(data);
    mutate(copy);
    assert.equal(parseA2UI(copy), null, name);
  }
});
