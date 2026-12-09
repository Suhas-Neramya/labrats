// Submitting a generated form: the browser posts the values straight to the
// backend, which runs the tool without a model round-trip (Contract 4).
import { api } from '../api/client.ts';
import type { A2UIMessage } from './parser.ts';

export type FormEvent = { action: 'next' | 'submit'; tool: string };
export type FormSubmitResult = { note: string; a2ui?: A2UIMessage[]; lookupId?: string };

/** Reads the button event the Go builder emits: `submit:<tool>` or `next:<tool>`. */
export function parseFormEvent(name: string): FormEvent | null {
  const match = /^(submit|next):([a-z][a-z0-9_]{0,63})$/.exec(name);
  return match ? { action: match[1] as FormEvent['action'], tool: match[2] } : null;
}

/** Turns resolved button context into the flat string values the API takes: pickers hold lists, so take the single choice. */
export function formValues(context: Record<string, unknown>): Record<string, string> {
  const values: Record<string, string> = {};
  for (const [name, value] of Object.entries(context)) {
    const item = Array.isArray(value) ? value[0] : value;
    values[name] = typeof item === 'string' ? item.trim() : '';
  }
  return values;
}

/** Multi-step forms: each step's values are kept until the last step submits them all. */
export type FormProgress = { step: number; values: Record<string, string> };

export function advanceForm(progress: FormProgress, stepValues: Record<string, string>, event: FormEvent): { progress: FormProgress; submit?: Record<string, string> } {
  const values = { ...progress.values, ...stepValues };
  if (event.action === 'submit') return { progress: { step: progress.step, values }, submit: values };
  return { progress: { step: progress.step + 1, values } };
}

export function submitForm(tool: string, values: Record<string, string>, signal?: AbortSignal) {
  if (!/^[a-z][a-z0-9_]{0,63}$/.test(tool)) throw new Error('Unknown service form.');
  return api<FormSubmitResult>(`/api/forms/${tool}/submit`, {
    method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ values }), signal,
  });
}

/** The surface of a later step; the server builds it from the tool's schema and receives no answers. */
export async function fetchFormStep(tool: string, step: number, signal?: AbortSignal): Promise<A2UIMessage[]> {
  if (!/^[a-z][a-z0-9_]{0,63}$/.test(tool) || !Number.isInteger(step) || step < 0 || step > 20) throw new Error('Unknown service form.');
  const response = await api<{ a2ui: A2UIMessage[] }>(`/api/forms/${tool}/steps/${step}`, { method: 'POST', signal });
  return response.a2ui;
}
