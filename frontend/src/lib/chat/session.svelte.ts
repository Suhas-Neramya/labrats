import { tick } from 'svelte';
import { parseA2UI } from '../a2ui/parser.ts';
import type { A2UIMessage } from '../a2ui/parser.ts';
import { api } from '../api/client.ts';
import { deleteLookup, getLookup } from '../api/lookups.ts';
import type { Message } from '../api/types.ts';
import { renderer } from '../content/renderer.svelte.ts';
import { preferences } from '../preferences/preferences.svelte.ts';
import { registerExamTools } from '../webmcp/index.ts';
import type { ModelContext } from '../webmcp/index.ts';
import { Conversations } from './conversations.svelte.ts';
import { Documents } from './documents.svelte.ts';
import { restoreHistory } from './history.ts';
import type { SavedChat } from './history.ts';
import { LookupController } from './lookup.svelte.ts';
import { saveLookups } from './placement.ts';
import { Services } from './services.svelte.ts';

type ChatReply = { message: string; mode: string; lookupId?: string; a2ui?: A2UIMessage[] };

const formContext: Record<'exam' | 'doenets', Message[]> = {
  doenets: [{ role: 'user', content: 'Show official government services.' }, { role: 'assistant', content: 'Choose a service and language. Search terms stay in this form and are not added to chat.' }],
  exam: [{ role: 'user', content: 'Show the protected form.' }, { role: 'assistant', content: 'The form shows what information is still needed. Enter private details in the protected form below.' }],
};

/** The open conversation; coordinates lookups, services, documents and history. */
export class ChatSession {
  messages = $state<Message[]>([]);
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
    busy: () => this.busy,
    formShown: async profile => {
      if (!this.messages.length) this.messages = [...formContext[profile]];
      this.save();
      await this.scrollToLatest();
    },
    contentShown: () => { void this.scrollToLatest(); },
  });

  get started() { return this.messages.length > 0 || !!this.lookup.current || this.lookup.earlier.length > 0 || this.services.content.length > 0; }

  /** Restores saved state and registers WebMCP tools until the returned cleanup runs. */
  start() {
    const { conversations } = this;
    try {
      const saved = restoreHistory(localStorage);
      if (saved) {
        conversations.list = saved.chats;
        conversations.activeId = saved.activeId;
        this.#restore(conversations.find(saved.activeId));
        void this.scrollToLatest();
      }
      conversations.storageReady = true;
    } catch { conversations.cacheError = 'This device’s chat storage is unavailable. Existing saved history has not been overwritten.'; }
    this.#initialized = true;
    conversations.persist();
    const epoch = this.#epoch;
    void conversations.sync(() => {
      const active = conversations.find(conversations.activeId);
      if (active && !this.busy && epoch === this.#epoch && !this.messages.length) this.#restore(active);
    });
    this.documents.load();

    const controller = new AbortController();
    const context = (document as Document & { modelContext?: ModelContext }).modelContext
      ?? (navigator as Navigator & { modelContext?: ModelContext }).modelContext;
    void registerExamTools(context, controller.signal, content => this.services.showContent(content), form => { void this.services.showForm(form); })
      .catch(() => { controller.abort(); });
    return () => {
      controller.abort();
      this.#request?.abort();
      this.services.abort();
      this.lookup.clear(false);
    };
  }

  save() {
    if (!this.#initialized) return;
    const { conversations, documents, lookup, services } = this;
    const messages = this.messages.at(-1)?.role === 'user' ? this.messages.slice(0, -1) : this.messages;
    if (messages.length || lookup.current || lookup.earlier.length || services.form.length || documents.selected.length) {
      conversations.save({ id: conversations.activeId, messages, lookup: saveLookups(lookup.earlier, lookup.current && { ...lookup.current, anchor: lookup.anchor }), a2ui: services.form.length ? services.form : undefined, documentIds: documents.selected, updatedAt: Date.now() });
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
        body: JSON.stringify({ messages: this.messages.slice(-21), documentIds: this.documents.selected.slice(0, 3), language: preferences.language }),
        signal: this.#request.signal,
      });
      if (epoch !== this.#epoch) {
        if (result.lookupId) void deleteLookup(result.lookupId).catch(() => {});
        return;
      }
      this.messages = [...this.messages, { role: 'assistant', content: result.message }];
      if (Array.isArray(result.a2ui)) {
        const profile = parseA2UI(result.a2ui)?.profile;
        this.services.form = profile === 'exam' || profile === 'doenets' ? result.a2ui : [];
      }
      this.save();
      if (result.lookupId) await this.#openLookup(result.lookupId, epoch, this.messages.length);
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
    this.messages = []; this.input = ''; this.error = ''; this.busy = false;
  }

  #restore(chat: SavedChat | undefined) {
    if (!chat) return;
    this.messages = chat.messages;
    this.services.form = chat.a2ui ?? [];
    this.documents.selected = chat.documentIds ?? [];
    if (chat.lookup) this.lookup.show(chat.lookup);
    this.submittedForm = chat.lookup ? this.services.form : null;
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
