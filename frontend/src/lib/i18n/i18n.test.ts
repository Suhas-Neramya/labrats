import { test } from 'node:test';
import assert from 'node:assert/strict';
import { loadLanguage, translate } from './index.ts';
import si from './si.ts';
import ta from './ta.ts';

test('both dictionaries cover the same keys with non-empty text', () => {
  assert.deepEqual(Object.keys(si).sort(), Object.keys(ta).sort());
  for (const text of [...Object.values(si), ...Object.values(ta)]) assert.ok(text.trim());
});

test('loads a language on demand and falls back to the English key', async () => {
  assert.equal(translate('New chat', 'si'), 'New chat');
  await loadLanguage('si');
  assert.equal(translate('New chat', 'si'), si['New chat']);
  assert.equal(translate('Not translated', 'si'), 'Not translated');
  assert.equal(translate('New chat', 'en'), 'New chat');
});
