import { isChatProfile, isUpdateBatch, parseA2UI, surfaceIdOf } from '../a2ui/parser.ts';
import { foldUpdates } from '../a2ui/updates.ts';
import type { A2UIMessage } from '../a2ui/parser.ts';
import { advanceForm, fetchFormStep, submitForm } from '../a2ui/forms.ts';
import type { FormEvent, FormProgress } from '../a2ui/forms.ts';
import { isProtectedGone } from '../a2ui/protected.ts';
import { readDoenetsContent } from '../api/doenets.ts';
import { requestExamLookupForm } from '../api/exams.ts';
import type { DoenetsContent } from '../api/types.ts';

type Host = { epoch: () => number; messageCount: () => number; busy: () => boolean; formShown: (profile: 'exam' | 'doenets') => Promise<void>; formChanged: () => void; contentShown: () => void; formSubmitted: (note: string, lookupId?: string) => void };
type ExamContext = { exam?: 'al' | 'ol' | 'scholarship'; year?: string; surfaceId?: string };

/** Official service forms and the public information retrieved through them. */
export class Services {
  /** The open form surface as it stands now: its createSurface with every update folded in. This is what is saved. */
  form = $state<A2UIMessage[]>([]);
  /** Updates applied to the open surface since it was created; the mounted renderer applies them in place. */
  formUpdates = $state<A2UIMessage[]>([]);
  content = $state<DoenetsContent[]>([]);
  /** The private result surface a submitted form returned; it is shown to the user and never saved. */
  result = $state<A2UIMessage[]>([]);
  /** Sensitive-value surfaces the user asked to see again. Each holds a placeholder handle only; the value is fetched on mount, shown to the user and never saved. */
  revealed = $state<{ messages: A2UIMessage[]; anchor: number }[]>([]);
  /** Messages that precede each revealed value and the result card, so each stays under the reply that produced it. The open form stays last: it is the live one and keeps its typed values. */
  resultAnchor = $state(0);
  /** Values kept between the steps of a generated form; they stay in the browser until the last step submits. */
  #progress: FormProgress = { step: 0, values: {} };
  busy = $state(false);
  error = $state('');
  notice = $state('');
  #host: Host;
  #request: AbortController | undefined;

