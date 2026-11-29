import { api } from './client.ts';
import type { Document } from './types.ts';

export function listDocuments() { return api<Document[]>('/api/documents'); }
export function uploadDocument(file: File) {
  const form = new FormData(); form.append('file', file);
  return api<Document>('/api/documents', { method: 'POST', body: form });
}
export function deleteDocument(id: string) { return api<void>(`/api/documents/${encodeURIComponent(id)}`, { method: 'DELETE' }); }
