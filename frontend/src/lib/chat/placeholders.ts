import type { Message } from '../api/types.ts';
import { LABELS } from './titleMask.ts';

const TOKEN = /⟦pii:([a-z_]+):([0-9a-f]{32})⟧/g;

/** Handle to display value. */
export type Resolved = Readonly<Record<string, string>>;
export type Segment = { text: string } | { chip: string };

export const lockChip = (kind: string) => `🔒 ${LABELS[kind] ?? 'PRIVATE'}`;

export function ownHandles(messages: readonly Message[]): string[] {
  const found = new Set<string>();
  for (const message of messages) {
    if (message.role === 'user') for (const match of message.content.matchAll(TOKEN)) found.add(match[0]);
  }
  return [...found];
}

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

export function hidePlaceholders(content: string): string {
  return content.replace(TOKEN, (_m, kind: string) => lockChip(kind));
}
