import { tick } from 'svelte';
import { surfaceIdOf } from '../a2ui/parser.ts';
import type { A2UIMessage } from '../a2ui/parser.ts';
import { api } from '../api/client.ts';
import { resolveSensitiveValues } from '../api/sensitive.ts';
import { deleteLookup, getLookup } from '../api/jobs.ts';
import type { Message } from '../api/types.ts';
import { renderer } from '../content/renderer.svelte.ts';
import { preferences } from '../preferences/preferences.svelte.ts';
import { Conversations } from './conversations.svelte.ts';
import { Documents } from './documents.svelte.ts';
import { loadActiveChatId, purgeStoredChats, savableSurface } from './history.ts';
import type { SavedChat } from './history.ts';
import { LookupController } from './lookup.svelte.ts';
import { saveLookups } from './placement.ts';
import { ownHandles } from './placeholders.ts';
import type { Resolved } from './placeholders.ts';
import { Services } from './services.svelte.ts';

type ChatReply = { message: string; mode: string; jobId?: string; a2ui?: A2UIMessage[] };

const formContext: Record<'exam' | 'doenets', Message[]> = {
  doenets: [{ role: 'user', content: 'Show official government services.' }, { role: 'assistant', content: 'Choose a service and language. Search terms stay in this form and are not added to chat.' }],
  exam: [{ role: 'user', content: 'Show the protected form.' }, { role: 'assistant', content: 'The form shows what information is still needed. Enter private details in the protected form below.' }],
};

/** The open conversation; coordinates lookups, services, documents and history. */
export class ChatSession {
  messages = $state<Message[]>([]);
  /** The person's own values for placeholders in a reloaded chat. In memory only: never stored, saved or sent back. */
  resolved = $state<Resolved>({});
  /** The form whose submission started the open lookup; it stays out of the way until that lookup fails. */
  submittedForm = $state<A2UIMessage[] | null>(null);
  input = $state('');
  busy = $state(false);
  error = $state('');
  /** The scrolling feed, bound by the chat template. */
  feed = $state<HTMLElement>();
  // Incremented whenever the open conversation changes; late replies compare it.
  #epoch = 0;
  #request: AbortController | undefined;
  #initialized = false;

  conversations = new Conversations();
  documents = new Documents(() => this.save());
  lookup = new LookupController({
    changed: () => this.save(),
    error: message => { this.error = message; },
    keepScroll: async update => {
      const top = this.feed?.scrollTop ?? 0;
      update();
      await tick();
      if (this.feed) this.feed.scrollTop = top;
    },
  });
  services = new Services({
    epoch: () => this.#epoch,
    messageCount: () => this.messages.length,
    busy: () => this.busy,
    formShown: async profile => {
      if (!this.messages.length) this.messages = [...formContext[profile]];
      this.save();
      await this.scrollToLatest();
    },
    formChanged: () => this.save(),
    contentShown: () => { void this.scrollToLatest(); },
    formSubmitted: (note, lookupId) => {
      this.messages = [...this.messages, { role: 'user', content: 'I submitted the form.' }, { role: 'assistant', content: note }];
      this.services.resultAnchor = this.messages.length;
      this.save();
      if (lookupId) void this.#openLookup(lookupId, this.#epoch, this.messages.length);
      void this.scrollToLatest();
    },
  });

  get started() { return this.messages.length > 0 || !!this.lookup.current || this.lookup.earlier.length > 0 || this.services.content.length > 0; }

  /** Loads saved chats from the server; the returned cleanup cancels open requests. */
  start() {
    const { conversations } = this;
    try { purgeStoredChats(localStorage); } catch {}
    let wanted: string | null = null;
    try { wanted = loadActiveChatId(localStorage); } catch {}
    this.#initialized = true;
    const epoch = this.#epoch;
    // The open chat is reopened only after the server copy is loaded, so a send before then cannot overwrite it with a partial chat.
    void conversations.sync(() => {
      const active = wanted ? conversations.find(wanted) : undefined;
      if (active && !this.busy && epoch === this.#epoch && !this.messages.length) {
        conversations.activeId = active.id;
        this.#restore(active);
        void this.scrollToLatest();
      }
    });
    this.documents.load();

    return () => {
      this.#request?.abort();
      this.services.abort();
      this.lookup.clear(false);
    };
  }

