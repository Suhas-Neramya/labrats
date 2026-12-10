import { api } from './client.ts';

export function revealSensitiveValue(handle: string, signal?: AbortSignal) {
  return api<{ kind: string; value: string }>('/api/sensitive-values/reveal', {
    method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ handle }), signal,
  });
}

const BATCH = 50;

/** The caller's own values for placeholders in one chat. Handles that are unknown, expired or not theirs are missing from the result. */
export async function resolveSensitiveValues(chatId: string, handles: string[], signal?: AbortSignal): Promise<Record<string, string>> {
  const out: Record<string, string> = {};
  for (let i = 0; i < handles.length; i += BATCH) {
    const { values } = await api<{ values: Record<string, { kind: string; value: string }> }>('/api/sensitive-values/resolve', {
      method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ chatId, handles: handles.slice(i, i + BATCH) }), signal,
    });
    for (const [handle, item] of Object.entries(values ?? {})) if (typeof item?.value === 'string') out[handle] = item.value;
  }
  return out;
}
