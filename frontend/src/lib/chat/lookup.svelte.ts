import { APIError } from '../api/client.ts';
import { completeCaptcha, deleteLookup, getLookup, getVerification, sendLookupInput, startLookup } from '../api/jobs.ts';
import type { Lookup, LookupInput, VerificationImage } from '../api/types.ts';
import { archiveLookup } from './placement.ts';

type Host = {
  changed: () => void;
  error: (message: string) => void;
  /** Runs an update without moving the reader's scroll position. */
  keepScroll: (update: () => void) => Promise<void>;
};

const message = (err: unknown, fallback: string) => err instanceof Error ? err.message : fallback;

/** One official lookup: polling, human verification and its result. */
export class LookupController {
  current = $state<Lookup | null>(null);
  /** Finished lookups that stay in the chat under their own messages. */
  earlier = $state<Lookup[]>([]);
  verification = $state<VerificationImage | null>(null);
  busy = $state(false);
  /** Number of chat messages that precede the card. */
  anchor = $state(0);
  #host: Host;
  #epoch = 0;
  #pollEpoch = 0;
  #imageRequest = 0;
  #request: AbortController | undefined;
  #timer: ReturnType<typeof setTimeout> | undefined;
  #wake: (() => void) | undefined;

  constructor(host: Host) { this.#host = host; }

  get pending() { return !!this.current && !['complete', 'failed'].includes(this.current.status); }

  #is(id: string, epoch: number) { return this.current?.id === id && this.#epoch === epoch; }

  clear(remove = true) {
    this.#epoch++;
    this.#imageRequest++;
    this.#request?.abort();
    if (this.#timer) clearTimeout(this.#timer);
    this.#wake?.();
    const id = this.current?.id;
    this.current = null;
    this.verification = null;
    if (id && remove) void deleteLookup(id).catch(() => {});
  }

  /** Forgets every card; used when the open conversation changes. */
  reset() { this.clear(false); this.earlier = []; }

  removeEarlier(id: string) {
    this.earlier = this.earlier.filter(item => item.id !== id);
    void deleteLookup(id).catch(() => {});
  }

  show(item: Lookup, anchor?: number) {
    if (this.current?.id && this.current.id !== item.id) {
      this.earlier = archiveLookup(this.earlier, { ...this.current, anchor: this.anchor });
      this.clear();
    }
    const { anchor: saved, earlier, ...current } = item;
    if (earlier) this.earlier = earlier;
    this.current = current;
    this.anchor = anchor ?? (Number.isInteger(saved) ? saved! : this.anchor);
    this.verification = null;
    const epoch = ++this.#epoch;
    this.#host.changed();
    if (item.status === 'awaiting_verification' && !item.verification && !item.step) void this.#loadVerification(item.id, epoch);
    if (item.status === 'loading' || item.status === 'awaiting_verification') void this.#poll(item.id, epoch);
  }

  /** Starts a lookup below the first `anchor` messages; `isCurrent` guards against the chat changing meanwhile. */
  async start(data: { exam: string; year: string; indexNumber: string }, isCurrent: () => boolean, anchor: number) {
    if (this.busy || this.pending) return;
    this.#host.error(''); this.busy = true;
    try {
      const item = await startLookup(data.exam as 'al' | 'ol' | 'scholarship', data.year, data.indexNumber);
      if (!isCurrent()) { void deleteLookup(item.id).catch(() => {}); return; }
      this.show(item, anchor);
    } catch (err) {
      if (isCurrent()) this.#host.error(message(err, 'Unable to start the official lookup.'));
    } finally { if (isCurrent()) this.busy = false; }
  }

  async interact(action: LookupInput) {
    if (!this.current || this.busy) return;
    this.busy = true; this.#host.error('');
    this.#imageRequest++;
    const id = this.current.id;
    const epoch = this.#epoch;
    try {
      const item = await sendLookupInput(id, action);
      if (!this.#is(id, epoch)) return;
      this.current = item;
      this.#host.changed();
      if (item.status === 'awaiting_verification' && !item.step) await this.#loadVerification(id, epoch);
      else this.verification = null;
      if (item.status === 'loading') void this.#poll(id, epoch);
    } catch (err) { if (this.#is(id, epoch)) this.#host.error(message(err, 'Unable to send input to the official page.')); }
    finally { if (this.#epoch === epoch) this.busy = false; }
  }

  async submitCaptcha(token: string): Promise<string | null> {
    if (!this.current) throw new Error('Start a new lookup before verifying.');
    const id = this.current.id;
    const epoch = this.#epoch;
    this.#host.error('');
    let item: Lookup;
    try { item = await completeCaptcha(id, token); }
    catch (failure) {
      if (!this.#is(id, epoch)) return null;
      if (failure instanceof APIError && failure.status === 404) {
        this.current = { ...this.current!, status: 'failed', verification: undefined, message: failure.message };
        this.#host.changed();
        return null;
      }
      throw failure;
    }
    if (!this.#is(id, epoch)) return null;
    this.current = item;
    this.#host.changed();
    return item.status === 'awaiting_verification' ? item.message : null;
  }

  async #loadVerification(id: string, epoch: number) {
    const requestId = ++this.#imageRequest;
    const stale = () => !this.#is(id, epoch) || requestId !== this.#imageRequest;
    try {
      const image = await getVerification(id);
      if (stale()) return;
      if (this.verification?.image === image.image && this.verification.viewportId === image.viewportId) return;
      const decoded = new Image();
      decoded.src = `data:image/png;base64,${image.image}`;
      await decoded.decode();
      if (stale()) return;
      await this.#host.keepScroll(() => { this.verification = image; });
    } catch (err) { if (!stale()) this.#host.error(message(err, 'Unable to show the verification challenge.')); }
  }

  async #poll(id: string, epoch: number) {
    if (this.#pollEpoch === epoch) return;
    this.#pollEpoch = epoch;
    try {
      while (this.#is(id, epoch)) {
        this.#request = new AbortController();
        const item = await getLookup(id, this.#request.signal);
        if (!this.#is(id, epoch)) return;
        if (!this.busy) {
          const changed = this.current!.status !== item.status;
          this.current = item;
          if (changed) this.#host.changed();
          if (item.status === 'complete' || item.status === 'failed') { this.verification = null; return; }
          if (item.status === 'awaiting_verification') {
            if (item.verification?.type === 'hcaptcha' || item.step) return;
            await this.#loadVerification(id, epoch);
          }
        }
        await new Promise<void>((resolve) => {
          const wake = () => {
            if (this.#epoch === epoch) this.#wake = undefined;
            resolve();
          };
          this.#wake = wake;
          this.#timer = setTimeout(wake, 1500);
        });
      }
    } catch (err) {
      if (this.#is(id, epoch) && !(err instanceof DOMException && err.name === 'AbortError')) {
        this.current = { ...this.current!, status: 'failed', message: message(err, 'Unable to check lookup status.') };
        this.#host.changed();
      }
    } finally {
      // A poll that stopped at a human step must let the next answer start another.
      if (this.#pollEpoch === epoch) this.#pollEpoch = 0;
    }
  }
}
