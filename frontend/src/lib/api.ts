import type { A2UIMessage } from './a2ui.ts';

export type Message = { role: 'user' | 'assistant'; content: string };
export type Exam = { id: 'al' | 'ol' | 'scholarship'; name: string };
export type ExamOptions = { source: string; fetchedAt: string; exams: (Exam & { years: { label: string; value: string }[] })[] };
export type Guide = { status: string; exam: string; url: string; steps: string[]; notice: string };
export type LookupStatus = 'loading' | 'awaiting_verification' | 'complete' | 'failed';
export type LookupResult = { exam: string; year: string; subjects: { subject: string; grade: string }[]; candidateName?: string; details?: string };
export type Lookup = { id: string; status: LookupStatus; message: string; result?: LookupResult; a2ui?: A2UIMessage[]; verification?: { type: 'hcaptcha'; siteKey: string } };
export type VerificationImage = { image: string; width: number; height: number; viewportId: string };
export type LookupInput = { type: 'click'; x: number; y: number; viewportId: string } | { type: 'key'; key: string } | { type: 'text'; text: string };
export type Document = { id: string; name: string; mime: string; size: number; text?: string; createdAt: number };
export type Service = { id: string; name: string; connected: boolean; description?: string };
export type Credential = { id: string; serviceId: string; label: string; createdAt: number };
export type DoenetsSection = { id: string; name: string; description: string; mode: 'read' | 'lookup' | 'external' };
export type DoenetsContent = {
  section: string;
  source: string;
  fetchedAt: string;
  items: { title: string; summary?: string; url?: string; publishedAt?: string }[];
  notice?: string;
};
export type DoenetsLanguage = 'en' | 'si' | 'ta';

export class APIError extends Error {
  status: number;
  constructor(message: string, status: number) { super(message); this.status = status; }
}

let sessionReady: Promise<unknown> | undefined;

export async function api<T>(path: string, options: RequestInit = {}): Promise<T> {
  if (path !== '/api/health') {
    sessionReady ??= api('/api/health').catch(error => { sessionReady = undefined; throw error; });
    await sessionReady;
  }
  const signal = options.signal ? AbortSignal.any([options.signal, AbortSignal.timeout(50_000)]) : AbortSignal.timeout(50_000);
  console.info(`api ${options.method ?? 'GET'} ${path}`);
  try {
    const response = await fetch(path, { ...options, signal });
    const data = response.status === 204 ? undefined : await response.json();
    if (!response.ok) throw new APIError(data.error || 'The service is unavailable. Please try again.', response.status);
    return data;
  } catch (error) {
    console.error(`api ${options.method ?? 'GET'} ${path} failed`, error);
    throw error;
  }
}

export function listDoenetsSections(signal?: AbortSignal) {
  return api<DoenetsSection[]>('/api/doenets/sections', { signal });
}

export function readDoenetsContent(section: string, query = '', language: string = 'en', limit = 20, signal?: AbortSignal) {
  if (!/^[a-z0-9][a-z0-9_-]{0,63}$/i.test(section)) throw new Error('Provide a valid section id.');
  if (typeof query !== 'string' || query.length > 200) throw new Error('Query must be 200 characters or fewer.');
  if (!['en', 'si', 'ta'].includes(language)) throw new Error('Language must be en, si, or ta.');
  if (!Number.isInteger(limit) || limit < 1 || limit > 50) throw new Error('Limit must be an integer from 1 to 50.');
  const params = new URLSearchParams({ section, query, language, limit: String(limit) });
  return api<DoenetsContent>(`/api/doenets/content?${params.toString()}`, { signal });
}

export function getExamOptions(signal?: AbortSignal) {
  return api<ExamOptions>('/api/exam-options', { signal });
}

export function requestExamLookupForm(signal?: AbortSignal, context?: { exam?: Exam['id']; year?: string }) {
  if (context?.exam !== undefined && !['al', 'ol', 'scholarship'].includes(context.exam)) throw new Error('Choose al, ol, or scholarship.');
  if (context?.year !== undefined && !/^\d{4}(?:\(\d{4}\))?$/.test(context.year)) throw new Error('Provide a valid official year.');
  const body = context ? JSON.stringify(Object.fromEntries(Object.entries(context).filter(([, value]) => value !== undefined))) : undefined;
  return api<{ a2ui?: Record<string, unknown>[]; requiredFields?: string[]; missingFields?: string[]; availableYears?: { label: string; value: string }[]; notice?: string }>('/api/services/exams/form', {
    method: 'POST', ...(body === undefined ? {} : { headers: { 'Content-Type': 'application/json' }, body }), signal,
  });
}

export function requestDoenetsForm(signal?: AbortSignal) {
  return api<{ a2ui?: Record<string, unknown>[] }>('/api/doenets/form', { signal });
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

export function listDocuments() { return api<Document[]>('/api/documents'); }
export function uploadDocument(file: File) {
  const form = new FormData(); form.append('file', file);
  return api<Document>('/api/documents', { method: 'POST', body: form });
}
export function deleteDocument(id: string) { return api<void>(`/api/documents/${encodeURIComponent(id)}`, { method: 'DELETE' }); }
export function listServices() { return api<Service[]>('/api/services'); }
export function requestServiceForm(id: string) { return api<{ a2ui?: Record<string, unknown>[] }>(`/api/services/${encodeURIComponent(id)}/form`, { method: 'POST' }); }
export function planServiceTask(id: string, task: string) { return api<{ plan?: string[]; steps?: string[]; connected?: boolean }>(`/api/services/${encodeURIComponent(id)}/plan?task=${encodeURIComponent(task)}`); }
export function listCredentials() { return api<Credential[]>('/api/credentials'); }
export function createCredential(input: { serviceId: string; label: string; username: string; password: string }) {
  return api<Credential>('/api/credentials', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(input) });
}
export function deleteCredential(id: string) { return api<void>(`/api/credentials/${encodeURIComponent(id)}`, { method: 'DELETE' }); }

export function scalePoint(clientX: number, clientY: number, rect: Pick<DOMRect, 'left' | 'top' | 'width' | 'height'>, image: Pick<VerificationImage, 'width' | 'height'>) {
  return {
    x: Math.max(0, Math.min(image.width - 1, Math.round((clientX - rect.left) * image.width / rect.width))),
    y: Math.max(0, Math.min(image.height - 1, Math.round((clientY - rect.top) * image.height / rect.height))),
  };
}
