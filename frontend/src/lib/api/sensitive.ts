import { api } from './client.ts';

/** Fetches a masked value for its owner. The value goes to the display only, never into chat or the model. */
export function revealSensitiveValue(handle: string, signal?: AbortSignal) {
  return api<{ kind: string; value: string }>('/api/sensitive-values/reveal', {
    method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ handle }), signal,
  });
}
