import { test } from 'node:test';
import assert from 'node:assert/strict';
import { HISTORY_KEY, loadHistory, mergeChats, restoreHistory, saveHistory } from './history.ts';
import type { History } from './history.ts';

const a2ui = [
  { version: 'v0.9.1', createSurface: { surfaceId: 'exam_lookup_0123456789abcdef01234567', catalogId: 'https://a2ui.org/specification/v0_9/catalogs/basic/catalog.json' } },
  { version: 'v0.9.1', updateComponents: { surfaceId: 'exam_lookup_0123456789abcdef01234567', components: [
    { id: 'root', component: 'Column', align: 'stretch', children: ['text', 'exam', 'button'] },
    { id: 'text', component: 'Text', text: 'Lookup', variant: 'h3' },
    { id: 'exam', component: 'ChoicePicker', variant: 'mutuallyExclusive', options: [{ label: 'A/L', value: 'al' }, { label: 'O/L', value: 'ol' }], value: { path: '/exam' } },
    { id: 'button', component: 'Button', child: 'text', variant: 'primary', action: { event: { name: 'prepareExamLookup', context: { surfaceId: 'exam_lookup_0123456789abcdef01234567' } } } },
  ] } },
  { version: 'v0.9.1', updateDataModel: { surfaceId: 'exam_lookup_0123456789abcdef01234567', path: '/', value: { exam: '', year: '' } } },
];
const serviceSurfaceId = 'doenets_services_0123456789abcdef01234567';
const serviceIds = ['examresults', 'examcalendar', 'downloads', 'gallery', 'contactus', 'tellcommissioner', 'procurementnotices', 'services', 'news', 'articles', 'evaluationreports', 'pastpapers', 'otherexamresults', 'statistics', 'applicationcalledexams', 'resultsreleased'];
const serviceA2ui = [
  { version: 'v0.9.1', createSurface: { surfaceId: serviceSurfaceId, catalogId: 'https://a2ui.org/specification/v0_9/catalogs/basic/catalog.json' } },
  { version: 'v0.9.1', updateComponents: { surfaceId: serviceSurfaceId, components: [
    { id: 'root', component: 'Column', align: 'stretch', children: ['title', 'section', 'query', 'language', 'button'] },
    { id: 'title', component: 'Text', text: 'Government services', variant: 'h3' },
    { id: 'section', component: 'ChoicePicker', variant: 'mutuallyExclusive', options: serviceIds.map(value => ({ label: value, value })), value: { path: '/section' } },
    { id: 'query', component: 'TextField', label: 'Search query', variant: 'shortText', value: { path: '/query' } },
    { id: 'language', component: 'ChoicePicker', variant: 'mutuallyExclusive', options: [{ label: 'English', value: 'en' }, { label: 'Sinhala', value: 'si' }, { label: 'Tamil', value: 'ta' }], value: { path: '/language' } },
    { id: 'button', component: 'Button', child: 'title', variant: 'primary', action: { event: { name: 'readDoenetsService', context: { surfaceId: serviceSurfaceId } } } },
  ] } },
  { version: 'v0.9.1', updateDataModel: { surfaceId: serviceSurfaceId, path: '/', value: { section: 'news', query: '', language: 'en' } } },
];
const resultA2ui = [
  { version: 'v0.9.1', createSurface: { surfaceId: 'exam_result_0123456789abcdef01234567', catalogId: 'https://a2ui.org/specification/v0_9/catalogs/basic/catalog.json' } },
  { version: 'v0.9.1', updateComponents: { surfaceId: 'exam_result_0123456789abcdef01234567', components: [
    { id: 'root', component: 'Column', align: 'stretch', children: ['title', 'subject_row'] },
    { id: 'title', component: 'Text', text: 'Examination results', variant: 'h3' },
    { id: 'subject_row', component: 'Row', align: 'stretch', children: ['subject', 'grade'] },
    { id: 'subject', component: 'Text', text: 'Mathematics', variant: 'body' },
    { id: 'grade', component: 'Text', text: 'A', variant: 'h3' },
  ] } },
  { version: 'v0.9.1', updateDataModel: { surfaceId: 'exam_result_0123456789abcdef01234567', path: '/', value: {} } },
];

