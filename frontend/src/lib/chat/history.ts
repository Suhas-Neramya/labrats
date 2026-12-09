import type { Lookup, Message } from '../api/types.ts';
import type { A2UIMessage } from '../a2ui/parser.ts';
import { parseA2UI } from '../a2ui/parser.ts';
import { maskForTitle } from './titleMask.ts';

export const HISTORY_KEY = 'gov-ai.chats.v1';
export type SavedChat = { id: string; messages: Message[]; lookup: Lookup | null; a2ui?: A2UIMessage[]; documentIds?: string[]; updatedAt: number };

/** The open form as it may be saved with a chat. Only the fixed exam and DoENETS surfaces are kept; a form generated from a tool schema is not, because it names protected fields. */
export function savableSurface(form: A2UIMessage[]): A2UIMessage[] | undefined {
  return form.length && ['exam', 'doenets'].includes(parseA2UI(form)?.profile ?? '') ? form : undefined;
}

const ACTIVE_KEY = 'gov-ai.active-chat';
type Keyed = Pick<Storage, 'length' | 'key' | 'removeItem'>;

/** Deletes chat text an earlier version cached in this browser. Chats now live only on the server. */
export function purgeStoredChats(storage: Keyed) {
  const stale: string[] = [];
  for (let i = 0; i < storage.length; i++) {
    const key = storage.key(i);
    if (key === HISTORY_KEY || key?.startsWith(`${HISTORY_KEY}.`)) stale.push(key);
  }
  for (const key of stale) storage.removeItem(key);
}

/** Only the id of the open chat is kept in the browser; it holds no message text. */
export function loadActiveChatId(storage: Pick<Storage, 'getItem'>): string | null {
  const id = storage.getItem(ACTIVE_KEY);
  return id && /^[A-Za-z0-9_-]{1,80}$/.test(id) ? id : null;
}

export function saveActiveChatId(storage: Pick<Storage, 'setItem'>, id: string) {
  storage.setItem(ACTIVE_KEY, id);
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
