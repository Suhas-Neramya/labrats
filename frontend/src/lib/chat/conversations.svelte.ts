import { api } from '../api/client.ts';
import { mergeChats, saveHistory } from './history.ts';
import type { SavedChat } from './history.ts';

/** Saved conversations: a browser backup plus ordered writes to the server copy. */
export class Conversations {
  list = $state<SavedChat[]>([]);
  activeId = $state<string>(crypto.randomUUID());
  cacheError = $state('');
  serverError = $state('');
  /** False until storage was read, so unreadable history is never overwritten. */
  storageReady = false;
  #writes = new Map<string, Promise<void>>();
  #deleted = new Set<string>();

  find(id: string) { return this.list.find(chat => chat.id === id); }

  persist() {
    if (!this.storageReady) return;
    try { saveHistory(localStorage, { activeId: this.activeId, chats: this.list }); this.cacheError = ''; }
    catch { this.cacheError = 'Chats are available in this tab, but browser storage is full or unavailable. Recent changes could not be saved.'; }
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
    } catch { this.serverError = 'Server chat history is unavailable; this device backup is still in use.'; }
  }

  async #upload(chat: SavedChat) {
    if (!chat.messages.length || this.#deleted.has(chat.id)) return;
    const previous = this.#writes.get(chat.id) ?? Promise.resolve();
    const write = previous.then(async () => {
      if (this.#deleted.has(chat.id)) return;
      try {
        await api<void>(`/api/chats/${encodeURIComponent(chat.id)}`, { method: 'PUT', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(chat) });
        this.serverError = '';
      } catch { this.serverError = 'Server chat sync is unavailable; the browser backup remains available.'; }
    });
    this.#writes.set(chat.id, write);
    await write;
    if (this.#writes.get(chat.id) === write) this.#writes.delete(chat.id);
  }
}
