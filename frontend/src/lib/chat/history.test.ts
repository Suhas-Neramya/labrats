import { test } from 'node:test';
import { readFileSync } from 'node:fs';
import assert from 'node:assert/strict';
import { HISTORY_KEY, loadActiveChatId, mergeChats, purgeStoredChats, saveActiveChatId, savableSurface } from './history.ts';
import { parseA2UI } from '../a2ui/parser.ts';

/** A Storage stand-in that records every value written. */
function memoryStorage(initial: Record<string, string> = {}) {
  const values = new Map(Object.entries(initial));
  const written: string[] = [];
  return {
    values, written,
    get length() { return values.size; },
    key: (i: number) => [...values.keys()][i] ?? null,
    getItem: (key: string) => values.get(key) ?? null,
    setItem: (key: string, value: string) => { written.push(`${key}=${value}`); values.set(key, value); },
    removeItem: (key: string) => { values.delete(key); },
  };
}

test('saving the open chat writes only its id, never message text', () => {
  const storage = memoryStorage();
  saveActiveChatId(storage, 'chat-1');
  assert.equal(loadActiveChatId(storage), 'chat-1');
  assert.deepEqual(storage.written, ['gov-ai.active-chat=chat-1']);
});

test('the active chat id is ignored when absent or oversized', () => {
  assert.equal(loadActiveChatId(memoryStorage()), null);
  assert.equal(loadActiveChatId(memoryStorage({ 'gov-ai.active-chat': 'x'.repeat(81) })), null);
  assert.equal(loadActiveChatId(memoryStorage({ 'gov-ai.active-chat': '../x' })), null);
});

test('old stored chat bodies and recovery backups are purged; other keys stay', () => {
  const body = JSON.stringify({ activeId: 'a', chats: [{ id: 'a', messages: [{ role: 'user', content: 'My NIC is 199012345678' }] }] });
  const storage = memoryStorage({ [HISTORY_KEY]: body, [`${HISTORY_KEY}.recovery.1`]: body, 'govai-language': 'si', 'gov-ai.active-chat': 'a' });
  purgeStoredChats(storage);
  assert.deepEqual([...storage.values.keys()].sort(), ['gov-ai.active-chat', 'govai-language']);
  assert.equal([...storage.values.values()].some(value => value.includes('199012345678')), false);
});

test('purging empty storage is a no-op', () => {
  const storage = memoryStorage();
  purgeStoredChats(storage);
  assert.equal(storage.values.size, 0);
});

test('merges offline edits without replacing newer local conversations', () => {
  const chat = (id: string, updatedAt: number) => ({ id, updatedAt, messages: [], lookup: null });
  assert.deepEqual(mergeChats([chat('a', 3), chat('b', 1)], [chat('a', 2), chat('b', 4), chat('c', 2)]), [chat('b', 4), chat('a', 3), chat('c', 2)]);
});

test('only exam and doenets surfaces are saved; a generated tool form is transient so the server never sees its field names', () => {
  const generated = JSON.parse(readFileSync(new URL('../a2ui/fixtures/form_doenets_lookup.json', import.meta.url), 'utf8'));
  assert.equal(parseA2UI(generated)?.profile, 'form');
  assert.equal(savableSurface(generated), undefined);
  assert.equal(savableSurface([]), undefined);
});
