import test from 'node:test';
import assert from 'node:assert/strict';
import { createServer as createFixtureServer } from 'node:http';
import { createHttpServer } from '../server.js';
import { createWorker, desktopUserAgent } from '../worker.js';
import { createStubSite, boomSite } from './stub-site.js';

const userAgents = [];
const page = `<!doctype html><body>
  <input id="name"><input id="code"><div id="cap" style="width:200px;height:60px;background:#ccc">captcha</div><input id="cap-answer">
  <button id="go" onclick="document.getElementById('out').textContent=['name','code','cap-answer'].map(i=>document.getElementById(i).value).join(':')">Go</button>
  <p id="out"></p></body>`;
const fixture = createFixtureServer((req, res) => {
  userAgents.push(req.headers['user-agent']);
  res.writeHead(200, { 'content-type': 'text/html' });
  res.end(page);
});
let otherHits = 0;
const other = createFixtureServer((req, res) => { otherHits++; res.end('other origin'); });

let url, otherUrl;
test.before(async () => {
  await Promise.all([fixture, other].map(s => new Promise(r => s.listen(0, '127.0.0.1', r))));
  url = `http://127.0.0.1:${fixture.address().port}/`;
  otherUrl = `http://127.0.0.1:${other.address().port}/`;
});
test.after(() => { fixture.close(); other.close(); });

async function until(worker, id, accept) {
  const deadline = Date.now() + 12_000;
  while (Date.now() < deadline) {
    const state = await worker.get(id);
    if (accept(state)) return state;
    await new Promise(r => setTimeout(r, 20));
  }
  throw new Error('timed out');
}

test('desktop user agent hides the headless marker', () => {
  assert.equal(desktopUserAgent('141.0.7390.37'), 'Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/141.0.0.0 Safari/537.36');
});

test('a second site runs a job through otp, captcha image and confirm without touching the core', async t => {
  const worker = createWorker({ sites: { stub: createStubSite(url) } });
  t.after(() => worker.close());
  const started = await worker.start({ site: 'stub', input: { name: 'Nimal' } });
  assert.equal(started.status, 'running');

  let state = await until(worker, started.id, s => s.status === 'needs_input');
  assert.deepEqual(state.pending, { kind: 'otp', prompt: 'Enter the code', image: false });
  await assert.rejects(worker.answer(started.id, { type: 'text', text: '1' }), /type otp/);
  await assert.rejects(worker.image(started.id), /not waiting/);
  await worker.answer(started.id, { type: 'otp', text: '654321' });

  state = await until(worker, started.id, s => s.pending?.kind === 'captcha_image');
  assert.equal(state.pending.image, true);
  const image = await worker.image(started.id);
  assert.ok(Buffer.from(image.image, 'base64').length > 100);
  assert.deepEqual([image.width, image.height], [200, 60]);
  await worker.answer(started.id, { type: 'text', text: 'xk7' });

  state = await until(worker, started.id, s => s.pending?.kind === 'confirm');
  await assert.rejects(worker.answer(started.id, { type: 'confirm' }), /confirm: boolean/);
  await worker.answer(started.id, { type: 'confirm', confirm: true });

  state = await until(worker, started.id, s => s.status === 'done');
  assert.equal(state.result.echo, 'Nimal:654321:xk7');
  assert.equal(state.pending, undefined);
  assert.ok(userAgents.length > 0 && userAgents.every(ua => /^Mozilla\/5\.0 .*Chrome\/\d+/.test(ua) && !/Headless/.test(ua)), userAgents.join());
});

test('declining the confirm step fails the job without submitting', async t => {
  const worker = createWorker({ sites: { stub: createStubSite(url) } });
  t.after(() => worker.close());
  const { id } = await worker.start({ site: 'stub', input: { name: 'Nimal' } });
  await until(worker, id, s => s.pending?.kind === 'otp');
  await worker.answer(id, { type: 'otp', text: '1' });
  await until(worker, id, s => s.pending?.kind === 'captcha_image');
  await worker.answer(id, { type: 'text', text: 'a' });
  await until(worker, id, s => s.pending?.kind === 'confirm');
  await worker.answer(id, { type: 'confirm', confirm: false });
  const state = await until(worker, id, s => s.status === 'failed');
  assert.equal(state.message, 'Cancelled by the user.');
});

test('rejects unknown sites and bad input, and never leaks unsafe error text', async t => {
  const worker = createWorker({ sites: { stub: createStubSite(url), boom: boomSite } });
  t.after(() => worker.close());
  await assert.rejects(worker.start({ site: 'https://example.com' }), { status: 404 });
  await assert.rejects(worker.start({ site: 'toString' }), { status: 404 });
  await assert.rejects(worker.start({ site: 'stub', input: {} }), { status: 400 });
  const { id } = await worker.start({ site: 'boom', input: {} });
  const state = await until(worker, id, s => s.status === 'failed');
  assert.doesNotMatch(JSON.stringify(state), /1234567|secret/);
});

test('the main frame may not leave the site origin', async t => {
  const wander = { ...createStubSite(url), id: 'wander', async run({ page }) { await page.goto(otherUrl); return { text: await page.content() }; } };
  const worker = createWorker({ sites: { wander } });
  t.after(() => worker.close());
  const { id } = await worker.start({ site: 'wander', input: { name: 'x' } });
  const state = await until(worker, id, s => s.status !== 'running');
  assert.equal(state.status, 'failed');
  assert.equal(otherHits, 0);
});

test('a finished job frees its browser slot', async t => {
  const done = { ...createStubSite(url), id: 'quick', async run() { return { ok: true }; } };
  const worker = createWorker({ sites: { quick: done } });
  t.after(() => worker.close());
  for (let i = 0; i < 6; i++) {
    const { id } = await worker.start({ site: 'quick', input: { name: 'x' } });
    await until(worker, id, s => s.status === 'done');
  }
});

test('/jobs HTTP surface starts, answers and deletes a job', async t => {
  const worker = createWorker({ sites: { stub: createStubSite(url) } });
  const server = createHttpServer(worker);
  await new Promise(r => server.listen(0, '127.0.0.1', r));
  t.after(async () => { server.close(); await worker.close(); });
  const base = `http://127.0.0.1:${server.address().port}`;
  const send = (path, method, body) => fetch(`${base}${path}`, { method, headers: { 'content-type': 'application/json' }, body: body && JSON.stringify(body) });
  assert.equal((await send('/jobs', 'POST', { site: 'nope' })).status, 404);
  const created = await send('/jobs', 'POST', { site: 'stub', input: { name: 'Nimal' } });
  assert.equal(created.status, 202);
  const { id } = await created.json();
  await until(worker, id, s => s.pending?.kind === 'otp');
  assert.equal((await send(`/jobs/${id}/step`, 'POST', { type: 'otp', text: '1' })).status, 200);
  await until(worker, id, s => s.pending?.kind === 'captcha_image');
  const image = await (await send(`/jobs/${id}/step/image`, 'GET')).json();
  assert.ok(image.viewportId && image.image);
  assert.equal((await send(`/jobs/${id}/step`, 'POST', { type: 'text', text: '' })).status, 400);
  assert.equal((await send(`/jobs/${id}`, 'DELETE')).status, 200);
  assert.equal((await send(`/jobs/${id}`, 'GET')).status, 404);
});
