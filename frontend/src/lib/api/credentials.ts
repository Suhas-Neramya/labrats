import { api } from './client.ts';
import type { Credential } from './types.ts';

export function listCredentials() { return api<Credential[]>('/api/credentials'); }
export function createCredential(input: { serviceId: string; label: string; username: string; password: string }) {
  return api<Credential>('/api/credentials', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(input) });
}
export function deleteCredential(id: string) { return api<void>(`/api/credentials/${encodeURIComponent(id)}`, { method: 'DELETE' }); }
