import { test } from 'node:test';
import assert from 'node:assert/strict';
import { suggestions } from './suggestions.ts';
import si from './i18n/si.ts';
import ta from './i18n/ta.ts';

test('keeps the A/L results suggestion and adds birth certificate and Grama Niladhari', () => {
  const texts = suggestions.map((s) => s.text);
  assert.ok(texts.includes('How can I check A/L results?'));
  assert.ok(texts.includes('I need a copy of my birth certificate'));
  assert.ok(texts.includes('Find my Grama Niladhari officer'));
  assert.equal(new Set(texts).size, texts.length);
});

test('every suggestion is translated into Sinhala and Tamil', () => {
  for (const { text } of suggestions) {
    assert.ok(si[text]?.trim(), `si missing: ${text}`);
    assert.ok(ta[text]?.trim(), `ta missing: ${text}`);
  }
});
