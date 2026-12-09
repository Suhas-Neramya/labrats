import { api } from './client.ts';
import type { Exam, ExamOptions } from './types.ts';

export function getExamOptions(signal?: AbortSignal) {
  return api<ExamOptions>('/api/exam-options', { signal });
}

export function requestExamLookupForm(signal?: AbortSignal, context?: { exam?: Exam['id']; year?: string; surfaceId?: string }) {
  if (context?.exam !== undefined && !['al', 'ol', 'scholarship'].includes(context.exam)) throw new Error('Choose al, ol, or scholarship.');
  if (context?.year !== undefined && !/^\d{4}(?:\(\d{4}\))?$/.test(context.year)) throw new Error('Provide a valid official year.');
  if (context?.surfaceId !== undefined && !/^exam_lookup_[a-f0-9]{24}$/.test(context.surfaceId)) throw new Error('Provide a valid form surface.');
  const body = context ? JSON.stringify(Object.fromEntries(Object.entries(context).filter(([, value]) => value !== undefined))) : undefined;
  return api<{ a2ui?: Record<string, unknown>[]; requiredFields?: string[]; missingFields?: string[]; availableYears?: { label: string; value: string }[]; notice?: string }>('/api/services/exams/form', {
    method: 'POST', ...(body === undefined ? {} : { headers: { 'Content-Type': 'application/json' }, body }), signal,
  });
}
