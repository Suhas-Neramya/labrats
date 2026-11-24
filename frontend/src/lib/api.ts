export type Message = { role: 'user' | 'assistant'; content: string };
export type Exam = { id: 'al' | 'ol' | 'scholarship'; name: string };
export type Guide = { status: string; exam: string; url: string; steps: string[]; notice: string };
export type LookupStatus = 'loading' | 'awaiting_verification' | 'complete' | 'failed';
export type LookupResult = { exam: string; year: string; subjects: { subject: string; grade: string }[]; candidateName?: string; details?: string };
export type Lookup = { id: string; status: LookupStatus; message: string; result?: LookupResult; verification?: { type: 'hcaptcha'; siteKey: string } };
export type VerificationImage = { image: string; width: number; height: number; viewportId: string };
export type LookupInput = { type: 'click'; x: number; y: number; viewportId: string } | { type: 'key'; key: string } | { type: 'text'; text: string };

export class APIError extends Error {
  status: number;
  constructor(message: string, status: number) { super(message); this.status = status; }
}

export async function api<T>(path: string, options: RequestInit = {}): Promise<T> {
  const signal = options.signal ? AbortSignal.any([options.signal, AbortSignal.timeout(50_000)]) : AbortSignal.timeout(50_000);
  const response = await fetch(path, { ...options, signal });
  const data = response.status === 204 ? undefined : await response.json();
  if (!response.ok) throw new APIError(data.error || 'The service is unavailable. Please try again.', response.status);
  return data;
}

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

export function scalePoint(clientX: number, clientY: number, rect: Pick<DOMRect, 'left' | 'top' | 'width' | 'height'>, image: Pick<VerificationImage, 'width' | 'height'>) {
  return {
    x: Math.max(0, Math.min(image.width - 1, Math.round((clientX - rect.left) * image.width / rect.width))),
    y: Math.max(0, Math.min(image.height - 1, Math.round((clientY - rect.top) * image.height / rect.height))),
  };
}
