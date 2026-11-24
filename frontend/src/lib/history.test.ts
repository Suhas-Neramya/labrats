import { test } from 'node:test';
import assert from 'node:assert/strict';
import { HISTORY_KEY, loadHistory, saveHistory } from './history.ts';
import type { History } from './history.ts';

test('saves and restores multiple chats, selected conversation, and result cards', () => {
  let raw: string | null = null;
  const storage = { getItem(key: string) { assert.equal(key, HISTORY_KEY); return raw; }, setItem(key: string, value: string) { assert.equal(key, HISTORY_KEY); raw = value; } };
  assert.equal(loadHistory(storage), null);
  const history: History = { activeId: 'second', chats: [
    { id: 'first', updatedAt: 1, messages: [{ role: 'user', content: 'O/L results' }, { role: 'assistant', content: 'Which year?' }], lookup: null },
    { id: 'second', updatedAt: 2, messages: [], lookup: { id: 'lookup-id', status: 'complete', message: 'Result retrieved', result: { exam: 'A/L', year: '2025', subjects: [{ subject: 'Physics', grade: 'A' }] } } },
  ] };
  saveHistory(storage, history);
  assert.deepEqual(loadHistory(storage), history);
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
