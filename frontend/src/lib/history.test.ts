import { test } from 'node:test';
import assert from 'node:assert/strict';
import { HISTORY_KEY, loadHistory, mergeChats, saveHistory } from './history.ts';
import type { History } from './history.ts';

const a2ui = [
  { version: 'v0.9.1', createSurface: { surfaceId: 'exam_lookup_0123456789abcdef01234567', catalogId: 'https://a2ui.org/specification/v0_9/catalogs/basic/catalog.json' } },
  { version: 'v0.9.1', updateComponents: { surfaceId: 'exam_lookup_0123456789abcdef01234567', components: [
    { id: 'root', component: 'Column', align: 'stretch', children: ['text', 'exam', 'year', 'index', 'button'] },
    { id: 'text', component: 'Text', text: 'Lookup', variant: 'h3' },
    { id: 'exam', component: 'ChoicePicker', variant: 'mutuallyExclusive', options: [{ label: 'A/L', value: 'al' }, { label: 'O/L', value: 'ol' }, { label: 'Scholarship', value: 'scholarship' }], value: { path: '/exam' } },
    { id: 'year', component: 'TextField', label: 'Year', variant: 'shortText', value: { path: '/year' } },
    { id: 'index', component: 'TextField', label: 'Index', variant: 'shortText', value: { path: '/indexNumber' } },
    { id: 'button', component: 'Button', child: 'text', variant: 'primary', action: { event: { name: 'submitExamLookup', context: { surfaceId: 'exam_lookup_0123456789abcdef01234567' } } } },
  ] } },
  { version: 'v0.9.1', updateDataModel: { surfaceId: 'exam_lookup_0123456789abcdef01234567', path: '/', value: { exam: 'al', year: '', indexNumber: '' } } },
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

test('saves and restores multiple chats, selected conversation, and result cards', () => {
  let raw: string | null = null;
  const storage = { getItem(key: string) { assert.equal(key, HISTORY_KEY); return raw; }, setItem(key: string, value: string) { assert.equal(key, HISTORY_KEY); raw = value; } };
  assert.equal(loadHistory(storage), null);
  const history: History = { activeId: 'second', chats: [
    { id: 'first', updatedAt: 1, messages: [{ role: 'user', content: 'O/L results' }, { role: 'assistant', content: 'Which year?' }], lookup: null, a2ui },
    { id: 'second', updatedAt: 2, messages: [], lookup: { id: 'lookup-id', status: 'complete', message: 'Result retrieved', result: { exam: 'A/L', year: '2025', subjects: [{ subject: 'Physics', grade: 'A' }] } }, a2ui: serviceA2ui, documentIds: ['doc-123'] },
  ] };
  saveHistory(storage, history);
  assert.deepEqual(loadHistory(storage), history);
  assert.deepEqual(loadHistory(storage)?.chats[0].a2ui, a2ui);
  assert.deepEqual(loadHistory(storage)?.chats[1].a2ui, serviceA2ui);
  assert.deepEqual(loadHistory(storage)?.chats[1].documentIds, ['doc-123']);
  assert.equal(raw!.includes('image'), false);
});

test('rejects corrupt cache, duplicate chats, and incomplete conversation pairs', () => {
  for (const raw of ['{', '{}', JSON.stringify({ activeId: 'a', chats: [{ id: 'a', updatedAt: 1, messages: [{ role: 'user', content: 'pending' }], lookup: null }] }), JSON.stringify({ activeId: 'a', chats: Array(2).fill({ id: 'a', updatedAt: 1, messages: [], lookup: null }) })]) {
    assert.throws(() => loadHistory({ getItem: () => raw }));
  }
});

test('storage failures are surfaced rather than silently discarding saved chats', () => {
  assert.throws(() => saveHistory({ setItem() { throw new Error('Quota exceeded'); } }, { activeId: 'a', chats: [] }), /Quota/);
});

test('merges offline edits without replacing newer local conversations', () => {
  const chat = (id: string, updatedAt: number) => ({ id, updatedAt, messages: [], lookup: null });
  assert.deepEqual(mergeChats([chat('a', 3), chat('b', 1)], [chat('a', 2), chat('b', 4), chat('c', 2)]), [chat('b', 4), chat('a', 3), chat('c', 2)]);
});