test('saves and restores multiple chats, selected conversation, and result cards', () => {
  let raw: string | null = null;
  const storage = { getItem(key: string) { assert.equal(key, HISTORY_KEY); return raw; }, setItem(key: string, value: string) { assert.equal(key, HISTORY_KEY); raw = value; } };
  assert.equal(loadHistory(storage), null);
  const history: History = { activeId: 'second', chats: [
    { id: 'first', updatedAt: 1, messages: [{ role: 'user', content: 'O/L results' }, { role: 'assistant', content: 'Which year?' }], lookup: null, a2ui },
    { id: 'second', updatedAt: 2, messages: [], lookup: { id: 'lookup-id', status: 'complete', message: 'Result retrieved', result: { exam: 'A/L', year: '2025', subjects: [{ subject: 'Physics', grade: 'A' }] }, a2ui: resultA2ui }, a2ui: serviceA2ui, documentIds: ['doc-123'] },
  ] };
  saveHistory(storage, history);
  assert.deepEqual(loadHistory(storage), history);
  assert.deepEqual(loadHistory(storage)?.chats[0].a2ui, a2ui);
  assert.deepEqual(loadHistory(storage)?.chats[1].a2ui, serviceA2ui);
  assert.deepEqual(loadHistory(storage)?.chats[1].lookup?.a2ui, resultA2ui);
  assert.deepEqual(loadHistory(storage)?.chats[1].documentIds, ['doc-123']);
  assert.equal(raw!.includes('image'), false);
});

test('only complete lookups can save validated read-only result surfaces', () => {
  const base = { id: 'lookup', message: 'Result', result: { exam: 'A/L', year: '2025', subjects: [] }, a2ui: resultA2ui };
  const make = (lookup: unknown) => JSON.stringify({ activeId: 'a', chats: [{ id: 'a', updatedAt: 1, messages: [], lookup }] });
  assert.ok(loadHistory({ getItem: () => make({ ...base, status: 'complete' }) }));
  assert.throws(() => loadHistory({ getItem: () => make({ ...base, status: 'loading' }) }), /result surface/);
  assert.throws(() => loadHistory({ getItem: () => make({ ...base, status: 'complete', a2ui }) }), /result surface/);
  assert.throws(() => loadHistory({ getItem: () => JSON.stringify({ activeId: 'a', chats: [{ id: 'a', updatedAt: 1, messages: [], lookup: null, a2ui: resultA2ui }] }) }), /A2UI surface/);
});

test('history keeps the protected index field definition without storing entered values', () => {
  let raw: string | null = null;
  const storage = { getItem: () => raw, setItem: (_key: string, value: string) => { raw = value; } };
  const stagedForm = JSON.parse(JSON.stringify(a2ui)) as any[];
  stagedForm[1].updateComponents.components = [
    { id: 'root', component: 'Column', align: 'stretch', children: ['text', 'year', 'index', 'button'] },
    { id: 'text', component: 'Text', text: 'Lookup', variant: 'h3' },
    { id: 'year', component: 'ChoicePicker', variant: 'mutuallyExclusive', options: [{ label: '2025', value: '2025' }], value: { path: '/year' } },
    { id: 'index', component: 'TextField', label: 'Index number', variant: 'shortText', value: { path: '/indexNumber' } },
    { id: 'button', component: 'Button', child: 'text', variant: 'primary', action: { event: { name: 'submitExamLookup', context: { surfaceId: 'exam_lookup_0123456789abcdef01234567' } } } },
  ];
  stagedForm[2].updateDataModel.value = { exam: 'ol', year: '' };
  saveHistory(storage, { activeId: 'a', chats: [{ id: 'a', updatedAt: 1, messages: [], lookup: null, a2ui: stagedForm }] });
  assert.ok(raw!.includes('/indexNumber'));
  assert.equal(raw!.includes('87654321'), false);
});