  constructor(host: Host) { this.#host = host; }

  /** Cancels work in flight and clears everything tied to the open conversation. */
  reset(form: A2UIMessage[] = []) {
    this.abort();
    this.#request = undefined;
    this.busy = false; this.error = ''; this.notice = '';
    this.form = form; this.formUpdates = []; this.content = []; this.result = []; this.revealed = []; this.resultAnchor = 0;
    this.#progress = { step: 0, values: {} };
  }

  abort() { this.#request?.abort(); }

  async showForm(form: A2UIMessage[]) {
    const profile = parseA2UI(form)?.profile;
    if (!isChatProfile(profile)) { this.error = 'This form could not be displayed safely.'; return; }
    this.form = form; this.formUpdates = []; this.result = [];
    if (profile === 'form') { this.#progress = { step: 0, values: {} }; return; }
    await this.#host.formShown(profile);
  }

  /**
   * Takes A2UI messages from a trusted tool result. A createSurface shows a new
   * form; update messages change the open surface in place and are dropped when
   * they are not allowed. Returns what happened.
   */
  async accept(messages: A2UIMessage[], anchor?: number): Promise<'created' | 'updated' | 'deleted' | 'rejected'> {
    if (!isUpdateBatch(messages)) {
      const profile = parseA2UI(messages)?.profile;
      if (profile === 'sensitive') {
        const id = surfaceIdOf(messages);
        this.revealed = [...this.revealed.filter(item => surfaceIdOf(item.messages) !== id), { messages, anchor: anchor ?? this.#host.messageCount() }].slice(-3);
        return 'created';
      }
      if (isChatProfile(profile)) { await this.showForm(messages); return 'created'; }
      this.form = []; this.formUpdates = [];
      return 'rejected';
    }
    const outcome = foldUpdates(this.form, messages);
    if (!outcome) return 'rejected';
    if (outcome.kind === 'deleted') { this.form = []; this.formUpdates = []; this.#host.formChanged(); return 'deleted'; }
    this.form = outcome.snapshot;
    this.formUpdates = [...this.formUpdates, ...messages];
    const shown = parseA2UI(outcome.snapshot)?.profile;
    if (shown !== 'form') await this.#host.formShown(shown === 'doenets' ? 'doenets' : 'exam');
    return 'updated';
  }

  async prepareExam(data: { exam: string; year?: string }) {
    if (this.#host.busy()) return;
    const open = parseA2UI(this.form);
    const surfaceId = open?.profile === 'exam' ? open.surfaceId : undefined;
    await this.#run('The protected examination form is unavailable.', signal => this.#examForm(signal, { ...(data as ExamContext), ...(surfaceId ? { surfaceId } : {}) }));
  }

  /** A generated form's button: keep the step's values, and on the last step post them straight to the API (no model). */
  async submitGeneratedForm(event: FormEvent, values: Record<string, string>): Promise<'reset' | undefined> {
    if (this.#host.busy() || this.busy) return;
    const step = advanceForm(this.#progress, values, event);
    if (!step.submit) {
      await this.#run('The next step of the form could not be loaded.', async (signal, isCurrent) => {
        const messages = await fetchFormStep(event.tool, step.progress.step, signal);
        if (!isCurrent()) return;
        if (await this.accept(messages) !== 'created') throw new Error('The next step of the form could not be displayed safely.');
        this.#progress = step.progress;
      });
      return;
    }
    this.#progress = step.progress;
    let outcome: 'reset' | undefined;
    await this.#run('The form could not be submitted.', async (signal, isCurrent) => {
      let response;
      try { response = await submitForm(event.tool, step.submit!, signal); }
      catch (error) {
        // The server no longer holds a protected value (expired, used or not for this field): the form must clear them so the user enters them again.
        if (isProtectedGone(error)) outcome = 'reset';
        throw error;
      }
      if (!isCurrent()) return;
      this.form = []; this.formUpdates = [];
      this.#progress = { step: 0, values: {} };
      this.result = response.a2ui && parseA2UI(response.a2ui)?.profile === 'result' ? response.a2ui : [];
      this.#host.formSubmitted(response.note, response.lookupId);
    });
    // Handles from earlier steps went stale too, and only this step's fields can be cleared in place: start again from the first step.
    if (outcome === 'reset' && step.progress.step > 0) {
      await this.#run('The form could not be restarted.', async (signal, isCurrent) => {
        const messages = await fetchFormStep(event.tool, 0, signal);
        if (isCurrent() && await this.accept(messages) !== 'created') throw new Error('The form could not be displayed safely.');
      });
    }
    return outcome;
  }

  async read(data: { section: string; query: string; language: string }) {
    await this.#run('Official service information could not be retrieved.', async (signal, isCurrent) => {
      if (data.section === 'examresults') { await this.#examForm(signal, undefined, isCurrent); return; }
      const content = await readDoenetsContent(data.section, data.query, data.language, 8, signal);
      if (isCurrent()) this.showContent(content);
    });
  }

  showContent(content: DoenetsContent) {
    // Official resources are kept as bounded view state; they do not enter chat prompts or saved chat history.
    const bounded: DoenetsContent = {
      ...content,
      section: String(content.section ?? '').slice(0, 160),
      source: String(content.source ?? '').slice(0, 200),
      fetchedAt: String(content.fetchedAt ?? '').slice(0, 100),
      items: (content.items ?? []).slice(0, 8).map(item => ({
        ...item,
        title: String(item.title ?? '').slice(0, 300),
        summary: item.summary ? String(item.summary).slice(0, 1600) : undefined,
      })),
      notice: content.notice ? String(content.notice).slice(0, 1000) : undefined,
    };
    this.content = [bounded, ...this.content.filter(item => item.section !== bounded.section)].slice(0, 3);
    this.#host.contentShown();
  }

  async #examForm(signal: AbortSignal, context?: ExamContext, isCurrent?: () => boolean) {
    const epoch = this.#host.epoch();
    const response = await requestExamLookupForm(signal, context);
    if (isCurrent ? !isCurrent() : epoch !== this.#host.epoch() || signal.aborted) return;
    // A reply meant for a surface that has since been replaced is dropped.
    if (context?.surfaceId && parseA2UI(this.form)?.surfaceId !== context.surfaceId) return;
    const outcome = await this.accept(response.a2ui as A2UIMessage[]);
    const parsed = parseA2UI(this.form);
    if ((outcome !== 'created' && outcome !== 'updated') || parsed?.profile !== 'exam') throw new Error('The protected examination form is unavailable.');
    const shown = [...parsed.components.values()].some(component => component.component === 'Text' && component.text === response.notice);
    this.notice = typeof response.notice === 'string' && !shown ? response.notice : '';
  }

  async #run(fallback: string, work: (signal: AbortSignal, isCurrent: () => boolean) => Promise<void>) {
    if (this.busy) return;
    const epoch = this.#host.epoch();
    this.abort();
    const controller = this.#request = new AbortController();
    this.busy = true; this.error = ''; this.notice = '';
    try { await work(controller.signal, () => epoch === this.#host.epoch() && !controller.signal.aborted); }
    catch (err) {
      if (epoch === this.#host.epoch() && !(err instanceof DOMException && err.name === 'AbortError')) this.error = err instanceof Error ? err.message : fallback;
    } finally {
      if (this.#request === controller) { this.#request = undefined; this.busy = false; }
    }
  }
}
