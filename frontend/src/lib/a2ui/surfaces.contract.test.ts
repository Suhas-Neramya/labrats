import assert from 'node:assert/strict';
import { readdirSync, readFileSync } from 'node:fs';
import test, { after, before } from 'node:test';
import { fileURLToPath } from 'node:url';
import { toLookup } from '../api/jobs.ts';
import type { Job } from '../api/jobs.ts';
import { isChatProfile, isUpdateBatch, parseA2UI } from './parser.ts';
import type { A2UIMessage } from './parser.ts';
import { foldUpdates } from './updates.ts';

// Contract between the Go backend and the UI. The backend tests write every
// surface and job it can emit into fixtures/surfaces (and fixtures/generated for
// tool forms): `UPDATE_FIXTURES=1 go test ./internal/...` in backend/. Each
// fixture must pass the policy layer for the consumer that receives it and the
// real components must draw visible content. A rejection or an empty render is a bug.

const root = new URL('../../../', import.meta.url);
const read = (dir: string, name: string) => JSON.parse(readFileSync(new URL(`src/lib/a2ui/fixtures/${dir}/${name}`, root), 'utf8'));
const list = (dir: string, prefix: string) => readdirSync(new URL(`src/lib/a2ui/fixtures/${dir}/`, root)).filter(name => name.startsWith(prefix) && name.endsWith('.json')).sort();

/** Fixtures whose consumer is known to drop them. Each entry names the fix that removes it; an entry that now passes fails the test. */
const knownGaps = new Map<string, string>([['chat_a2ui_sensitive_value.json', 'show_sensitive_value card: fix/show-sensitive-value']]);

type Component = (anchor: unknown, props: { props: Record<string, unknown> }) => unknown;
let server: { ssrLoadModule(id: string): Promise<any>; close(): Promise<void> };
let render: (component: Component, options: { props: Record<string, unknown> }) => { body: string };
let Tree: Component, LookupCard: Component;

before(async () => {
  const vite = await import('vite');
  server = await vite.createServer({ root: fileURLToPath(root), configFile: fileURLToPath(new URL('vite.config.ts', root)), logLevel: 'error', appType: 'custom', server: { middlewareMode: true, hmr: false, watch: null } });
  // Rendering uses the same Svelte instance as the components, so it comes through the server too.
  ({ render } = await server.ssrLoadModule('svelte/server'));
  Tree = (await server.ssrLoadModule('/src/components/a2ui/A2UITree.svelte')).default;
  LookupCard = (await server.ssrLoadModule('/src/components/organisms/LookupCard.svelte')).default;
});
after(async () => { await server?.close(); });

