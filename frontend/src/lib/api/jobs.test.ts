import assert from 'node:assert/strict';
import test from 'node:test';
import { toLookup } from './jobs.ts';
import type { Job } from './jobs.ts';

const base: Job = { id: 'job-0123456789abcdef', serviceId: 'exams', status: 'needs_input', progress: [{ en: 'Complete verification below to retrieve your results.' }], summary: '' };

test('a native captcha step shows the hCaptcha widget', () => {
  const lookup = toLookup({ ...base, pending: { kind: 'captcha_click', prompt: { en: 'x' }, widget: { type: 'hcaptcha', siteKey: 'site' }, expiresAt: '' } });
  assert.equal(lookup.status, 'awaiting_verification');
  assert.deepEqual(lookup.verification, { type: 'hcaptcha', siteKey: 'site' });
  assert.equal(lookup.message, 'Complete verification below to retrieve your results.');
});

test('an image captcha step leaves verification to the image challenge', () => {
  const lookup = toLookup({ ...base, pending: { kind: 'captcha_image', prompt: { en: 'x' }, imageUrl: '/api/jobs/x/step/image', expiresAt: '' } });
  assert.equal(lookup.status, 'awaiting_verification');
  assert.equal(lookup.verification, undefined);
});

test('finished and expired jobs map to complete and failed cards', () => {
  const surface = [{ version: '1.0' }] as unknown as Job['surface'];
  assert.equal(toLookup({ ...base, status: 'done', surface }).a2ui, surface);
  assert.equal(toLookup({ ...base, status: 'done' }).status, 'complete');
  assert.equal(toLookup({ ...base, status: 'expired' }).status, 'failed');
  assert.equal(toLookup({ ...base, status: 'running', progress: [] }).message, '');
});
