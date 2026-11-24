<script lang="ts">
  import { onMount, tick } from 'svelte';
  import { api, APIError, completeCaptcha, deleteLookup, deleteDocument, getLookup, getVerification, listDocuments, readDoenetsContent, requestDoenetsForm, requestExamLookupForm, scalePoint, sendLookupInput, startLookup, uploadDocument } from './lib/api';
  import type { Document as SavedDocument, Lookup, LookupInput, Message, VerificationImage } from './lib/api';
  import { registerExamTools } from './lib/webmcp';
  import type { ModelContext } from './lib/webmcp';
  import { chatTitle, loadHistory, mergeChats, saveHistory } from './lib/history';
  import type { SavedChat } from './lib/history';
  import NativeCaptcha from './lib/NativeCaptcha.svelte';
  import { renderMarkdown } from './lib/markdown';
  import A2UI from './lib/A2UI.svelte';
  import Credentials from './lib/Credentials.svelte';
  import { parseA2UI } from './lib/a2ui';
  import type { A2UIMessage } from './lib/a2ui';
  import DoenetsCard from './lib/DoenetsCard.svelte';
  import FileCard from './lib/FileCard.svelte';
  import { extractResourceFiles } from './lib/resourceFiles';
  import type { DoenetsContent } from './lib/api';

  let themePreference = $state('system');
  let messages = $state<Message[]>([]);
  let input = $state('');
  let busy = $state(false);
  let chatEpoch = 0;
  let error = $state('');
  let lookup = $state<Lookup | null>(null);
  let verification = $state<VerificationImage | null>(null);
  let verificationText = $state('');
  let inputBusy = $state(false);
  let chats = $state<SavedChat[]>([]);
  let activeChatId = $state<string>(crypto.randomUUID());
  let historyOpen = $state(false);
  let sidebarCollapsed = $state(false);
  let cacheError = $state('');
  let serverError = $state('');
  const chatWrites = new Map<string, Promise<void>>();
  const deletedChats = new Set<string>();
  let a2uiMessages = $state<A2UIMessage[]>([]);
  let doenetsContent = $state<DoenetsContent[]>([]);
  let documents = $state<SavedDocument[]>([]);
  let selectedDocumentIds = $state<string[]>([]);
  let documentError = $state('');
  let protectedSettingsOpen = $state(false);
  let serviceBusy = $state(false);
  let serviceError = $state('');
  let cacheReady = false;
  let verificationRequestId = 0;
  let feed: HTMLDivElement;
  let activeRequest: AbortController | undefined;
  let activeServiceRequest: AbortController | undefined;
  let lookupRequest: AbortController | undefined;
  let lookupEpoch = 0;
  let pollTimer: ReturnType<typeof setTimeout> | undefined;
  let pollEpoch = 0;
  let pollWake: (() => void) | undefined;

  const suggestions = ['How can I check A/L results?', 'What do I need to look up O/L results?', 'Check Grade 5 Scholarship results'];

  onMount(() => {
    themePreference = document.documentElement.dataset.themePreference ?? 'system';
    const colorScheme = window.matchMedia('(prefers-color-scheme: dark)');
    const updateSystemTheme = () => applyTheme();
    colorScheme.addEventListener('change', updateSystemTheme);
    applyTheme();
    try {
      const saved = loadHistory(localStorage);
      if (saved) {
        chats = saved.chats;
        activeChatId = saved.activeId;
        const current = chats.find(chat => chat.id === activeChatId);
        messages = current?.messages ?? [];
        if (current?.lookup) addLookup(current.lookup);
        a2uiMessages = current?.a2ui ?? [];
        selectedDocumentIds = current?.documentIds ?? [];
        void scrollToLatest();
      }
      cacheReady = true;
      void syncServerChats();
    } catch { cacheError = 'Saved chats could not be loaded. This conversation will not overwrite your saved history.'; }
    void listDocuments().then(result => { documents = result.map(({ text: _text, ...metadata }) => metadata); }).catch(() => { documentError = 'Saved documents could not be loaded.'; });
    const controller = new AbortController();
    const context = (document as Document & { modelContext?: ModelContext }).modelContext
      ?? (navigator as Navigator & { modelContext?: ModelContext }).modelContext;
    void registerExamTools(context, controller.signal, (item) => {
      if (busy) {
        void deleteLookup(item.id).catch(() => {});
        throw new Error('Wait for the current chat response before starting another lookup.');
      }
      addLookup(item);
      messages = [...messages,
        { role: 'user', content: 'Start the examination lookup requested through the browser tool.' },
        { role: 'assistant', content: item.message },
      ];
      cacheCurrent();
      void scrollToLatest();
    }, (content) => {
      showDoenetsContent(content);
    }, (form) => {
      void addA2UIForm(form);
    }).catch(() => { controller.abort(); });
    return () => {
      colorScheme.removeEventListener('change', updateSystemTheme);
      controller.abort();
      activeRequest?.abort();
      activeServiceRequest?.abort();
      cleanupLookup(false);
    };
  });

  function applyTheme() {
    const dark = themePreference === 'dark' || (themePreference === 'system' && window.matchMedia('(prefers-color-scheme: dark)').matches);
    document.documentElement.dataset.theme = dark ? 'dark' : 'light';
    document.documentElement.dataset.themePreference = themePreference;
    document.querySelector('meta[name="theme-color"]')?.setAttribute('content', dark ? '#101010' : '#faf9fa');
  }

  function changeTheme(preference: 'system' | 'light' | 'dark') {
    themePreference = preference;
    applyTheme();
    try { localStorage.setItem('govai-theme', themePreference); } catch {}
  }

  function cacheCurrent() {
    if (!cacheReady) return;
    const savedMessages = messages.at(-1)?.role === 'user' ? messages.slice(0, -1) : messages;
    if (savedMessages.length || lookup || a2uiMessages.length || selectedDocumentIds.length) {
      const chat: SavedChat = { id: activeChatId, messages: savedMessages, lookup, a2ui: a2uiMessages.length ? a2uiMessages : undefined, documentIds: selectedDocumentIds, updatedAt: Date.now() };
      chats = [chat, ...chats.filter(item => item.id !== activeChatId)];
      void saveServerChat(chat);
    }
    persistHistory();
  }

  async function saveServerChat(chat: SavedChat) {
    if (!chat.messages.length || deletedChats.has(chat.id)) return;
    const previous = chatWrites.get(chat.id) ?? Promise.resolve();
    const write = previous.then(async () => {
      if (deletedChats.has(chat.id)) return;
      try {
        await api<void>(`/api/chats/${encodeURIComponent(chat.id)}`, { method: 'PUT', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(chat) });
        serverError = '';
      } catch { serverError = 'Server chat sync is unavailable; the browser backup remains available.'; }
    });
    chatWrites.set(chat.id, write);
    await write;
    if (chatWrites.get(chat.id) === write) chatWrites.delete(chat.id);
  }

  async function syncServerChats() {
    const epoch = chatEpoch;
    try {
      const serverChats = await api<SavedChat[]>('/api/chats');
      const remote = serverChats.filter(chat => !deletedChats.has(chat.id));
      const merged = mergeChats(chats, remote);
      for (const local of chats) {
        const server = remote.find(chat => chat.id === local.id);
        if (!server || local.updatedAt > server.updatedAt) void saveServerChat(local);
      }
      chats = merged;
      const active = merged.find(chat => chat.id === activeChatId);
      if (active && !busy && epoch === chatEpoch && messages.length === 0) {
        messages = active.messages;
        if (active.lookup) addLookup(active.lookup);
        a2uiMessages = active.a2ui ?? []; selectedDocumentIds = active.documentIds ?? [];
      }
      persistHistory();
    } catch { serverError = 'Server chat history is unavailable; this device backup is still in use.'; }
  }

  function persistHistory() {
    if (!cacheReady) return;
    try { saveHistory(localStorage, { activeId: activeChatId, chats }); cacheError = ''; }
    catch { cacheError = 'Chats are available in this tab, but browser storage is full or unavailable. Recent changes could not be saved.'; }
  }

  async function scrollToLatest() {
    await tick();
    feed?.scrollTo({ top: feed.scrollHeight, behavior: window.matchMedia('(prefers-reduced-motion: reduce)').matches ? 'instant' : 'smooth' });
  }

  function cleanupLookup(remove = true) {
    lookupEpoch++;
    verificationRequestId++;
    lookupRequest?.abort();
    if (pollTimer) clearTimeout(pollTimer);
    pollWake?.();
    const id = lookup?.id;
    lookup = null;
    verification = null;
    if (id && remove) void deleteLookup(id).catch(() => {});
  }

  function addLookup(item: Lookup) {
    if (lookup?.id && lookup.id !== item.id) cleanupLookup();
    lookup = item;
    verification = null;
    const epoch = ++lookupEpoch;
    cacheCurrent();
    if (item.status === 'awaiting_verification' && !item.verification) void loadVerification(item.id, epoch);
    if (item.status === 'loading' || item.status === 'awaiting_verification') void pollLookup(item.id, epoch);
  }

  async function loadVerification(id: string, epoch: number) {
    const requestId = ++verificationRequestId;
    try {
      const image = await getVerification(id);
      if (lookup?.id !== id || lookupEpoch !== epoch || requestId !== verificationRequestId) return;
      if (verification?.image === image.image && verification.viewportId === image.viewportId) return;
      const decoded = new Image();
      decoded.src = `data:image/png;base64,${image.image}`;
      await decoded.decode();
      if (lookup?.id !== id || lookupEpoch !== epoch || requestId !== verificationRequestId) return;
      const scrollTop = feed?.scrollTop ?? 0;
      verification = image;
      await tick();
      if (feed) feed.scrollTop = scrollTop;
    } catch (err) {
      if (lookup?.id === id && lookupEpoch === epoch && requestId === verificationRequestId) error = err instanceof Error ? err.message : 'Unable to show the verification challenge.';
    }
  }

  async function pollLookup(id: string, epoch: number) {
    if (pollEpoch === epoch) return;
    pollEpoch = epoch;
    try {
      while (lookup?.id === id && lookupEpoch === epoch) {
        lookupRequest = new AbortController();
        const item = await getLookup(id, lookupRequest.signal);
        if (lookup?.id !== id || lookupEpoch !== epoch) return;
        if (!inputBusy) {
          const changed = lookup.status !== item.status;
          lookup = item;
          if (changed) cacheCurrent();
          if (item.status === 'complete' || item.status === 'failed') { verification = null; return; }
          if (item.status === 'awaiting_verification') {
            if (item.verification?.type === 'hcaptcha') return;
            await loadVerification(id, epoch);
          }
        }
        await new Promise<void>((resolve) => {
          const wake = () => {
            if (lookupEpoch === epoch) pollWake = undefined;
            resolve();
          };
          pollWake = wake;
          pollTimer = setTimeout(wake, 1500);
        });
      }
    } catch (err) {
      if (lookup?.id === id && lookupEpoch === epoch && !(err instanceof DOMException && err.name === 'AbortError')) {
        lookup = { ...lookup, status: 'failed', message: err instanceof Error ? err.message : 'Unable to check lookup status.' };
        cacheCurrent();
      }
    }
  }

  async function send(text = input) {
    const content = text.trim();
    if (!content || busy) return;
    const previous = messages;
    const epoch = chatEpoch;
    messages = [...messages, { role: 'user', content }];
    input = ''; error = ''; busy = true;
    activeRequest = new AbortController();
    void scrollToLatest();
    try {
      const result = await api<{ message: string; mode: string; lookupId?: string; a2ui?: A2UIMessage[] }>('/api/chat', {
        method: 'POST', headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ messages: messages.slice(-21), documentIds: selectedDocumentIds.slice(0, 3) }),
        signal: AbortSignal.any([activeRequest.signal, AbortSignal.timeout(50_000)]),
      });
      if (epoch !== chatEpoch) {
        if (result.lookupId) void deleteLookup(result.lookupId).catch(() => {});
        return;
      }
      messages = [...messages, { role: 'assistant', content: result.message }];
      if (Array.isArray(result.a2ui)) a2uiMessages = result.a2ui;
      cacheCurrent();
      if (result.lookupId) {
        try {
          const item = await getLookup(result.lookupId);
          if (epoch === chatEpoch) addLookup(item);
          else void deleteLookup(result.lookupId).catch(() => {});
        }
        catch (err) { if (epoch === chatEpoch) addLookup({ id: result.lookupId, status: 'failed', message: err instanceof Error ? err.message : 'Unable to load this lookup. Start a new lookup and try again.' }); }
      }
    } catch (err) {
      if (epoch !== chatEpoch) return;
      messages = previous; input = content;
      error = err instanceof Error ? err.message : 'Unable to send your message.';
    } finally { if (epoch === chatEpoch) { busy = false; void scrollToLatest(); } }
  }

  async function submitExamLookup(data: { exam: string; year: string; indexNumber: string }) {
    if (busy || inputBusy || (lookup && !['complete', 'failed'].includes(lookup.status))) return;
    const epoch = chatEpoch;
    error = ''; inputBusy = true;
    try {
      const item = await startLookup(data.exam as 'al' | 'ol' | 'scholarship', data.year, data.indexNumber);
      if (epoch !== chatEpoch) { void deleteLookup(item.id).catch(() => {}); return; }
      a2uiMessages = []; addLookup(item); cacheCurrent();
    }
    catch (err) { if (epoch === chatEpoch) error = err instanceof Error ? err.message : 'Unable to start the official lookup.'; }
    finally { if (epoch === chatEpoch) inputBusy = false; }
  }

  async function addA2UIForm(form: A2UIMessage[], addContext = false) {
    if (addContext || !messages.length) {
      const profile = parseA2UI(form)?.profile;
      const context: Message[] = profile === 'doenets'
        ? [{ role: 'user', content: 'Show official government services.' }, { role: 'assistant', content: 'Choose a service and language. Search terms stay in this form and are not added to chat.' }]
        : [{ role: 'user', content: 'Show the examination lookup form.' }, { role: 'assistant', content: 'Enter your details in the protected form below.' }];
      messages = [...messages, ...context];
    }
    a2uiMessages = form;
    cacheCurrent();
    await scrollToLatest();
  }

  async function openGovernmentServices() {
    if (busy) return;
    const epoch = chatEpoch;
    activeServiceRequest?.abort();
    const controller = new AbortController();
    activeServiceRequest = controller;
    historyOpen = false;
    protectedSettingsOpen = false;
    serviceBusy = true;
    serviceError = '';
    try {
      const result = await requestDoenetsForm(controller.signal);
      if (epoch !== chatEpoch || controller.signal.aborted) return;
      if (!Array.isArray(result.a2ui)) { serviceError = 'Government services are unavailable right now.'; return; }
      await addA2UIForm(result.a2ui as A2UIMessage[], true);
      serviceError = '';
    } catch (err) {
      if (epoch === chatEpoch && !(err instanceof DOMException && err.name === 'AbortError')) serviceError = err instanceof Error ? err.message : 'Government services are unavailable right now.';
    } finally {
      if (activeServiceRequest === controller) { activeServiceRequest = undefined; serviceBusy = false; }
    }
  }

  async function readDoenetsService(data: { section: string; query: string; language: string }) {
    if (serviceBusy) return;
    const epoch = chatEpoch;
    activeServiceRequest?.abort();
    const controller = new AbortController();
    activeServiceRequest = controller;
    serviceBusy = true;
    serviceError = '';
    try {
      if (data.section === 'examresults') {
        const result = await requestExamLookupForm(controller.signal);
        if (epoch === chatEpoch && !controller.signal.aborted && Array.isArray(result.a2ui)) await addA2UIForm(result.a2ui as A2UIMessage[]);
        else if (epoch === chatEpoch && !controller.signal.aborted) serviceError = 'The protected examination lookup form is unavailable.';
      } else {
        const content = await readDoenetsContent(data.section, data.query, data.language, 8, controller.signal);
        if (epoch === chatEpoch && !controller.signal.aborted) showDoenetsContent(content);
      }
    } catch (err) {
      if (epoch === chatEpoch && !(err instanceof DOMException && err.name === 'AbortError')) serviceError = err instanceof Error ? err.message : 'Official service information could not be retrieved.';
    } finally {
      if (activeServiceRequest === controller) { activeServiceRequest = undefined; serviceBusy = false; }
    }
  }

  function showDoenetsContent(content: DoenetsContent) {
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
    doenetsContent = [bounded, ...doenetsContent.filter(item => item.section !== bounded.section)].slice(0, 3);
    void scrollToLatest();
  }

  async function handleUpload(event: Event) {
    const inputElement = event.currentTarget as HTMLInputElement;
    const files = Array.from(inputElement.files ?? []); inputElement.value = '';
    documentError = '';
    for (const file of files) {
      try {
        const doc = await uploadDocument(file);
        const { text: _text, ...metadata } = doc;
        documents = [metadata, ...documents];
      } catch (err) { documentError = err instanceof Error ? err.message : 'The file could not be extracted. Try a text, PDF, PNG, JPEG, or WebP file under 10 MiB.'; }
    }
    cacheCurrent();
  }

  async function removeDocument(doc: SavedDocument) {
    if (!confirm(`Delete ${doc.name} from your private documents?`)) return;
    try { await deleteDocument(doc.id); documents = documents.filter(item => item.id !== doc.id); selectedDocumentIds = selectedDocumentIds.filter(id => id !== doc.id); cacheCurrent(); }
    catch { documentError = 'This document could not be deleted.'; }
  }

  async function interact(action: LookupInput) {
    if (!lookup || inputBusy) return;
    inputBusy = true; error = '';
    verificationRequestId++;
    const id = lookup.id;
    const epoch = lookupEpoch;
    try {
      const item = await sendLookupInput(id, action);
      if (lookup?.id !== id || lookupEpoch !== epoch) return;
      lookup = item;
      cacheCurrent();
      if (item.status === 'awaiting_verification') await loadVerification(id, lookupEpoch);
      else verification = null;
      if (item.status === 'loading') void pollLookup(id, lookupEpoch);
    } catch (err) { if (lookup?.id === id && lookupEpoch === epoch) error = err instanceof Error ? err.message : 'Unable to send input to the official page.'; }
    finally { if (lookupEpoch === epoch) inputBusy = false; }
  }

  async function submitCaptcha(token: string) {
    if (!lookup) throw new Error('Start a new lookup before verifying.');
    const id = lookup.id;
    const epoch = lookupEpoch;
    error = '';
    let item: Lookup;
    try { item = await completeCaptcha(id, token); }
    catch (failure) {
      if (lookup?.id !== id || lookupEpoch !== epoch) return null;
      if (failure instanceof APIError && failure.status === 404) {
        lookup = { ...lookup, status: 'failed', verification: undefined, message: failure.message };
        cacheCurrent();
        return null;
      }
      throw failure;
    }
    if (lookup?.id !== id || lookupEpoch !== epoch) return null;
    lookup = item;
    cacheCurrent();
    return item.status === 'awaiting_verification' ? item.message : null;
  }

  function clickVerification(event: MouseEvent) {
    if (event.detail === 0) return;
    const image = (event.currentTarget as HTMLButtonElement).querySelector('img')!;
    if (!verification || !lookup) return;
    const { x, y } = scalePoint(event.clientX, event.clientY, image.getBoundingClientRect(), verification);
    void interact({ type: 'click', x, y, viewportId: verification.viewportId });
  }

  async function newChat() {
    cacheCurrent();
    chatEpoch++;
    activeRequest?.abort();
    activeServiceRequest?.abort(); activeServiceRequest = undefined; serviceBusy = false; serviceError = '';
    cleanupLookup(false);
    activeChatId = crypto.randomUUID();
    messages = []; input = ''; error = ''; busy = false;
    a2uiMessages = []; selectedDocumentIds = [];
    doenetsContent = [];
    inputBusy = false;
    historyOpen = false;
    persistHistory();
  }

  function openChat(chat: SavedChat) {
    if (chat.id === activeChatId) { historyOpen = false; return; }
    cacheCurrent();
    chatEpoch++;
    activeRequest?.abort();
    activeServiceRequest?.abort(); activeServiceRequest = undefined; serviceBusy = false; serviceError = '';
    cleanupLookup(false);
    activeChatId = chat.id;
    messages = chat.messages; input = ''; error = ''; busy = false; inputBusy = false;
    a2uiMessages = chat.a2ui ?? []; selectedDocumentIds = chat.documentIds ?? [];
    doenetsContent = [];
    if (chat.lookup) addLookup(chat.lookup);
    historyOpen = false;
    persistHistory();
    void scrollToLatest();
  }

  function removeChat(chat: SavedChat) {
    deletedChats.add(chat.id);
    void (chatWrites.get(chat.id) ?? Promise.resolve()).then(() => api<void>(`/api/chats/${encodeURIComponent(chat.id)}`, { method: 'DELETE' })).catch(() => { serverError = 'The server copy could not be deleted.'; });
    if (chat.lookup) void deleteLookup(chat.lookup.id).catch(() => {});
    if (chat.id === activeChatId) {
      chatEpoch++; activeRequest?.abort(); activeServiceRequest?.abort(); activeServiceRequest = undefined; serviceBusy = false; serviceError = ''; cleanupLookup(false);
      activeChatId = crypto.randomUUID(); messages = []; input = ''; error = ''; busy = false; inputBusy = false;
      a2uiMessages = []; selectedDocumentIds = [];
      doenetsContent = [];
    }
    chats = chats.filter(item => item.id !== chat.id);
    persistHistory();
  }

  function submit(event: SubmitEvent) { event.preventDefault(); void send(); }
