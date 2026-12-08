import { parseA2UI } from '../a2ui/parser.ts';
import type { A2UIMessage } from '../a2ui/parser.ts';
import { readDoenetsContent } from '../api/doenets.ts';
import { requestExamLookupForm } from '../api/exams.ts';
import type { DoenetsContent } from '../api/types.ts';

type Host = { epoch: () => number; busy: () => boolean; formShown: (profile: 'exam' | 'doenets') => Promise<void>; contentShown: () => void };
type ExamContext = { exam?: 'al' | 'ol' | 'scholarship'; year?: string };

/** Official service forms and the public information retrieved through them. */
export class Services {
  form = $state<A2UIMessage[]>([]);
  content = $state<DoenetsContent[]>([]);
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
    this.form = form; this.content = [];
  }

  abort() { this.#request?.abort(); }

  async showForm(form: A2UIMessage[]) {
    const profile = parseA2UI(form)?.profile;
    if (profile !== 'exam' && profile !== 'doenets') { this.error = 'This form could not be displayed safely.'; return; }
    this.form = form;
    await this.#host.formShown(profile);
  }

  async prepareExam(data: { exam: string; year?: string }) {
    if (this.#host.busy()) return;
    await this.#run('The protected examination form is unavailable.', signal => this.#examForm(signal, data as ExamContext));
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
    const parsed = parseA2UI(response.a2ui);
    if (parsed?.profile !== 'exam') throw new Error('The protected examination form is unavailable.');
    const shown = [...parsed.components.values()].some(component => component.component === 'Text' && component.text === response.notice);
    this.notice = typeof response.notice === 'string' && !shown ? response.notice : '';
    await this.showForm(response.a2ui as A2UIMessage[]);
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
