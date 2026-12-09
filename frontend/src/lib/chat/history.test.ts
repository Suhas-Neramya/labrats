import { test } from 'node:test';
import { readFileSync } from 'node:fs';
import assert from 'node:assert/strict';
import { HISTORY_KEY, chatTitle, loadActiveChatId, mergeChats, purgeStoredChats, saveActiveChatId, savableSurface } from './history.ts';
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