</script>

<svelte:head><title>Gov AI · Examination results</title><meta name="description" content="Chat with Gov AI about Sri Lankan examination results." /></svelte:head>

<main class="app-shell">
  {#if historyOpen}<button class="sidebar-backdrop" aria-label="Close chat history" onclick={() => { historyOpen = false; }}></button>{/if}
  <aside class="sidebar" class:collapsed={sidebarCollapsed} class:open={historyOpen} aria-label="Chat history">
    <div class="sidebar-heading"><button class="sidebar-toggle icon-button" type="button" aria-label={sidebarCollapsed ? 'Expand sidebar' : 'Collapse sidebar'} aria-expanded={!sidebarCollapsed} onclick={() => { sidebarCollapsed = !sidebarCollapsed; }}><svg viewBox="0 0 24 24" aria-hidden="true"><rect x="3" y="4" width="18" height="16" rx="3" /><path d="M9 4v16" /></svg></button><a class="brand" href="/" aria-label="GOVAI home">GOV<span class="brand-ai">AI</span></a><button class="mobile-menu icon-button" aria-label="Close chat history" onclick={() => { historyOpen = false; }}><svg viewBox="0 0 24 24" aria-hidden="true"><path d="m6 6 12 12M18 6 6 18" /></svg></button></div>
    <button class="new-chat" aria-label="New chat" title="New chat" onclick={newChat}><svg viewBox="0 0 24 24" aria-hidden="true"><path d="m14 5 5 5M5 19l4-1L20 7a2.1 2.1 0 0 0-3-3L6 15l-1 4Z" /></svg><span>New chat</span></button>
    <div class="sidebar-actions"><button class="sidebar-action" aria-label="Government services" title="Government services" disabled={busy || serviceBusy} onclick={() => { sidebarCollapsed = false; protectedSettingsOpen = false; void openGovernmentServices(); }}><svg viewBox="0 0 24 24" aria-hidden="true"><path d="m3 9 9-6 9 6M4 10h16M6 10v8m6-8v8m6-8v8M3 21h18" /></svg><span>Government services</span></button><button class="sidebar-action" aria-label="Protected credentials" title="Protected credentials" onclick={() => { sidebarCollapsed = false; protectedSettingsOpen = !protectedSettingsOpen; }}><svg viewBox="0 0 24 24" aria-hidden="true"><rect x="5" y="10" width="14" height="11" rx="2" /><path d="M8 10V7a4 4 0 0 1 8 0v3m-4 5v2" /></svg><span>Protected credentials</span></button></div>
    {#if protectedSettingsOpen}<Credentials />{/if}
    <p class="history-label">Recent</p>
    <nav class="history-menu" aria-label="Saved conversations">
      {#if chats.length === 0}<p class="history-empty">Your conversations will appear here.</p>{/if}
      {#each chats as chat (chat.id)}
        <div class="history-row" class:active={chat.id === activeChatId}>
          <button class="history-chat" title={chatTitle(chat)} aria-current={chat.id === activeChatId ? 'true' : undefined} onclick={() => openChat(chat)}><span class="history-title">{chatTitle(chat)}</span></button>
          <button class="history-delete" aria-label={`Delete chat: ${chatTitle(chat)}`} onclick={() => removeChat(chat)}><svg viewBox="0 0 24 24" aria-hidden="true"><path d="m7 7 10 10M17 7 7 17" /></svg></button>
        </div>
      {/each}
    </nav>
    <div class="sidebar-footer"><span class="device-dot" aria-hidden="true"></span><span>Saved to your private session</span></div>
  </aside>
  <div class="workspace" class:has-chat={messages.length > 0 || !!lookup || doenetsContent.length > 0}>
    <header class="topbar"><button class="mobile-menu icon-button" aria-label="Open chat history" aria-expanded={historyOpen} onclick={() => { historyOpen = true; }}><svg viewBox="0 0 24 24" aria-hidden="true"><path d="M4 6h16M4 12h16M4 18h16" /></svg></button><span class="mobile-brand">GOV<span class="brand-ai">AI</span></span><div class="theme-switch" role="group" aria-label="Color theme" style={`--theme-index: ${themePreference === 'light' ? 1 : themePreference === 'dark' ? 2 : 0}`}>
      <span class="theme-switch-indicator" aria-hidden="true"></span>
      <button type="button" aria-label="System theme" title="System theme" aria-pressed={themePreference === 'system'} onclick={() => changeTheme('system')}><svg viewBox="0 0 24 24" aria-hidden="true"><rect x="3" y="4" width="18" height="12" rx="2" /><path d="M8 20h8m-4-4v4" /></svg></button>
      <button type="button" aria-label="Light theme" title="Light theme" aria-pressed={themePreference === 'light'} onclick={() => changeTheme('light')}><svg viewBox="0 0 24 24" aria-hidden="true"><circle cx="12" cy="12" r="4" /><path d="M12 2v2m0 16v2M2 12h2m16 0h2M5 5l1.5 1.5m11 11L19 19M5 19l1.5-1.5m11-11L19 5" /></svg></button>
      <button type="button" aria-label="Dark theme" title="Dark theme" aria-pressed={themePreference === 'dark'} onclick={() => changeTheme('dark')}><svg viewBox="0 0 24 24" aria-hidden="true"><path d="M20.5 13.2A8.5 8.5 0 0 1 10.8 3.5a8.5 8.5 0 1 0 9.7 9.7Z" /></svg></button>
    </div></header>
  <section class="chat-column" class:is-empty={messages.length === 0 && !lookup && doenetsContent.length === 0} aria-label="Examination results assistant">
    <div class="chat-scroll" bind:this={feed}>
      {#if serviceBusy && !a2uiMessages.length}<div class="thinking" role="status"><span class="thinking-dots" aria-hidden="true"><i></i><i></i><i></i></span><span class="sr-only">Loading government services…</span></div>{/if}
      {#if messages.length === 0}
        <div class="welcome"><h1>Where should we start?</h1></div>
        <div class="suggestions">{#each suggestions as suggestion, i}<button style={`--suggestion-index: ${i}`} onclick={() => send(suggestion)} disabled={busy}><svg viewBox="0 0 24 24" aria-hidden="true">{#if i === 0}<path d="M8 3h8l4 4v14H4V3h4Zm6 0v6h6M8 13h8M8 17h5" />{:else if i === 1}<circle cx="11" cy="10" r="6" /><path d="m16 15 5 5M8 10h6M11 7v6" />{:else}<path d="m3 9 9-5 9 5-9 5-9-5Zm4 3v5c3 3 7 3 10 0v-5M21 9v8" />{/if}</svg><span>{suggestion}</span></button>{/each}</div>
      {:else}
        <div role="log" aria-label="Conversation" aria-live="polite" aria-relevant="additions" class="messages">
          {#each messages as message}
            {@const files = message.role === 'assistant' ? extractResourceFiles(message.content) : []}
            <article class:user-message={message.role === 'user'} class="message">
              <span class="message-avatar" aria-hidden="true">{message.role === 'user' ? 'You' : '✳'}</span>
              <div>
                <span class="message-label">{message.role === 'user' ? 'You' : 'Gov AI'}</span>
                {#if message.role === 'assistant'}
                  <div class="markdown">{@html renderMarkdown(message.content)}</div>
                  {#if files.length}<div class="message-file-cards" aria-label="Files mentioned in this response">{#each files as file (file.url)}<FileCard {file} />{/each}</div>{/if}
                {:else}
                  <p>{message.content}</p>
                {/if}
              </div>
            </article>
          {/each}
        </div>
      {/if}
      {#if lookup}
        <section class="lookup-card" class:verification-only={lookup.status === 'awaiting_verification'} aria-live="polite" aria-label="Official results lookup">
          {#if lookup.status !== 'awaiting_verification'}
          <div class="lookup-heading"><span class="assistant-icon" aria-hidden="true">▤</span><div><span class="eyebrow">OFFICIAL RESULTS LOOKUP</span><h2>{lookup.status === 'complete' ? 'Results received' : lookup.status === 'failed' ? 'Lookup needs attention' : 'Opening results lookup'}</h2></div></div>
          <p class="lookup-message">{lookup.message}</p>
          {/if}
          {#if lookup.status === 'awaiting_verification'}
            {#if lookup.verification?.type === 'hcaptcha'}
              {#key lookup.id}<NativeCaptcha siteKey={lookup.verification.siteKey} onverify={submitCaptcha} />{/key}
            {:else}
            {#if verification}<button class="verification-image-button" type="button" aria-label="Click the official verification challenge" onclick={clickVerification} onkeydown={(event) => { if (event.key === 'Enter' || event.key === ' ') { event.preventDefault(); void interact({ type: 'key', key: event.key === ' ' ? 'Space' : 'Enter' }); } }}><img class="verification-image" width={verification.width} height={verification.height} src={`data:image/png;base64,${verification.image}`} alt="Official website verification challenge" /></button>{:else}<p class="verification-loading" role="status">Loading the verification challenge…</p>{/if}
            <details class="verification-keyboard">
              <summary>Keyboard controls</summary>
            <div class="verification-controls">
              <label class="sr-only" for="verification-input">Type into the official verification challenge</label>
              <input id="verification-input" bind:value={verificationText} placeholder="Type here to enter text on the page" onkeydown={(event) => { if (event.key === 'Enter') { event.preventDefault(); void interact({ type: 'key', key: 'Enter' }); } }} />
              <button disabled={inputBusy || !verificationText} onclick={() => { const text = verificationText; verificationText = ''; void interact({ type: 'text', text }); }}>Type</button>
              <button disabled={inputBusy} onclick={() => void interact({ type: 'key', key: 'Enter' })}>Enter</button>
              <button disabled={inputBusy} onclick={() => void interact({ type: 'key', key: 'Tab' })}>Tab</button>
            </div>
            </details>
            {/if}
          {:else if lookup.status === 'complete' && lookup.result}
            <div class="result"><p>{lookup.result.candidateName ?? ''}</p><h3>{lookup.result.exam} · {lookup.result.year}</h3><dl>{#each lookup.result.subjects as subject}<div><dt>{subject.subject}</dt><dd>{subject.grade}</dd></div>{/each}</dl>{#if lookup.result.details}<p class="result-details">{lookup.result.details}</p>{/if}</div>
          {/if}
          {#if lookup.status === 'failed'}<button class="secondary-button" onclick={() => { cleanupLookup(); cacheCurrent(); }}>Dismiss</button>{/if}
        </section>
      {/if}
      {#each doenetsContent as content (content.section)}<DoenetsCard {content} />{/each}
      {#if serviceError}<p class="error" role="alert">{serviceError}</p>{/if}
      {#if a2uiMessages.length}<A2UI messages={a2uiMessages} onsubmit={submitExamLookup} onservice={readDoenetsService} busy={serviceBusy} />{/if}
      {#if busy}<div class="thinking" role="status"><span class="thinking-dots" aria-hidden="true"><i></i><i></i><i></i></span><span class="sr-only">Thinking…</span></div>{/if}
    </div>
    <div class="composer-area">
      {#if cacheError || serverError}<p class="cache-notice" role="status">{cacheError || serverError}</p>{/if}
      {#if error}<p class="error" role="alert">{error}</p>{/if}
      <form class="composer" class:is-busy={busy} onsubmit={submit}>
        <label class="attach-button" title="Upload a document; PDFs and images are sent to AI for extraction"><span aria-hidden="true">＋</span><span class="sr-only">Upload a document; PDFs and images are sent to AI for extraction</span><input type="file" accept="text/plain,application/pdf,image/png,image/jpeg,image/webp" multiple onchange={handleUpload} /></label>
        <label class="sr-only" for="message">Your message</label><textarea id="message" bind:value={input} maxlength="8000" rows="1" placeholder="Ask GOVAI" disabled={busy} onkeydown={(event) => { if (event.key === 'Enter' && !event.shiftKey && !event.isComposing) { event.preventDefault(); void send(); } }}></textarea>
        <button class="send-button" disabled={busy || !input.trim()} type="submit" aria-label="Send message"><svg viewBox="0 0 24 24" aria-hidden="true"><path d="m5 12 7-7 7 7M12 5v15" /></svg></button>
      </form>
      {#if documents.length}<div class="available-documents"><span>Private documents</span>{#each documents as doc (doc.id)}<label class="document-option"><input type="checkbox" checked={selectedDocumentIds.includes(doc.id)} disabled={!selectedDocumentIds.includes(doc.id) && selectedDocumentIds.length >= 3} onchange={(event) => { const checked = (event.currentTarget as HTMLInputElement).checked; selectedDocumentIds = checked ? [...selectedDocumentIds, doc.id] : selectedDocumentIds.filter(id => id !== doc.id); cacheCurrent(); }} /><span>{doc.name}</span><button type="button" aria-label={`Delete ${doc.name}`} onclick={() => removeDocument(doc)}>Delete</button></label>{/each}</div>{/if}
      {#if selectedDocumentIds.length}<div class="selected-documents"><span>Selected documents will be sent to AI:</span>{#each selectedDocumentIds as id (id)}{@const doc = documents.find(item => item.id === id)}{#if doc}<span class="document-chip">{doc.name}<button type="button" aria-label={`Remove ${doc.name} from selection`} onclick={() => { selectedDocumentIds = selectedDocumentIds.filter(value => value !== id); cacheCurrent(); }}>×</button><button type="button" aria-label={`Delete ${doc.name}`} onclick={() => removeDocument(doc)}>Delete</button></span>{/if}{/each}</div>{/if}
      {#if documentError}<p class="error" role="alert">{documentError}</p>{/if}
      <p class="privacy-note">PDFs and images are sent to the configured AI provider when uploaded for extraction. Your chat and selected extracted text are also sent to that provider. Lookup details go directly to the official results site. Index numbers entered in the lookup form are not added to chat. Credential values stay in protected input and are not visible to agents. Never paste secrets into ordinary chat.</p>
    </div>
  </section>
  </div>
</main>
