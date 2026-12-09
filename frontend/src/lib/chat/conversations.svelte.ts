import { api } from '../api/client.ts';
import { mergeChats, saveActiveChatId } from './history.ts';
import type { SavedChat } from './history.ts';

/** Saved conversations: the server holds them; the browser keeps only the id of the open chat. */
export class Conversations {
  list = $state<SavedChat[]>([]);
  activeId = $state<string>(crypto.randomUUID());
  serverError = $state('');
  #writes = new Map<string, Promise<void>>();
  #deleted = new Set<string>();

  find(id: string) { return this.list.find(chat => chat.id === id); }

  /** Remembers which chat is open. No message text is stored in the browser. */
  persist() {
    try { saveActiveChatId(localStorage, this.activeId); } catch { /* best effort */ }
  }

  save(chat: SavedChat) {
    this.list = [chat, ...this.list.filter(item => item.id !== chat.id)];
    void this.#upload(chat);
  }

  remove(chat: SavedChat) {
    this.#deleted.add(chat.id);
    this.list = this.list.filter(item => item.id !== chat.id);
    void (this.#writes.get(chat.id) ?? Promise.resolve())
      .then(() => api<void>(`/api/chats/${encodeURIComponent(chat.id)}`, { method: 'DELETE' }))
      .catch(() => { this.serverError = 'The server copy could not be deleted.'; });
  }

  async sync(onMerged: () => void) {
    try {
      const remote = (await api<SavedChat[]>('/api/chats')).filter(chat => !this.#deleted.has(chat.id));
      const merged = mergeChats(this.list, remote);
      for (const local of this.list) {
        const server = remote.find(chat => chat.id === local.id);
        if (!server || local.updatedAt > server.updatedAt) void this.#upload(local);
      }
      this.list = merged;
      onMerged();
      this.persist();
    } catch { this.serverError = 'Server chat sync is unavailable; chats are not saved on this device.'; }
  }

  async #upload(chat: SavedChat) {
    if (!chat.messages.length || this.#deleted.has(chat.id)) return;
    const previous = this.#writes.get(chat.id) ?? Promise.resolve();
    const write = previous.then(async () => {
      if (this.#deleted.has(chat.id)) return;
      try {
        await api<void>(`/api/chats/${encodeURIComponent(chat.id)}`, { method: 'PUT', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(chat) });
        this.serverError = '';
      } catch { this.serverError = 'Server chat sync is unavailable; chats are not saved on this device.'; }
    });
    this.#writes.set(chat.id, write);
    await write;
    if (this.#writes.get(chat.id) === write) this.#writes.delete(chat.id);
  }
}
