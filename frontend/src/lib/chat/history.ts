import type { Lookup, Message } from '../api/types.ts';
import type { A2UIMessage } from '../a2ui/parser.ts';
import { parseA2UI } from '../a2ui/parser.ts';
import { maskForTitle } from './titleMask.ts';

export const HISTORY_KEY = 'gov-ai.chats.v1';
export type SavedChat = { id: string; messages: Message[]; lookup: Lookup | null; a2ui?: A2UIMessage[]; documentIds?: string[]; updatedAt: number };
export type History = { activeId: string; chats: SavedChat[] };

const MAX_SAVED_LOOKUPS = 5;

/** The open form as it may be saved with a chat. Only the fixed exam and DoENETS surfaces are kept; a form generated from a tool schema is not, because it names protected fields. */
export function savableSurface(form: A2UIMessage[]): A2UIMessage[] | undefined {
  return form.length && ['exam', 'doenets'].includes(parseA2UI(form)?.profile ?? '') ? form : undefined;
}

function validateLookup(lookup: any, nested: boolean) {
  if (!lookup || typeof lookup.id !== 'string' || typeof lookup.message !== 'string' || !['loading', 'awaiting_verification', 'complete', 'failed'].includes(lookup.status)) throw new Error('Invalid saved lookup');
  if (lookup.a2ui !== undefined && (lookup.status !== 'complete' || parseA2UI(lookup.a2ui)?.profile !== 'result')) throw new Error('Invalid saved result surface');
  if (lookup.verification && (lookup.verification.type !== 'hcaptcha' || typeof lookup.verification.siteKey !== 'string')) throw new Error('Invalid saved verification');
  if (lookup.result && (typeof lookup.result.exam !== 'string' || typeof lookup.result.year !== 'string' || !Array.isArray(lookup.result.subjects) || lookup.result.subjects.some((item: { subject: unknown; grade: unknown }) => !item || typeof item.subject !== 'string' || typeof item.grade !== 'string') || (lookup.result.candidateName !== undefined && typeof lookup.result.candidateName !== 'string') || (lookup.result.details !== undefined && typeof lookup.result.details !== 'string'))) throw new Error('Invalid saved result');
  if (lookup.earlier === undefined) return;
  if (!nested || !Array.isArray(lookup.earlier) || lookup.earlier.length > MAX_SAVED_LOOKUPS) throw new Error('Invalid earlier lookups');
  for (const earlier of lookup.earlier) {
    if (earlier?.earlier !== undefined || !['complete', 'failed'].includes(earlier?.status)) throw new Error('Invalid earlier lookup');
    validateLookup(earlier, false);
  }
}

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
    if (chat.a2ui !== undefined && !['exam', 'doenets'].includes(parseA2UI(chat.a2ui)?.profile ?? '')) throw new Error('Invalid saved A2UI surface');
    if (chat.documentIds !== undefined && (!Array.isArray(chat.documentIds) || chat.documentIds.length > 3 || chat.documentIds.some((id: unknown) => typeof id !== 'string' || id.length > 100))) throw new Error('Invalid saved document selection');
    if (chat.lookup !== null) validateLookup(chat.lookup, true);
  }
  return data as History;
}

export function restoreHistory(storage: Pick<Storage, 'getItem' | 'setItem'>): History | null {
  const raw = storage.getItem(HISTORY_KEY);
  if (!raw) return null;
  try {
    return loadHistory({ getItem: () => raw });
  } catch {
    // Keep the original bytes recoverable before returning any salvaged data.
    storage.setItem(`${HISTORY_KEY}.recovery.${crypto.randomUUID()}`, raw);
  }

  let data: unknown;
  try {
    data = JSON.parse(raw);
  } catch {
    data = null;
  }
  const source = data && typeof data === 'object' ? data as { activeId?: unknown; chats?: unknown } : null;
  const activeId = typeof source?.activeId === 'string' ? source.activeId : crypto.randomUUID();
  if (!source || !Array.isArray(source.chats)) return { activeId, chats: [] };

  const chats: SavedChat[] = [];
  const ids = new Set<string>();
  for (const value of source.chats) {
    if (!value || typeof value !== 'object') continue;
    const candidate = { ...(value as Record<string, unknown>) };
    if (candidate.a2ui !== undefined && !['exam', 'doenets'].includes(parseA2UI(candidate.a2ui)?.profile ?? '')) delete candidate.a2ui;
    const lookup = candidate.lookup as { a2ui?: unknown; earlier?: unknown } | null | undefined;
    if (lookup && typeof lookup === 'object') {
      const withoutBadSurface = <T extends { a2ui?: unknown }>(item: T): T => item && typeof item === 'object' && item.a2ui !== undefined && parseA2UI(item.a2ui)?.profile !== 'result' ? { ...item, a2ui: undefined } : item;
      candidate.lookup = { ...withoutBadSurface(lookup), ...(Array.isArray(lookup.earlier) ? { earlier: lookup.earlier.map(withoutBadSurface) } : {}) };
    }
    try {
      const restored = loadHistory({ getItem: () => JSON.stringify({ activeId, chats: [candidate] }) });
      const chat = restored?.chats[0];
      if (chat && !ids.has(chat.id)) {
        ids.add(chat.id);
        chats.push(chat);
      }
    } catch {
      // A malformed chat should not prevent recovering its valid siblings.
    }
  }
  return { activeId, chats };
}

export function saveHistory(storage: Pick<Storage, 'setItem'>, history: History) {
  // Only conversation and lookup state are persisted; challenge images stay in memory.
  storage.setItem(HISTORY_KEY, JSON.stringify(history));
}

export function chatTitle(chat: SavedChat) {
  // Masked before it is cut, so a value split by the limit cannot leave a readable prefix.
  return maskForTitle(chat.messages[0]?.content ?? '').slice(0, 160) || 'Examination lookup';
}

export function mergeChats(local: SavedChat[], remote: SavedChat[]): SavedChat[] {
  const merged = new Map(remote.map(chat => [chat.id, chat]));
  for (const chat of local) {
    const saved = merged.get(chat.id);
    if (!saved || chat.updatedAt >= saved.updatedAt) merged.set(chat.id, chat);
  }
  return [...merged.values()].sort((a, b) => b.updatedAt - a.updatedAt);
}
