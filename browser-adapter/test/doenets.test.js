import test from 'node:test';
import assert from 'node:assert/strict';
import { createServer as createFixtureServer } from 'node:http';
import { createHttpServer } from '../server.js';
import { createWorker, mapScreenshotPoint } from '../worker.js';
import { createDoenets, parseResult, parseOfficialResponse } from '../sites/doenets.js';

const fixture = createFixtureServer((req, res) => {
  res.writeHead(200, { 'content-type': 'text/html' });
  res.end(`<!doctype html><html><body>
    <select><option value="default">Exam</option><option value="al">A/L</option><option value="ol">O/L</option><option value="sc">Scholarship</option></select>
    <select disabled><option value="default">Year</option></select>
    <select disabled><option value="index">Index</option></select>
    <input name="examIndexNo" placeholder="Enter Your AL index"><textarea name="h-captcha-response"></textarea>
    <iframe title="Widget containing checkbox for hCaptcha security challenge" srcdoc="<button id='verify' style='width:280px;height:68px' onclick=\&quot;parent.document.querySelector('textarea').value='human-token'\&quot;>Local fixture CAPTCHA interaction</button>"></iframe>
    <button class="search-submit-btn" onclick="location.search ? document.body.insertAdjacentHTML('beforeend','<p>No result found</p>') : document.body.insertAdjacentHTML('beforeend', '<section id=\&quot;official-result\&quot;><button class=\&quot;result-close\&quot;>Close</button><table><tr><td>Mathematics</td><td>A</td></tr><tr><td>Science</td><td>B</td></tr></table><p>Name: Sample Candidate</p></section>')">Submit</button>
    <script>document.querySelectorAll('select')[0].addEventListener('change',()=>{let y=document.querySelectorAll('select')[1];y.disabled=false;y.innerHTML='<option value=\"2024\">2024</option><option value=\"2025\">2025</option>';});</script>
  </body></html>`);
});

const doenetsWorker = targetUrl => createWorker({ sites: { doenets: createDoenets({ targetUrl, detailsApiUrl: null }) } });
const lookup = { site: 'doenets', input: { exam: 'al', year: '2025', indexNumber: '1234567' } };

async function waitForState(manager, id, accept) {
  const deadline = Date.now() + 12_000;
  while (Date.now() < deadline) {
    const state = await manager.get(id);
    if (accept(state.status)) return state;
    await new Promise(resolve => setTimeout(resolve, 20));
  }
  throw new Error('Fixture workflow timed out');
}

let fixtureUrl;
test.before(async () => {
  await new Promise(resolve => fixture.listen(0, '127.0.0.1', resolve));
  fixtureUrl = `http://127.0.0.1:${fixture.address().port}/`;
});
test.after(async () => new Promise(resolve => fixture.close(resolve)));

test('maps CAPTCHA image coordinates to the same browser rectangle', () => {
  assert.deepEqual(mapScreenshotPoint({ x: 20, y: 30, width: 300, height: 80 }, 300, 80, 150, 40), { x: 170, y: 70 });
  assert.throws(() => mapScreenshotPoint({ x: 20, y: 30, width: 300, height: 80 }, 300, 80, 300, 20), /outside/);
});

test('parses only visible result fields and does not invent grades', () => {
  const parsed = parseResult('G.C.E. (A/L)\n2024\nName: A Candidate', 'al', '2024');
  assert.equal(parsed.candidateName, 'A Candidate');
  assert.deepEqual(parsed.subjects, []);
  assert.equal(parseResult('Invalid index number', 'ol', '2023'), null);
});

test('prepares form, captures CAPTCHA viewport, forwards human click, and extracts official fixture result', async t => {
  const manager = doenetsWorker(fixtureUrl);
  t.after(() => manager.close());
  const initial = await manager.start(lookup);
  assert.equal(initial.status, 'running');
  await waitForState(manager, initial.id, status => status !== 'running');
  const image = await manager.image(initial.id);
  assert.ok(Buffer.from(image.image, 'base64').length > 100);
  assert.ok(image.width >= 280 && image.height >= 68);
  await assert.rejects(manager.answer(initial.id, { type: 'key', key: 'Control+W' }), /not an allowed single key/);
  await assert.rejects(manager.answer(initial.id, { type: 'click', x: 140, y: 34, viewportId: 'stale' }), /view changed/);
  await manager.answer(initial.id, { type: 'click', x: 140, y: 34, viewportId: image.viewportId });
  const click = await waitForState(manager, initial.id, status => status === 'done' || status === 'failed');
  assert.equal(click.status, 'done');
  const result = click;
  assert.equal(result.result.year, '2025');
  assert.deepEqual(result.result.subjects, [{ subject: 'Mathematics', grade: 'A' }, { subject: 'Science', grade: 'B' }]);
  assert.equal(result.result.candidateName, 'Sample Candidate');
});

