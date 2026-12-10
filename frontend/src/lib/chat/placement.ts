import type { Lookup, LookupStatus } from '../api/types.ts';

export const MAX_EARLIER_LOOKUPS = 5;

/** Where the lookup card sits: after the first `slot` messages, or after the last one when `slot >= count`. */
export function lookupSlot(anchor: unknown, count: number): number {
  return typeof anchor === 'number' && Number.isInteger(anchor) && anchor > 0 ? Math.min(anchor, count) : count;
}

/** The form that started a lookup is hidden while the lookup runs or finishes; a failed lookup brings it back for a retry. A form from a newer reply always shows. */
export function formVisible(submitted: boolean, status: LookupStatus | undefined): boolean {
  return !submitted || status === 'failed';
}

/** Cards that sit directly under message `index` (never the last one: those render after the conversation). */
export function cardsAfter<T extends { anchor?: unknown }>(cards: T[], index: number, count: number): T[] {
  return cards.filter(card => lookupSlot(card.anchor, count) === index + 1 && index + 1 < count);
}

export function cardsAtEnd<T extends { anchor?: unknown }>(cards: T[], count: number): T[] {
  return cards.filter(card => lookupSlot(card.anchor, count) >= count);
}

/** Keeps a finished lookup when a newer one takes its place; one that never finished is dropped. */
export function archiveLookup(earlier: Lookup[], current: Lookup | null): Lookup[] {
  if (!current || !['complete', 'failed'].includes(current.status)) return earlier;
  const { earlier: _nested, ...card } = current;
  return [...earlier, card].slice(-MAX_EARLIER_LOOKUPS);
}

/** The chat's single saved `lookup` field: the newest card, with the rest nested in `earlier`. */
export function saveLookups(earlier: Lookup[], current: Lookup | null): Lookup | null {
  const cards = current ? [...earlier, current] : earlier;
  const newest = cards.at(-1);
  return newest ? { ...newest, earlier: cards.slice(0, -1) } : null;
}

export function restoreLookups(saved: Lookup | null | undefined): Lookup[] {
  if (!saved) return [];
  const { earlier = [], ...newest } = saved;
  return [...earlier, newest];
}