const entities: Record<string, string> = { '&amp;': '&', '&lt;': '<', '&gt;': '>', '&quot;': '"', '&#39;': "'", '&#x27;': "'" };
const visibleText = (html: string) => html.replace(/<!--.*?-->/g, '').replace(/<[^>]+>/g, ' ').replace(/&(?:amp|lt|gt|quot|#39|#x27);/g, entity => entities[entity]).replace(/\s+/g, ' ').trim();
const literalTexts = (messages: A2UIMessage[]) => (messages[0] as any).createSurface.components
  .filter((item: any) => item.component === 'Text' && typeof item.text === 'string').map((item: any) => String(item.text).replace(/^### /, '').replace(/\s+/g, ' ').trim());

/** The surface is drawn by the tree renderer with its own initial data and shows every literal text it carries. */
function assertDrawn(name: string, messages: A2UIMessage[]) {
  const surface = parseA2UI(messages);
  assert.ok(surface, `${name}: the policy layer rejected it`);
  const html = render(Tree, { props: { surface, values: { ...surface.model }, onchange() {} } }).body;
  const text = visibleText(html);
  assert.ok(text.length > 0, `${name}: the renderer drew nothing`);
  for (const literal of literalTexts(messages)) assert.ok(text.includes(literal), `${name}: "${literal}" is not visible`);
  return surface;
}

// A chat reply, the exam routes and the service browser: surfaces the chat host shows as the open form.
for (const name of list('surfaces', 'chat_')) {
  test(`chat reply ${name} is accepted and drawn`, t => {
    const messages = read('surfaces', name) as A2UIMessage[];
    const reason = knownGaps.get(name);
    const profile = parseA2UI(messages)?.profile;
    if (reason) { assert.ok(!isChatProfile(profile), `${name} now passes; remove it from knownGaps`); t.skip(reason); return; }
    assert.ok(isChatProfile(profile), `${name}: the chat host does not show a "${profile}" surface`);
    assertDrawn(name, messages);
  });
}

for (const name of list('surfaces', 'chat-update_')) {
  test(`update batch ${name} applies to its surface`, () => {
    const { base, updates } = read('surfaces', name) as { base: A2UIMessage[]; updates: A2UIMessage[] };
    assert.ok(parseA2UI(base), `${name}: the base surface was rejected`);
    assert.ok(isUpdateBatch(updates), `${name}: not recognised as an update batch`);
    const outcome = foldUpdates(base, updates);
    assert.ok(outcome, `${name}: the policy layer rejected the update`);
    if (outcome.kind === 'updated') assertDrawn(name, outcome.snapshot);
  });
}

for (const name of list('generated', '')) {
  test(`generated form ${name} is drawn`, () => {
    const surface = assertDrawn(name, read('generated', name));
    assert.equal(surface.profile, 'form');
  });
}

// A job as the jobs API returns it, shown by the lookup card.
const cardText = (job: Job) => {
  const item = toLookup(job);
  const lookup = { verification: null, busy: false, interact() {}, submitCaptcha: async () => null };
  return visibleText(render(LookupCard, { props: { lookup, item, ondismiss() {} } }).body);
};

for (const name of list('surfaces', 'job_')) {
  test(`job ${name} shows visible content in the lookup card`, () => {
    const job = read('surfaces', name) as Job;
    const card = cardText(job);
    assert.ok(card.length > 0, `${name}: the card is empty`);
    // The step the person must do (or the status) is readable, whichever kind it is.
    // A captcha shows the challenge itself; every other step shows what it asks of the person.
    if (job.pending && !job.pending.kind.startsWith('captcha')) assert.ok(card.includes(job.pending.prompt.en.replace(/\s+/g, ' ')), `${name}: the ${job.pending.kind} step shows no prompt`);
    if (job.pending?.kind === 'captcha_click') assert.ok(job.pending.widget, `${name}: a captcha_click step needs its widget`);
    if (!job.pending) assert.ok(card.includes(job.progress.at(-1)!.en), `${name}: the status message is not visible`);
    if (job.status === 'needs_input' && job.pending && !['captcha_image', 'captcha_click', 'otp', 'confirm'].includes(job.pending.kind)) {
      assert.ok(!card.includes('Loading the verification challenge'), `${name}: a ${job.pending.kind} step is shown as a captcha`);
    }
    if (job.surface) {
      const surface = assertDrawn(name, job.surface);
      assert.ok(!card.includes('could not be displayed'), `${name}: the card reports the surface as undisplayable (${surface.profile})`);
    }
  });
}

// A kind the UI does not know, or a captcha without a widget, still shows what the job asks.
for (const [label, pending] of [['an unknown kind', { kind: 'selfie', prompt: { en: 'Hold your ID next to your face.' } }], ['a click captcha without a widget', { kind: 'captcha_click', prompt: { en: 'Complete the check.' } }]] as const) {
  test(`a job waiting on ${label} shows its prompt`, () => {
    const job = { ...(read('surfaces', 'job_step_upload.json') as Job), pending: { ...pending, expiresAt: '2026-01-02T03:04:05Z' } };
    const card = cardText(job);
    assert.ok(card.includes(pending.prompt.en), `the card does not show "${pending.prompt.en}"`);
    assert.ok(!card.includes('Loading the verification challenge'));
  });
}
