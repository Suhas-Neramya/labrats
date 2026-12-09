import { api } from './client.ts';

export function revealSensitiveValue(handle: string, signal?: AbortSignal) {
  return api<{ kind: string; value: string }>('/api/sensitive-values/reveal', {
    method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ handle }), signal,
  });
}
