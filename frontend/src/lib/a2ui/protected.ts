// Protected fields (Contract 4): the typed value is posted straight to the
// backend, which keeps it (vault for secrets, placeholder store for sensitive
// values) and returns a handle. Only the handle is ever written to the A2UI
// data model, so the value cannot reach chat history, saved surfaces or the
// model. This file never reads the value into anything but the request body.
import { api, APIError } from '../api/client.ts';
import type { A2UISurface } from './parser.ts';

const TOOL = /^[a-z][a-z0-9_]{0,63}$/;
const FIELD = /^[A-Za-z][A-Za-z0-9_]{0,40}$/;

export async function postProtected(tool: string, field: string, value: string, signal?: AbortSignal): Promise<string> {
  if (!TOOL.test(tool) || !FIELD.test(field)) throw new Error('Unknown protected field.');
  const out = await api<{ handle?: unknown }>(`/api/protected/${tool}/${field}`, {
    method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ value }), signal,
  });
  if (typeof out.handle !== 'string' || !out.handle) throw new Error('No handle returned.');
  return out.handle;
}

export type CommitResult = { ok: true } | { ok: false; error: string };

/**
 * Stores `value` and writes only the returned handle (or '' when there is none)
 * to the data model through `setModel`. `post` is injectable for tests.
 */
export async function commitProtected(
  args: { tool: string; path: string; value: string; setModel: (path: string, handle: string) => void; post?: typeof postProtected; signal?: AbortSignal },
): Promise<CommitResult> {
  const { tool, path, value, setModel, post = postProtected, signal } = args;
  setModel(path, '');
  if (value === '') return { ok: true };
  try {
    const handle = await post(tool, path.slice(1), value, signal);
    setModel(path, handle);
    return { ok: true };
  } catch (error) {
    return { ok: false, error: error instanceof Error ? error.message : 'The value could not be stored.' };
  }
}

/**
 * One writer per open form: it orders stores per field, so a slow store of an
 * older value can never put its handle in the model after the user changed the
 * field, and it lets submit wait for stores still running.
 */
export function createProtectedWriter(tool: string, setModel: (path: string, handle: string) => void, post: typeof postProtected = postProtected) {
  const latest = new Map<string, number>();
  const running = new Set<Promise<unknown>>();
  let count = 0;
  return {
    commit(path: string, value: string): Promise<CommitResult> {
      const mine = ++count;
      latest.set(path, mine);
      const run = commitProtected({ tool, path, value, post, setModel: (at, handle) => { if (latest.get(path) === mine) setModel(at, handle); } });
      running.add(run);
      void run.finally(() => running.delete(run));
      return run;
    },
    settled: () => Promise.all([...running]),
  };
}

/** The form route answers 410 when a submitted handle is unknown, expired or not for this field. */
export const isProtectedGone = (error: unknown) => error instanceof APIError && error.status === 410;

/** Data model paths of the surface's protected fields. */
export const protectedPaths = (surface: A2UISurface): string[] =>
  [...surface.components.values()].filter(item => item.component === 'TextField' && item.variant === 'obscured').map(item => item.value!['@path']);

/** Sensitive protected fields (NIC, phone) carry the id prefix `sf` (backend SensitiveIDPrefix); secrets keep `f` and stay masked. */
export const isSensitiveField = (component: { id: string; variant?: string }): boolean => component.variant === 'obscured' && component.id.startsWith('sf');

/** How a protected field renders: sensitive values (NIC, phone) in a visible text box, secrets (passwords) masked. Both show the secure-field lock. */
export const protectedInputType = (visible: boolean): 'text' | 'password' => visible ? 'text' : 'password';