  save() {
    if (!this.#initialized) return;
    const { conversations, documents, lookup, services } = this;
    const messages = this.messages.at(-1)?.role === 'user' ? this.messages.slice(0, -1) : this.messages;
    if (messages.length || lookup.current || lookup.earlier.length || savableSurface(services.form) || documents.selected.length) {
      conversations.save({ id: conversations.activeId, messages, lookup: saveLookups(lookup.earlier, lookup.current && { ...lookup.current, anchor: lookup.anchor }), a2ui: savableSurface(services.form), documentIds: documents.selected, updatedAt: Date.now() });
    }
    conversations.persist();
  }

  async send(text = this.input) {
    const content = text.trim();
    if (!content || this.busy) return;
    const previous = this.messages;
    const epoch = this.#epoch;
    this.messages = [...previous, { role: 'user', content }];
    this.input = ''; this.error = ''; this.busy = true;
    this.#request = new AbortController();
    void this.scrollToLatest();
    try {
      const result = await api<ChatReply>('/api/chat', {
        method: 'POST', headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ messages: this.messages.slice(-21), documentIds: this.documents.selected.slice(0, 3), language: preferences.language, chatId: this.conversations.activeId }),
        signal: this.#request.signal,
      });
      if (epoch !== this.#epoch) {
        if (result.jobId) void deleteLookup(result.jobId).catch(() => {});
        return;
      }
      this.messages = [...this.messages, { role: 'assistant', content: result.message }];
      const surface = Array.isArray(result.a2ui) ? result.a2ui : undefined;
      const reply = this.messages.length - 1;
      // Whatever the host refuses (a form, an update, a card it does not show), the reply's "below" must not point at nothing.
      if (surface && await this.services.accept(surface, this.messages.length) === 'rejected') {
        console.warn('a2ui: surface dropped by the policy layer', { surfaceId: surfaceIdOf(surface), messages: surface.length });
        this.messages = this.messages.map((message, i) => i === reply ? { ...message, content: 'I could not display that form safely. Please try again, or use the official website.' } : message);
      }
      if (epoch !== this.#epoch) return;
      this.save();
      if (result.jobId) await this.#openLookup(result.jobId, epoch, this.messages.length);
    } catch (err) {
      if (epoch !== this.#epoch) return;
      this.messages = previous; this.input = content;
      this.error = err instanceof Error ? err.message : 'Unable to send your message.';
    } finally { if (epoch === this.#epoch) { this.busy = false; void this.scrollToLatest(); } }
  }

  async submitExamLookup(data: { exam: string; year: string; indexNumber: string }) {
    if (this.busy) return;
    const epoch = this.#epoch;
    const form = this.services.form;
    const before = this.lookup.current?.id;
    await this.lookup.start(data, () => epoch === this.#epoch, this.messages.length);
    if (epoch === this.#epoch && this.lookup.current && this.lookup.current.id !== before) this.submittedForm = form;
  }

  dismissLookup() { this.lookup.clear(); this.save(); }

  dismissEarlierLookup(id: string) { this.lookup.removeEarlier(id); this.save(); }

  newChat() {
    this.save();
    this.#switchTo(crypto.randomUUID());
    this.conversations.persist();
  }

  openChat(chat: SavedChat) {
    if (chat.id === this.conversations.activeId) return;
    this.save();
    this.#switchTo(chat.id);
    this.#restore(chat);
    this.conversations.persist();
    void this.scrollToLatest();
  }

  removeChat(chat: SavedChat) {
    if (chat.lookup) void deleteLookup(chat.lookup.id).catch(() => {});
    if (chat.id === this.conversations.activeId) this.#switchTo(crypto.randomUUID());
    this.conversations.remove(chat);
    this.conversations.persist();
  }

  async scrollToLatest() {
    if (this.messages.length) await renderer.load();
    await tick();
    this.feed?.scrollTo({ top: this.feed.scrollHeight, behavior: window.matchMedia('(prefers-reduced-motion: reduce)').matches ? 'instant' : 'smooth' });
  }

  #switchTo(id: string) {
    this.#epoch++;
    this.#request?.abort();
    this.lookup.reset();
    this.lookup.busy = false;
    this.services.reset();
    this.submittedForm = null;
    this.conversations.activeId = id;
    this.documents.selected = [];
    this.resolved = {};
    this.messages = []; this.input = ''; this.error = ''; this.busy = false;
  }

  #restore(chat: SavedChat | undefined) {
    if (!chat) return;
    this.messages = chat.messages;
    void this.#resolveOwn(chat.id, chat.messages);
    this.services.form = chat.a2ui ?? [];
    this.documents.selected = chat.documentIds ?? [];
    if (chat.lookup) this.lookup.show(chat.lookup);
    this.submittedForm = chat.lookup ? this.services.form : null;
  }

  /** Fetches the person's own values for placeholders in their messages. A failure leaves lock chips. */
  async #resolveOwn(chatId: string, messages: Message[]) {
    const handles = ownHandles(messages);
    if (!handles.length) return;
    const epoch = this.#epoch;
    try {
      const values = await resolveSensitiveValues(chatId, handles);
      if (epoch === this.#epoch) this.resolved = values;
    } catch { /* the lock chips stay */ }
  }

  async #openLookup(id: string, epoch: number, anchor: number) {
    try {
      const item = await getLookup(id);
      if (epoch === this.#epoch) this.lookup.show(item, anchor);
      else void deleteLookup(id).catch(() => {});
    } catch (err) {
      if (epoch === this.#epoch) this.lookup.show({ id, status: 'failed', message: err instanceof Error ? err.message : 'Unable to load this lookup. Start a new lookup and try again.' }, anchor);
    }
  }
}
