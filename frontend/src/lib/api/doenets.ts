import { api } from './client.ts';
import type { DoenetsContent, DoenetsSection } from './types.ts';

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

export function requestDoenetsForm(signal?: AbortSignal) {
  return api<{ a2ui?: Record<string, unknown>[] }>('/api/doenets/form', { signal });
}
