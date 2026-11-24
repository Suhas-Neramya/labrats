import type { Lookup, Message } from './api.ts';

export const HISTORY_KEY = 'gov-ai.chats.v1';
export type SavedChat = { id: string; messages: Message[]; lookup: Lookup | null; updatedAt: number };
export type History = { activeId: string; chats: SavedChat[] };

export function loadHistory(storage: Pick<Storage, 'getItem'>): History | null {
  const raw = storage.getItem(HISTORY_KEY);
  if (!raw) return null;
  const data = JSON.parse(raw);
  if (!data || typeof data.activeId !== 'string' || !Array.isArray(data.chats)) throw new Error('Invalid saved history');
  const ids = new Set<string>();
  for (const chat of data.chats) {
    if (!chat || typeof chat.id !== 'string' || ids.has(chat.id) || !Number.isFinite(chat.updatedAt) || !Array.isArray(chat.messages) || chat.messages.length % 2 !== 0) throw new Error('Invalid saved chat');
    ids.add(chat.id);
    for (const [i, message] of chat.messages.entries()) {
      if (!message || message.role !== (i % 2 ? 'assistant' : 'user') || typeof message.content !== 'string') throw new Error('Invalid saved message');
    }
    if (chat.lookup !== null) {
      const lookup = chat.lookup;
      if (!lookup || typeof lookup.id !== 'string' || typeof lookup.message !== 'string' || !['loading', 'awaiting_verification', 'complete', 'failed'].includes(lookup.status)) throw new Error('Invalid saved lookup');
      if (lookup.verification && (lookup.verification.type !== 'hcaptcha' || typeof lookup.verification.siteKey !== 'string')) throw new Error('Invalid saved verification');
      if (lookup.result && (typeof lookup.result.exam !== 'string' || typeof lookup.result.year !== 'string' || !Array.isArray(lookup.result.subjects) || lookup.result.subjects.some((item: { subject: unknown; grade: unknown }) => !item || typeof item.subject !== 'string' || typeof item.grade !== 'string') || (lookup.result.candidateName !== undefined && typeof lookup.result.candidateName !== 'string') || (lookup.result.details !== undefined && typeof lookup.result.details !== 'string'))) throw new Error('Invalid saved result');
    }
  }
  return data as History;
}

export function saveHistory(storage: Pick<Storage, 'setItem'>, history: History) {
  // Only conversation and lookup state are persisted; challenge images stay in memory.
  storage.setItem(HISTORY_KEY, JSON.stringify(history));
}

export function chatTitle(chat: SavedChat) {
  return chat.messages[0]?.content.slice(0, 60) || 'Examination lookup';
}
