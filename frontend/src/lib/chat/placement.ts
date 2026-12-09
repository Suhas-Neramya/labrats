import type { LookupStatus } from '../api/types.ts';

/** Where the lookup card sits: after the first `slot` messages, or after the last one when `slot >= count`. */
export function lookupSlot(anchor: unknown, count: number): number {
  return typeof anchor === 'number' && Number.isInteger(anchor) && anchor > 0 ? Math.min(anchor, count) : count;
}

/** The form that started a lookup is hidden while the lookup runs or finishes; a failed lookup brings it back for a retry. A form from a newer reply always shows. */
export function formVisible(submitted: boolean, status: LookupStatus | undefined): boolean {
  return !submitted || status === 'failed';
}
