import { test } from 'node:test';
import { readFileSync } from 'node:fs';
import assert from 'node:assert/strict';
import { HISTORY_KEY, chatTitle, loadHistory, mergeChats, restoreHistory, saveHistory, savableSurface } from './history.ts';
import { parseA2UI } from '../a2ui/parser.ts';
import type { History } from './history.ts';

const fixture = (name: string) => JSON.parse(readFileSync(new URL(`../a2ui/fixtures/${name}.json`, import.meta.url), 'utf8')) as any[];
const a2ui = fixture('exam_choose_exam');
const serviceA2ui = fixture('doenets_services');
const resultA2ui = fixture('exam_result');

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
  const stagedForm = fixture('exam_ready');
  saveHistory(storage, { activeId: 'a', chats: [{ id: 'a', updatedAt: 1, messages: [], lookup: null, a2ui: stagedForm }] });
  assert.ok(raw!.includes('"/index"'));
  assert.equal(raw!.includes('87654321'), false);
});

test('saved v0.9.1 surfaces are dropped on restore while their chat text is kept', () => {
  const id = 'exam_lookup_0123456789abcdef01234567';
  const v09 = [{ version: 'v0.9.1', createSurface: { surfaceId: id, catalogId: 'https://a2ui.org/specification/v0_9/catalogs/basic/catalog.json' } }];
  const values = new Map([[HISTORY_KEY, JSON.stringify({ activeId: 'a', chats: [{ id: 'a', updatedAt: 1, messages: [{ role: 'user', content: 'Hi' }, { role: 'assistant', content: 'Hello' }], lookup: null, a2ui: v09 }] })]]);
  const recovered = restoreHistory({ getItem: key => values.get(key) ?? null, setItem: (key, value) => { values.set(key, value); } });
  assert.equal(recovered?.chats[0].a2ui, undefined);
  assert.equal(recovered?.chats[0].messages.length, 2);
});

test('a saved v0.9.1 result surface is dropped on restore and the chat and its parsed result are kept', () => {
  const lookup = { id: 'l'.repeat(24), status: 'complete', message: 'done', result: { exam: 'al', year: '2025', subjects: [{ subject: 'Maths', grade: 'A' }] },
    a2ui: [{ version: 'v0.9.1', createSurface: { surfaceId: 'exam_result_0123456789abcdef01234567', catalogId: 'https://a2ui.org/specification/v0_9/catalogs/basic/catalog.json' } }] };
  const values = new Map([[HISTORY_KEY, JSON.stringify({ activeId: 'a', chats: [{ id: 'a', updatedAt: 1, messages: [{ role: 'user', content: 'Hi' }, { role: 'assistant', content: 'Hello' }], lookup }] })]]);
  const recovered = restoreHistory({ getItem: key => values.get(key) ?? null, setItem: (key, value) => { values.set(key, value); } });
  assert.equal(recovered?.chats.length, 1);
  assert.equal(recovered?.chats[0].lookup?.a2ui, undefined);
  assert.equal(recovered?.chats[0].lookup?.result?.subjects[0].grade, 'A');
});

