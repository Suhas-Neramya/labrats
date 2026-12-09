import { createServer } from 'node:http';
import { createWorker } from './worker.js';
import { lookupsApi } from './lookups.js';
import sites from './sites/index.js';

// Loopback unless the container sets HOST (the Cloud Run worker listens on all interfaces behind IAM).
const HOST = process.env.HOST || '127.0.0.1';
const PORT = Number(process.env.PORT || 8081);
const MAX_BODY = 16 * 1024;
const ID = /^[A-Za-z0-9_-]{40,64}$/;

const json = (res, status, body) => {
  res.writeHead(status, { 'content-type': 'application/json; charset=utf-8', 'cache-control': 'no-store' });
  res.end(JSON.stringify(body));
};
const err = (res, status, message) => json(res, status, { error: message });

export function createHttpServer(worker = createWorker({ sites })) {
  const lookups = lookupsApi(worker);
  const server = createServer(async (req, res) => {
    let hostname;
    try { hostname = new URL(`http://${req.headers.host}`).hostname; } catch { return err(res, 400, 'Invalid host'); }
    if (!['127.0.0.1', 'localhost'].includes(hostname)) return err(res, 403, 'Loopback host required');
    if (req.headers.origin && req.headers.origin !== `http://${req.headers.host}`) return err(res, 403, 'Cross-origin request denied');
    if (req.method === 'POST' && req.headers['content-type']?.split(';')[0] !== 'application/json') return err(res, 415, 'Use application/json');
    const parts = new URL(req.url, 'http://127.0.0.1').pathname.split('/').filter(Boolean);
    const [root, id, ...rest] = parts;
    const api = root === 'jobs' ? { start: b => worker.start(b), get: worker.get, image: worker.image, answer: worker.answer, remove: worker.remove, sub: ['step/image', 'step'] }
      : root === 'lookups' ? { start: lookups.start, get: lookups.get, image: lookups.verification, answer: lookups.input, remove: lookups.remove, sub: ['verification', 'input'] }
        : null;
    if (!api) return err(res, 404, 'Not found');
    const sub = rest.join('/');
    try {
      if (req.method === 'POST' && parts.length === 1) return json(res, 202, await api.start(await readJson(req)));
      if (id !== undefined) {
        if (!ID.test(id)) return err(res, 404, 'Job not found or expired');
        if (req.method === 'GET' && !sub) return json(res, 200, await api.get(id));
        if (req.method === 'GET' && sub === api.sub[0]) return json(res, 200, await api.image(id));
        if (req.method === 'POST' && sub === api.sub[1]) return json(res, 200, await api.answer(id, await readJson(req)));
        if (req.method === 'DELETE' && !sub) {
          await api.remove(id);
          return json(res, 200, { id, status: 'failed', message: 'Closed.' });
        }
      }
      return err(res, 405, 'Method not allowed');
    } catch (e) {
      return err(res, e.status || 502, e.status ? e.message : 'Browser worker error');
    }
  });
  server.headersTimeout = 15_000;
  server.requestTimeout = 30_000;
  server.timeout = 60_000;
  return server;
}

async function readJson(req) {
  const chunks = [];
  let size = 0;
  for await (const chunk of req) {
    size += chunk.length;
    if (size > MAX_BODY) throw Object.assign(new Error('Request body exceeds 16 KB'), { status: 413 });
    chunks.push(chunk);
  }
  try { return JSON.parse(Buffer.concat(chunks).toString('utf8')); }
  catch { throw Object.assign(new Error('Request body must be valid JSON'), { status: 400 }); }
}

if (process.argv[1] && new URL(import.meta.url).pathname === process.argv[1]) {
  const worker = createWorker({ sites });
  const server = createHttpServer(worker);
  server.listen(PORT, HOST, () => console.log(`Browser worker listening on http://${HOST}:${PORT}`));
  const stop = async () => { server.close(); await worker.close(); process.exit(0); };
  process.on('SIGINT', stop);
  process.on('SIGTERM', stop);
}
