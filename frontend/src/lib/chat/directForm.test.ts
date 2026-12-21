import { test } from 'node:test';
import assert from 'node:assert/strict';
import { directForm } from './directForm.ts';

test('/form/exam-results opens the exam results form; other paths open nothing', () => {
  assert.equal(directForm('/form/exam-results'), 'examresults');
  assert.equal(directForm('/form/exam-results/'), 'examresults');
  for (const path of ['/', '/form', '/form/other', '/form/exam-results/x', '/a2ui']) assert.equal(directForm(path), undefined);
});