test('a bad earlier lookup rejects the chat, and a v0.9.1 surface on one is dropped on restore', () => {
  const lookup = (extra: object) => ({ id: 'l'.repeat(24), status: 'failed', message: 'x', earlier: [{ id: 'e'.repeat(24), status: 'complete', message: 'done', ...extra }] });
  const chat = (value: object) => ({ id: 'a', updatedAt: 1, messages: [{ role: 'user', content: 'Hi' }, { role: 'assistant', content: 'Hello' }], lookup: value });
  assert.throws(() => loadHistory({ getItem: () => JSON.stringify({ activeId: 'a', chats: [chat(lookup({ status: 'nope' }))] }) }));
  const v09 = [{ version: 'v0.9.1', createSurface: { surfaceId: 'exam_result_0123456789abcdef01234567', catalogId: 'https://a2ui.org/specification/v0_9/catalogs/basic/catalog.json' } }];
  const values = new Map([[HISTORY_KEY, JSON.stringify({ activeId: 'a', chats: [chat(lookup({ a2ui: v09, result: { exam: 'al', year: '2025', subjects: [{ subject: 'Maths', grade: 'A' }] } }))] })]]);
  const recovered = restoreHistory({ getItem: key => values.get(key) ?? null, setItem: (key, value) => { values.set(key, value); } });
  const earlier = (recovered?.chats[0].lookup as unknown as { earlier: { a2ui?: unknown; result?: { subjects: { grade: string }[] } }[] }).earlier[0];
  assert.equal(earlier.a2ui, undefined);
  assert.equal(earlier.result?.subjects[0].grade, 'A');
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

test('a saved chat stores the surface as it stands after updates, so a reload shows the latest form', async () => {
  const { foldUpdates } = await import('../a2ui/updates.ts');
  const { parseA2UI } = await import('../a2ui/parser.ts');
  const id = 'exam_lookup_0123456789abcdef01234567';
  const first = foldUpdates(a2ui, fixture('update_components').map((m: any) => ({ version: '1.0', ...m })).concat([{ version: '1.0', updateDataModel: { surfaceId: id, path: '/exam', value: ['ol'] } }]));
  assert.equal(first?.kind, 'updated');
  // A second update folds onto the first snapshot, not onto the original surface.
  const second = foldUpdates((first as any).snapshot, [{ version: '1.0', updateDataModel: { surfaceId: id, path: '/year', value: ['2025(2026)'] } }]);
  assert.equal(second?.kind, 'updated');
  const snapshot = (second as any).snapshot;
  let raw = '';
  saveHistory({ setItem: (_key: string, value: string) => { raw = value; } }, { activeId: 'c', chats: [{ id: 'c', updatedAt: 1, messages: [], lookup: null, a2ui: snapshot }] });
  const restored = loadHistory({ getItem: () => raw })!.chats[0].a2ui!;
  const surface = parseA2UI(restored)!;
  assert.equal(surface.surfaceId, id);
  assert.deepEqual(surface.model, { exam: ['ol'], year: ['2025(2026)'], index: '' });
  assert.ok(surface.components.has('index_hint') && !surface.components.has('prepare'));
});

test('only exam and doenets surfaces are saved; a generated tool form is transient so the server never sees its field names', () => {
  const generated = JSON.parse(readFileSync(new URL('../a2ui/fixtures/form_doenets_lookup.json', import.meta.url), 'utf8'));
  assert.equal(parseA2UI(generated)?.profile, 'form');
  assert.equal(savableSurface(generated), undefined);
  assert.equal(savableSurface([]), undefined);
});

const chatWith = (content: string) => ({ id: 'c', updatedAt: 1, messages: [{ role: 'user' as const, content }, { role: 'assistant' as const, content: 'ok' }], lookup: null });

test('chat titles never show raw sensitive values', () => {
  const cases: [string, string, string][] = [
    ['check results for NIC 199012345678 please', 'check results for NIC [NIC] please', '199012345678'],
    ['old NIC 901234567V', 'old NIC [NIC]', '901234567'],
    ['call me on 0771234567', 'call me on [PHONE]', '0771234567'],
    ['my index number is 1234567', 'my index number is [EXAM INDEX]', '1234567'],
    ['passport N1234567', 'passport [PASSPORT]', 'N1234567'],
    ['account number 123456789012', 'account number [BANK ACCOUNT]', '123456789012'],
    ['tin 123456789', 'tin [TIN]', '123456789'],
  ];
  for (const [input, title, raw] of cases) {
    const got = chatTitle(chatWith(input));
    assert.equal(got, title);
    assert.ok(!got.includes(raw));
  }
});

test('chat titles render saved placeholders as neutral labels', () => {
  assert.equal(chatTitle(chatWith('NIC ⟦pii:nic:0123456789abcdef0123456789abcdef⟧ and ⟦pii:phone:fedcba9876543210fedcba9876543210⟧')), 'NIC [NIC] and [PHONE]');
  assert.equal(chatTitle(chatWith('⟦pii:future_kind:0123456789abcdef0123456789abcdef⟧')), '[PRIVATE]');
});

test('chat titles mask before truncating, so a value cut at the limit cannot leak a prefix', () => {
  const title = chatTitle(chatWith(`${'a'.repeat(150)} 199012345678`));
  assert.ok(!/\d{4}/.test(title));
});

test('chat titles keep ordinary text and the empty fallback', () => {
  assert.equal(chatTitle(chatWith('O/L results 2025(2026)')), 'O/L results 2025(2026)');
  assert.equal(chatTitle({ ...chatWith(''), messages: [] }), 'Examination lookup');
});

test('chat titles mask spaced digits, plates and long input, and keep exam terms', () => {
  assert.equal(chatTitle(chatWith('index 12 34 567 and tin 123-456-789')), 'index [EXAM INDEX] and tin [TIN]');
  assert.equal(chatTitle(chatWith('plate CAB-1234 and 12 sri 3456')), 'plate [VEHICLE] and [VEHICLE]');
  assert.equal(chatTitle(chatWith('GCE-2025 and AL-2025 and re-2025')), 'GCE-2025 and AL-2025 and re-2025');
  assert.equal(chatTitle(chatWith('+94 77 123 4567')), '[PHONE]');
  assert.equal(chatTitle(chatWith('தமிழ் சுட்டெண் 1234567')), 'தமிழ் சுட்டெண் [EXAM INDEX]');
  assert.equal(chatTitle(chatWith('index' + ' '.repeat(200000) + 'x')).length <= 160, true);
});
