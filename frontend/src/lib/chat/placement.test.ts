import { test } from 'node:test';
import assert from 'node:assert/strict';
import { archiveLookup, cardsAfter, cardsAtEnd, formVisible, lookupSlot, restoreLookups, saveLookups } from './placement.ts';
import type { Lookup } from '../api/types.ts';
import { HISTORY_KEY, loadHistory, saveHistory } from './history.ts';

test('a lookup card stays under the message that started it as the chat grows', () => {
  const anchor = 2;
  for (const count of [2, 3, 4, 6]) {
    const slot = lookupSlot(anchor, count);
    assert.equal(slot, Math.min(anchor, count));
    assert.equal(slot < count, count > anchor, `card sits mid-chat only once newer messages exist (count=${count})`);
  }
});

test('a lookup without a usable anchor falls back to the end of the chat', () => {
  for (const anchor of [undefined, null, 0, -1, 1.5, '2', Number.NaN]) assert.equal(lookupSlot(anchor, 5), 5);
  assert.equal(lookupSlot(9, 4), 4);
});

test('the submitted form is hidden while its lookup runs or finishes and returns after a failure', () => {
  assert.equal(formVisible(true, 'failed'), true);
  for (const status of ['loading', 'awaiting_verification', 'complete'] as const) assert.equal(formVisible(true, status), false);
});

test('a form that has not been submitted always shows, even beside a running lookup', () => {
  for (const status of [undefined, 'loading', 'awaiting_verification', 'complete', 'failed'] as const) assert.equal(formVisible(false, status), true);
});

test('history keeps a lookup anchor across save and load', () => {
  let raw: string | null = null;
  const storage = { getItem: () => raw, setItem: (_key: string, value: string) => { raw = value; } };
  const lookup = { id: 'x'.repeat(24), status: 'failed' as const, message: 'Invalid index number.', anchor: 2 };
  saveHistory(storage, { activeId: 'a', chats: [{ id: 'a', updatedAt: 1, messages: [{ role: 'user', content: 'a' }, { role: 'assistant', content: 'b' }], lookup, a2ui: undefined }] });
  assert.ok(raw);
  assert.equal(loadHistory({ getItem: key => key === HISTORY_KEY ? raw : null })?.chats[0].lookup?.anchor, 2);
});

const card = (id: string, status: Lookup['status'], anchor: number, message = id): Lookup => ({ id, status, message, anchor });

test('two lookups in one chat give two cards, each under its own message', () => {
  const first = card('a'.repeat(24), 'failed', 2, 'Invalid index number.');
  const second = card('b'.repeat(24), 'complete', 6, 'Results received');
  const cards = [first, second];
  const count = 8;
  const perMessage = Array.from({ length: count }, (_, index) => cardsAfter(cards, index, count).map(item => item.id));
  assert.deepEqual(perMessage[1], [first.id]);
  assert.deepEqual(perMessage[5], [second.id]);
  assert.equal(perMessage.flat().length, 2);
  assert.deepEqual(cardsAtEnd(cards, count), []);
});

test('a card anchored at the last message renders after the conversation, in order', () => {
  const cards = [card('a'.repeat(24), 'failed', 4), card('b'.repeat(24), 'loading', 4)];
  assert.deepEqual(cardsAtEnd(cards, 4).map(item => item.id), cards.map(item => item.id));
  assert.deepEqual(cardsAfter(cards, 3, 4), []);
});

test('starting a new lookup keeps the finished one and drops one that never finished', () => {
  const failed = card('a'.repeat(24), 'failed', 2);
  assert.deepEqual(archiveLookup([], failed).map(item => item.id), [failed.id]);
  assert.deepEqual(archiveLookup([], card('p'.repeat(24), 'awaiting_verification', 2)), []);
  assert.deepEqual(archiveLookup([failed], null), [failed]);
});

test('only the five newest finished lookups are kept', () => {
  let earlier: Lookup[] = [];
  for (let i = 0; i < 7; i++) earlier = archiveLookup(earlier, card(String(i).repeat(24), 'failed', i + 1));
  assert.deepEqual(earlier.map(item => item.anchor), [3, 4, 5, 6, 7]);
});

test('reloading a saved chat brings back every card with its anchor', () => {
  const first = card('a'.repeat(24), 'failed', 2, 'Invalid index number.');
  const second = card('b'.repeat(24), 'complete', 6, 'Results received');
  const saved = saveLookups([first], second);
  assert.equal(saved?.id, second.id);
  assert.deepEqual(restoreLookups(JSON.parse(JSON.stringify(saved))).map(item => [item.id, item.anchor]), [[first.id, 2], [second.id, 6]]);
  assert.equal(saveLookups([], null), null);
  assert.equal(saveLookups([first], null)?.id, first.id);
  assert.deepEqual(restoreLookups(null), []);
});

test('history round-trips two lookups in one chat', () => {
  let raw: string | null = null;
  const storage = { getItem: () => raw, setItem: (_key: string, value: string) => { raw = value; } };
  const lookup = saveLookups([card('a'.repeat(24), 'failed', 2, 'Invalid index number.')], card('b'.repeat(24), 'failed', 4, 'Invalid index number.'));
  const messages = [0, 1, 2, 3, 4, 5].map(i => ({ role: i % 2 ? 'assistant' as const : 'user' as const, content: String(i) }));
  saveHistory(storage, { activeId: 'a', chats: [{ id: 'a', updatedAt: 1, messages, lookup }] });
  const loaded = loadHistory({ getItem: key => key === HISTORY_KEY ? raw : null });
  assert.deepEqual(restoreLookups(loaded!.chats[0].lookup).map(item => item.anchor), [2, 4]);
});