test('rejects corrupt cache, duplicate chats, and incomplete conversation pairs', () => {
  for (const raw of ['{', '{}', JSON.stringify({ activeId: 'a', chats: [{ id: 'a', updatedAt: 1, messages: [{ role: 'user', content: 'pending' }], lookup: null }] }), JSON.stringify({ activeId: 'a', chats: Array(2).fill({ id: 'a', updatedAt: 1, messages: [], lookup: null }) })]) {
    assert.throws(() => loadHistory({ getItem: () => raw }));
  }
});

test('storage failures are surfaced rather than silently discarding saved chats', () => {
  assert.throws(() => saveHistory({ setItem() { throw new Error('Quota exceeded'); } }, { activeId: 'a', chats: [] }), /Quota/);
});

test('recovers valid chats when obsolete A2UI data invalidates the saved cache', () => {
  const original = JSON.stringify({ activeId: 'old', chats: [
    { id: 'old', updatedAt: 1, messages: [{ role: 'user', content: 'Keep this question' }, { role: 'assistant', content: 'Keep this answer' }], lookup: null, a2ui: [{ version: 'obsolete' }] },
    { id: 'good', updatedAt: 2, messages: [], lookup: null },
    { id: 'bad', updatedAt: 3, messages: [{ role: 'assistant', content: 'invalid pair' }], lookup: null },
  ] });
  const values = new Map([[HISTORY_KEY, original]]);
  const storage = { getItem: (key: string) => values.get(key) ?? null, setItem: (key: string, value: string) => { values.set(key, value); } };

  const recovered = restoreHistory(storage);

  assert.deepEqual(recovered, { activeId: 'old', chats: [
    { id: 'old', updatedAt: 1, messages: [{ role: 'user', content: 'Keep this question' }, { role: 'assistant', content: 'Keep this answer' }], lookup: null },
    { id: 'good', updatedAt: 2, messages: [], lookup: null },
  ] });
  const backups = [...values.entries()].filter(([key]) => key.startsWith(`${HISTORY_KEY}.recovery.`));
  assert.equal(backups.length, 1);
  assert.equal(backups[0][1], original);
});

test('backs up corrupt raw data and returns an empty history', () => {
  const values = new Map([[HISTORY_KEY, '{broken']]);
  const storage = { getItem: (key: string) => values.get(key) ?? null, setItem: (key: string, value: string) => { values.set(key, value); } };

  const recovered = restoreHistory(storage);
  assert.ok(recovered);
  assert.equal(typeof recovered.activeId, 'string');
  assert.deepEqual(recovered.chats, []);
  const backup = [...values.entries()].find(([key]) => key.startsWith(`${HISTORY_KEY}.recovery.`));
  assert.equal(backup?.[1], '{broken');
});

test('does not recover if preserving the original cache fails', () => {
  const original = '{broken';
  let stored = original;
  const storage = {
    getItem: (key: string) => key === HISTORY_KEY ? stored : null,
    setItem(key: string) {
      assert.notEqual(key, HISTORY_KEY);
      throw new Error('Backup failed');
    },
  };

  assert.throws(() => restoreHistory(storage), /Backup failed/);
  assert.equal(stored, original);
});

test('valid and absent caches do not create recovery backups', () => {
  let raw: string | null = null;
  const writes: string[] = [];
  const storage = { getItem: (key: string) => key === HISTORY_KEY ? raw : null, setItem: (key: string, value: string) => { writes.push(key); if (key === HISTORY_KEY) raw = value; } };

  assert.equal(restoreHistory(storage), null);
  raw = JSON.stringify({ activeId: 'a', chats: [] });
  assert.deepEqual(restoreHistory(storage), { activeId: 'a', chats: [] });
  assert.deepEqual(writes, []);
});

test('merges offline edits without replacing newer local conversations', () => {
  const chat = (id: string, updatedAt: number) => ({ id, updatedAt, messages: [], lookup: null });
  assert.deepEqual(mergeChats([chat('a', 3), chat('b', 1)], [chat('a', 2), chat('b', 4), chat('c', 2)]), [chat('b', 4), chat('a', 3), chat('c', 2)]);
});
