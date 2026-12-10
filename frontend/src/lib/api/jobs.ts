import type { A2UIMessage } from '../a2ui/parser.ts';
import { api } from './client.ts';
import type { Exam, Lookup, LookupInput, LookupStatus, VerificationImage } from './types.ts';

type I18n = { en: string; si?: string; ta?: string };
/** A job as the jobs API returns it (Contract 2). */
export type Job = {
  id: string;
  serviceId: string;
  status: 'running' | 'needs_input' | 'done' | 'failed' | 'expired';
  pending?: { kind: string; prompt: I18n; imageUrl?: string; widget?: { type: string; siteKey: string }; url?: string; expiresAt: string };
  progress: I18n[];
  summary: string;
  surface?: A2UIMessage[];
};

/** Steps the card answers or explains itself. Only an image captcha and a captcha with a native widget are drawn from the verification; any other kind is shown as its prompt. */
const stepKinds = ['otp', 'confirm', 'payment_handoff', 'upload'];
const drawnAsChallenge = (pending: NonNullable<Job['pending']>) => pending.kind === 'captcha_image' || (pending.kind === 'captcha_click' && pending.widget?.type === 'hcaptcha');
const statuses: Record<Job['status'], LookupStatus> = { running: 'loading', needs_input: 'awaiting_verification', done: 'complete', failed: 'failed', expired: 'failed' };

/** Shows an exam lookup job as the lookup card expects it. Messages stay English keys for t(). */
export function toLookup(job: Job): Lookup {
  const widget = job.pending?.widget;
  const kind = job.pending?.kind;
  return {
    id: job.id,
    status: statuses[job.status] ?? 'failed',
    message: job.progress.at(-1)?.en ?? '',
    a2ui: job.surface,
    verification: widget?.type === 'hcaptcha' ? { type: 'hcaptcha', siteKey: widget.siteKey } : undefined,
    step: job.pending && !drawnAsChallenge(job.pending) ? { kind: (stepKinds.includes(kind as string) ? kind : 'other') as NonNullable<Lookup['step']>['kind'], prompt: job.pending.prompt.en, ...(job.pending.url ? { url: job.pending.url } : {}) } : undefined,
  };
}

const path = (id: string) => `/api/jobs/${encodeURIComponent(id)}`;
const post = (body: unknown, signal?: AbortSignal): RequestInit => ({ method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body), signal });

export async function startLookup(exam: Exam['id'], year: string, indexNumber: string, signal?: AbortSignal) {
  return toLookup(await api<Job>('/api/jobs', post({ serviceId: 'exams', input: { exam, year, indexNumber } }, signal)));
}

export async function getLookup(id: string, signal?: AbortSignal) {
  return toLookup(await api<Job>(path(id), { signal }));
}

export function getVerification(id: string, signal?: AbortSignal) {
  return api<VerificationImage>(`${path(id)}/step/image`, { signal });
}

export async function sendLookupInput(id: string, input: LookupInput, signal?: AbortSignal) {
  return toLookup(await api<Job>(`${path(id)}/step`, post(input, signal)));
}

export function deleteLookup(id: string, signal?: AbortSignal) {
  return api<void>(path(id), { method: 'DELETE', signal });
}

/** Answers a native hCaptcha step. The token goes to the backend once and is not kept. */
export async function completeCaptcha(id: string, token: string, signal?: AbortSignal) {
  return toLookup(await api<Job>(`${path(id)}/step`, post({ type: 'token', token }, signal)));
}
