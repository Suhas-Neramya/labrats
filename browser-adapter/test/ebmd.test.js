import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { createServer } from 'node:http';
import { createWorker } from '../worker.js';
import { createEbmd, parse, readBack } from '../sites/ebmd.js';

// A local mimic of the portal's labels, not recorded from the live site.
const html = readFileSync(new URL('./fixtures/ebmd/portal.html', import.meta.url));
const counts = { pinSent: 0, confirmed: 0 };
const fixture = createServer((req, res) => {
  if (req.method === 'POST') {
    if (req.url === '/pin-sent') counts.pinSent++;
    if (req.url === '/confirmed') counts.confirmed++;
    res.writeHead(204); return res.end();
  }
  res.writeHead(200, { 'content-type': 'text/html' });
  res.end(req.url.startsWith('/drift') ? '<body><p>New design</p></body>' : html);
});
let url;
test.before(async () => {
  await new Promise(resolve => fixture.listen(0, '127.0.0.1', resolve));
  url = `http://127.0.0.1:${fixture.address().port}/`;
});
test.after(() => new Promise(resolve => fixture.close(resolve)));
test.beforeEach(() => { counts.pinSent = 0; counts.confirmed = 0; });

const input = {
  requester_name: 'Test Person', phone_number: '0771234567', nic: '199012345678',
  certificate_type: 'Birth', registered_district: 'Fixture District A', registered_ds: 'Fixture DS',
  event_date: '1990-05-01', person_name: 'Child Name', gender: 'Female',
  delivery_type: 'Collect', collection_district: 'Fixture District A', collection_ds: 'Fixture DS',
};
const worker = (target = url) => createWorker({ sites: { ebmd: createEbmd({ targetUrl: target }) } });

async function until(w, id, accept) {
  for (const deadline = Date.now() + 12_000; Date.now() < deadline; await new Promise(r => setTimeout(r, 20))) {
    const state = await w.get(id);
    if (accept(state)) return state;
  }
  throw new Error('fixture flow timed out');
}

test('parse rejects unknown, malformed and missing fields without echoing values', () => {
  assert.throws(() => parse({ ...input, passport: 'X' }), /passport is not accepted/);
  assert.throws(() => parse({ ...input, nic: '123' }), err => /nic is not accepted/.test(err.message) && !err.message.includes('123'));
  const { event_date, ...rest } = input;
  assert.throws(() => parse(rest), /event_date is required/);
  assert.deepEqual(parse(input), input);
});

test('the read-back holds no names and only the last four characters of the NIC and phone', () => {
  const text = readBack(input);
  assert.match(text, /NIC: XXXXXXXX5678/);
  assert.match(text, /Phone: XXXXXX4567/);
  assert.ok(!text.includes('Test Person') && !text.includes('Child Name') && !text.includes('199012345678'));
});

test('sends the PIN once, accepts a retry after a wrong PIN, and submits only after the person confirms', async t => {
  const w = worker();
  t.after(() => w.close());
  const { id } = await w.start({ site: 'ebmd', input });
  let state = await until(w, id, s => s.status === 'needs_input');
  assert.equal(state.pending.kind, 'otp');
  assert.match(state.pending.prompt, /XXXXXX4567/);
  assert.equal(counts.pinSent, 1);

  await w.answer(id, { type: 'otp', text: '000000' });
  state = await until(w, id, s => s.status === 'needs_input' && /not accepted/.test(s.message));
  assert.equal(state.pending.kind, 'otp');
  await w.answer(id, { type: 'otp', text: '123456' });

  state = await until(w, id, s => s.pending?.kind === 'confirm');
  assert.match(state.pending.prompt, /Certificate: Birth/);
  assert.equal(counts.confirmed, 0, 'the portal Confirm button must wait for the person');
  assert.equal(counts.pinSent, 1, 'no second PIN is requested');

  await w.answer(id, { type: 'confirm', confirm: true });
  state = await until(w, id, s => s.status === 'done');
  assert.deepEqual(state.result, { requestId: 'FIX-0001' });
  assert.equal(counts.confirmed, 1);
});

test('declining the confirmation submits nothing', async t => {
  const w = worker();
  t.after(() => w.close());
  const { id } = await w.start({ site: 'ebmd', input });
  await until(w, id, s => s.pending?.kind === 'otp');
  await w.answer(id, { type: 'otp', text: '123456' });
  await until(w, id, s => s.pending?.kind === 'confirm');
  await w.answer(id, { type: 'confirm', confirm: false });
  const state = await until(w, id, s => s.status === 'failed');
  assert.match(state.message, /Nothing was submitted/);
  assert.equal(counts.confirmed, 0);
});

test('three wrong PINs end the job without submitting', async t => {
  const w = worker();
  t.after(() => w.close());
  const { id } = await w.start({ site: 'ebmd', input });
  for (let i = 0; i < 3; i++) {
    await until(w, id, s => s.pending?.kind === 'otp' && (i === 0 || new RegExp(`${i} of 3`).test(s.message)));
    await w.answer(id, { type: 'otp', text: '000000' });
  }
  const state = await until(w, id, s => s.status === 'failed');
  assert.match(state.message, /rejected three times/);
  assert.equal(counts.confirmed, 0);
});

test('a changed portal fails with an actionable message and no values', async t => {
  const w = worker(`${url}drift`);
  t.after(() => w.close());
  const { id } = await w.start({ site: 'ebmd', input });
  const state = await until(w, id, s => s.status === 'failed');
  assert.match(state.message, /no longer matches/);
  assert.match(state.message, /official portal/);
  assert.ok(!JSON.stringify(state).includes(input.nic) && !JSON.stringify(state).includes(input.phone_number));
});

test('the worker refuses a start whose input the script rejects', async t => {
  const w = worker();
  t.after(() => w.close());
  await assert.rejects(w.start({ site: 'ebmd', input: { ...input, nic: 'bad' } }), err => err.status === 400);
});