test('does not report a generic official page as a result', async t => {
  const manager = doenetsWorker(`${fixtureUrl}?empty`);
  t.after(() => manager.close());
  const initial = await manager.start(lookup);
  await waitForState(manager, initial.id, status => status === 'needs_input');
  const image = await manager.image(initial.id);
  await manager.answer(initial.id, { type: 'click', x: 140, y: 34, viewportId: image.viewportId });
  const status = await waitForState(manager, initial.id, status => status === 'done' || status === 'failed');
  assert.equal(status.status, 'failed');
  assert.equal(status.result, undefined);
});

test('limits simultaneous browser contexts to four', async t => {
  const manager = doenetsWorker(fixtureUrl);
  t.after(() => manager.close());
  const attempts = await Promise.allSettled(Array.from({ length: 5 }, (_, i) => manager.start({ site: 'doenets', input: { exam: 'al', year: '2025', indexNumber: `123456${i}` } })));
  assert.equal(attempts.filter(r => r.status === 'fulfilled').length, 4);
  const rejected = attempts.find(r => r.status === 'rejected');
  assert.equal(rejected.reason.status, 429);
  assert.equal(manager.size, 4);
});

test('says which years the official site offers when the year is missing, in words safe to show', async t => {
  const manager = doenetsWorker(fixtureUrl);
  t.after(() => manager.close());
  const { id } = await manager.start({ site: 'doenets', input: { exam: 'al', year: '2019', indexNumber: '1234567' } });
  const state = await waitForState(manager, id, s => s === 'failed');
  assert.match(state.message, /offers 2024, 2025 for this exam, not 2019/);
});

test('HTTP surface rejects invalid requests and unknown capability ids', async t => {
  const manager = doenetsWorker(fixtureUrl);
  const server = createHttpServer(manager);
  await new Promise(resolve => server.listen(0, '127.0.0.1', resolve));
  t.after(async () => { server.close(); await manager.close(); });
  const base = `http://127.0.0.1:${server.address().port}`;
  let response = await fetch(`${base}/lookups`, { method: 'POST', headers: { 'content-type': 'application/json' }, body: JSON.stringify({ exam: 'fake', year: '2025', indexNumber: '1234567' }) });
  assert.equal(response.status, 400);
  assert.match((await response.json()).error, /exam must/);
  response = await fetch(`${base}/lookups/not-a-capability`);
  assert.equal(response.status, 404);
});


test('official response must match candidate and year, and preserves numeric scores', () => {
  const data = { year: '2025', indexNo: '1234567', name: 'Fixture Candidate', subjectResults: [{ subjectName: 'Physics', subjectResult: 'A' }, { subjectName: 'Common General Test', subjectResult: '057' }] };
  assert.deepEqual(parseOfficialResponse(data, 'al', '2025', '1234567').subjects, [{ subject: 'Physics', grade: 'A' }, { subject: 'Common General Test', grade: '057' }]);
  assert.throws(() => parseOfficialResponse(data, 'al', '2024', '1234567'), /does not match/);
  assert.throws(() => parseOfficialResponse(data, 'al', '2025', '7654321'), /does not match/);
  assert.throws(() => parseOfficialResponse({ ...data, subjectResults: [] }, 'al', '2025', '1234567'), /recognized result/);
});

test('the /lookups wire the Go backend uses still works on the worker', async t => {
  const worker = doenetsWorker(fixtureUrl);
  const server = createHttpServer(worker);
  await new Promise(resolve => server.listen(0, '127.0.0.1', resolve));
  t.after(async () => { server.close(); await worker.close(); });
  const base = `http://127.0.0.1:${server.address().port}`;
  const call = async (path, body) => (await fetch(`${base}${path}`, { method: body ? 'POST' : 'GET', headers: { 'content-type': 'application/json' }, body: body && JSON.stringify(body) })).json();
  const started = await call('/lookups', lookup.input);
  assert.equal(started.status, 'loading');
  let state;
  for (let i = 0; i < 300 && state?.status !== 'awaiting_verification'; i++) { await new Promise(r => setTimeout(r, 20)); state = await call(`/lookups/${started.id}`); }
  assert.equal(state.status, 'awaiting_verification');
  const image = await call(`/lookups/${started.id}/verification`);
  assert.ok(image.viewportId && image.width >= 280);
  state = await call(`/lookups/${started.id}/input`, { type: 'click', x: 140, y: 34, viewportId: image.viewportId });
  for (let i = 0; i < 300 && state.status !== 'complete'; i++) { await new Promise(r => setTimeout(r, 20)); state = await call(`/lookups/${started.id}`); }
  assert.equal(state.status, 'complete');
  assert.equal(state.result.subjects.length, 2);
});
