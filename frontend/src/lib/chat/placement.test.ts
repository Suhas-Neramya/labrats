import { test } from 'node:test';
import assert from 'node:assert/strict';
import { formVisible, lookupSlot } from './placement.ts';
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
