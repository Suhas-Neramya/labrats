import { test } from 'node:test';
import assert from 'node:assert/strict';
import { hidePlaceholders, lockChip, ownHandles, userSegments } from './placeholders.ts';
import type { Message } from '../api/types.ts';

const nic = '⟦pii:nic:472c795ac32b70031c38ec18aae9fdca⟧';
const phone = '⟦pii:phone:0123456789abcdef0123456789abcdef⟧';

test('own handles come only from the person\'s messages, once each', () => {
  const messages: Message[] = [
    { role: 'user', content: `My NIC is ${nic} and again ${nic}` },
    { role: 'assistant', content: `You gave ${phone}` },
    { role: 'user', content: `call ${phone}` },
  ];
  assert.deepEqual(ownHandles(messages), [nic, phone]);
  assert.deepEqual(ownHandles([{ role: 'assistant', content: nic }]), []);
});

test('a user message shows resolved values and lock chips, never the raw token', () => {
  const segments = userSegments(`My NIC is ${nic}, phone ${phone}`, { [nic]: '912345678V' });
  assert.deepEqual(segments, [{ text: 'My NIC is ' }, { text: '912345678V' }, { text: ', phone ' }, { chip: '🔒 PHONE' }]);
  assert.ok(!JSON.stringify(segments).includes('⟦'));
});

test('a handle that did not resolve shows a lock chip, and plain text is untouched', () => {
  assert.deepEqual(userSegments(nic, {}), [{ chip: '🔒 NIC' }]);
  assert.deepEqual(userSegments('hello', {}), [{ text: 'hello' }]);
  assert.deepEqual(userSegments(`x ${nic}`, { constructor: 'x' }), [{ text: 'x ' }, { chip: '🔒 NIC' }]);
});

test('assistant text never reveals a value', () => {
  assert.equal(hidePlaceholders(`I saved ${nic} for you`), 'I saved 🔒 NIC for you');
  assert.equal(lockChip('something_new'), '🔒 PRIVATE');
});

test('resolved values live beside the messages, which keep the placeholder text a save sends', () => {
  const messages: Message[] = [{ role: 'user', content: `My NIC is ${nic}` }];
  const before = JSON.stringify(messages);
  userSegments(messages[0].content, { [nic]: '912345678V' });
  hidePlaceholders(messages[0].content);
  assert.equal(JSON.stringify(messages), before);
  assert.ok(!JSON.stringify(messages).includes('912345678V'));
});
