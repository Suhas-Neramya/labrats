// Placeholders in saved chats. A reloaded chat holds the server's masked copy; the person's own messages
// show their values again (fetched into memory only), and every other placeholder shows as a lock chip.
// The raw token is never displayed.
import type { Message } from '../api/types.ts';

const TOKEN = /⟦pii:([a-z_]+):([0-9a-f]{32})⟧/g;
const LABELS: Record<string, string> = { nic: 'NIC', phone: 'PHONE', passport: 'PASSPORT', exam_index: 'EXAM INDEX', vehicle: 'VEHICLE', tin: 'TIN', bank_account: 'BANK ACCOUNT' };

/** Placeholder text to display value, by full handle. Held in memory only. */
export type Resolved = Readonly<Record<string, string>>;
export type Segment = { text: string } | { chip: string };

export const lockChip = (kind: string) => `🔒 ${LABELS[kind] ?? 'PRIVATE'}`;

/** The distinct handles in the person's own messages; assistant text is never resolved. */
export function ownHandles(messages: readonly Message[]): string[] {
  const found = new Set<string>();
  for (const message of messages) {
    if (message.role === 'user') for (const match of message.content.matchAll(TOKEN)) found.add(match[0]);
  }
  return [...found];
}

/** A user message as text and chips: resolved handles become their value, the rest a lock chip. */
export function userSegments(content: string, resolved: Resolved): Segment[] {
  const out: Segment[] = [];
  let last = 0;
  for (const match of content.matchAll(TOKEN)) {
    if (match.index > last) out.push({ text: content.slice(last, match.index) });
    const value = Object.hasOwn(resolved, match[0]) ? resolved[match[0]] : undefined;
    out.push(value === undefined ? { chip: lockChip(match[1]) } : { text: value });
    last = match.index + match[0].length;
  }
  if (last < content.length) out.push({ text: content.slice(last) });
  return out;
}

/** Assistant text with every placeholder shown as a lock chip; nothing is revealed there. */
export function hidePlaceholders(content: string): string {
  return content.replace(TOKEN, (_m, kind: string) => lockChip(kind));
}
