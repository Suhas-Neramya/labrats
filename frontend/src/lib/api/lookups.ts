import { api } from './client.ts';
import type { Exam, Lookup, LookupInput, VerificationImage } from './types.ts';

export function startLookup(exam: Exam['id'], year: string, indexNumber: string, signal?: AbortSignal) {
  return api<Lookup>('/api/lookups', {
    method: 'POST', headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ exam, year, indexNumber }), signal,
  });
}

export function getLookup(id: string, signal?: AbortSignal) {
  return api<Lookup>(`/api/lookups/${encodeURIComponent(id)}`, { signal });
}

export function getVerification(id: string, signal?: AbortSignal) {
  return api<VerificationImage>(`/api/lookups/${encodeURIComponent(id)}/verification`, { signal });
}

export function sendLookupInput(id: string, input: LookupInput, signal?: AbortSignal) {
  return api<Lookup>(`/api/lookups/${encodeURIComponent(id)}/input`, {
    method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(input), signal,
  });
}

export function deleteLookup(id: string, signal?: AbortSignal) {
  return api<void>(`/api/lookups/${encodeURIComponent(id)}`, { method: 'DELETE', signal });
}

export function completeCaptcha(id: string, token: string, signal?: AbortSignal) {
  return api<Lookup>(`/api/lookups/${encodeURIComponent(id)}/captcha`, {
    method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ token }), signal,
  });
}
