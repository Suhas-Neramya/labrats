<script lang="ts">
  import { onMount, tick } from 'svelte';
  import { api, APIError, completeCaptcha, deleteLookup, getLookup, getVerification, scalePoint, sendLookupInput } from './lib/api';
  import type { Lookup, LookupInput, Message, VerificationImage } from './lib/api';
  import { registerExamTools } from './lib/webmcp';
  import type { ModelContext } from './lib/webmcp';
  import { chatTitle, loadHistory, saveHistory } from './lib/history';
  import type { SavedChat } from './lib/history';
  import NativeCaptcha from './lib/NativeCaptcha.svelte';
  import { renderMarkdown } from './lib/markdown';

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
  let cacheError = $state('');
  let cacheReady = false;
  let verificationRequestId = 0;
  let feed: HTMLDivElement;
  let activeRequest: AbortController | undefined;
  let lookupRequest: AbortController | undefined;
  let lookupEpoch = 0;
  let pollTimer: ReturnType<typeof setTimeout> | undefined;
  let pollEpoch = 0;
  let pollWake: (() => void) | undefined;

  const suggestions = ['How can I check A/L results?', 'What do I need to look up O/L results?', 'Check Grade 5 Scholarship results'];

  onMount(() => {
    try {
      const saved = loadHistory(localStorage);
      if (saved) {
        chats = saved.chats;
        activeChatId = saved.activeId;
        const current = chats.find(chat => chat.id === activeChatId);
        messages = current?.messages ?? [];
        if (current?.lookup) addLookup(current.lookup);
        void scrollToLatest();
      }
      cacheReady = true;
    } catch { cacheError = 'Saved chats could not be loaded. This conversation will not overwrite your saved history.'; }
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
    }).catch(() => { controller.abort(); });
    return () => {
      controller.abort();
      activeRequest?.abort();
      cleanupLookup(false);
    };
  });

  function cacheCurrent() {
    if (!cacheReady) return;
    const savedMessages = messages.at(-1)?.role === 'user' ? messages.slice(0, -1) : messages;
    if (savedMessages.length || lookup) {
      const chat: SavedChat = { id: activeChatId, messages: savedMessages, lookup, updatedAt: Date.now() };
      chats = [chat, ...chats.filter(item => item.id !== activeChatId)];
    }
    persistHistory();
  }

  function persistHistory() {
    if (!cacheReady) return;
    try { saveHistory(localStorage, { activeId: activeChatId, chats }); cacheError = ''; }
    catch { cacheError = 'Chats are available in this tab, but browser storage is full or unavailable. Recent changes could not be saved.'; }
  }

  async function scrollToLatest() {
    await tick();
    feed?.scrollTo({ top: feed.scrollHeight, behavior: 'smooth' });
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
      const result = await api<{ message: string; mode: string; lookupId?: string }>('/api/chat', {
        method: 'POST', headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ messages: messages.slice(-21) }),
        signal: AbortSignal.any([activeRequest.signal, AbortSignal.timeout(50_000)]),
      });
      if (epoch !== chatEpoch) {
        if (result.lookupId) void deleteLookup(result.lookupId).catch(() => {});
        return;
      }
      messages = [...messages, { role: 'assistant', content: result.message }];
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
    cleanupLookup(false);
    activeChatId = crypto.randomUUID();
    messages = []; input = ''; error = ''; busy = false;
    inputBusy = false;
    historyOpen = false;
    persistHistory();
  }

  function openChat(chat: SavedChat) {
    if (chat.id === activeChatId) { historyOpen = false; return; }
    cacheCurrent();
    chatEpoch++;
    activeRequest?.abort();
    cleanupLookup(false);
    activeChatId = chat.id;
    messages = chat.messages; input = ''; error = ''; busy = false; inputBusy = false;
    if (chat.lookup) addLookup(chat.lookup);
    historyOpen = false;
    persistHistory();
    void scrollToLatest();
  }

  function removeChat(chat: SavedChat) {
    if (chat.lookup) void deleteLookup(chat.lookup.id).catch(() => {});
    if (chat.id === activeChatId) {
      chatEpoch++; activeRequest?.abort(); cleanupLookup(false);
      activeChatId = crypto.randomUUID(); messages = []; input = ''; error = ''; busy = false; inputBusy = false;
    }
    chats = chats.filter(item => item.id !== chat.id);
    persistHistory();
  }

  function submit(event: SubmitEvent) { event.preventDefault(); void send(); }
</script>

<svelte:head><title>Gov AI · Examination results</title><meta name="description" content="Chat with Gov AI about Sri Lankan examination results." /></svelte:head>

<main class="app-shell">
  {#if historyOpen}<button class="sidebar-backdrop" aria-label="Close chat history" onclick={() => { historyOpen = false; }}></button>{/if}
  <aside class="sidebar" class:open={historyOpen} aria-label="Chat history">
    <div class="sidebar-heading"><a class="brand" href="/" aria-label="GOVAI home">GOVAI</a><button class="mobile-menu icon-button" aria-label="Close chat history" onclick={() => { historyOpen = false; }}><svg viewBox="0 0 24 24" aria-hidden="true"><path d="m6 6 12 12M18 6 6 18" /></svg></button></div>
    <button class="new-chat" onclick={newChat}><svg viewBox="0 0 24 24" aria-hidden="true"><path d="m14 5 5 5M5 19l4-1L20 7a2.1 2.1 0 0 0-3-3L6 15l-1 4Z" /></svg><span>New chat</span></button>
    <p class="history-label">Recent</p>
    <nav class="history-menu" aria-label="Saved conversations">
      {#if chats.length === 0}<p class="history-empty">Your conversations will appear here.</p>{/if}
      {#each chats as chat (chat.id)}
        <div class="history-row" class:active={chat.id === activeChatId}>
          <button class="history-chat" aria-current={chat.id === activeChatId ? 'true' : undefined} onclick={() => openChat(chat)}>{chatTitle(chat)}</button>
          <button class="history-delete" aria-label={`Delete chat: ${chatTitle(chat)}`} onclick={() => removeChat(chat)}>×</button>
        </div>
      {/each}
    </nav>
    <div class="sidebar-footer"><span class="device-dot" aria-hidden="true"></span><span>Saved on this device</span></div>
  </aside>
  <div class="workspace" class:has-chat={messages.length > 0 || !!lookup}>
    <header class="topbar"><button class="mobile-menu icon-button" aria-label="Open chat history" aria-expanded={historyOpen} onclick={() => { historyOpen = true; }}><svg viewBox="0 0 24 24" aria-hidden="true"><path d="M4 6h16M4 12h16M4 18h16" /></svg></button><span class="mobile-brand">GOVAI</span></header>
  <section class="chat-column" class:is-empty={messages.length === 0 && !lookup} aria-label="Examination results assistant">
    <div class="chat-scroll" bind:this={feed}>
      {#if messages.length === 0}
        <div class="welcome"><h1>Where should we start?</h1></div>
        <div class="suggestions">{#each suggestions as suggestion, i}<button onclick={() => send(suggestion)} disabled={busy}><svg viewBox="0 0 24 24" aria-hidden="true">{#if i === 0}<path d="M8 3h8l4 4v14H4V3h4Zm6 0v6h6M8 13h8M8 17h5" />{:else if i === 1}<circle cx="11" cy="10" r="6" /><path d="m16 15 5 5M8 10h6M11 7v6" />{:else}<path d="m3 9 9-5 9 5-9 5-9-5Zm4 3v5c3 3 7 3 10 0v-5M21 9v8" />{/if}</svg><span>{suggestion}</span></button>{/each}</div>
      {:else}
        <div role="log" aria-label="Conversation" aria-live="polite" aria-relevant="additions" class="messages">
          {#each messages as message}<article class:user-message={message.role === 'user'} class="message"><span class="message-avatar" aria-hidden="true">{message.role === 'user' ? 'You' : '✳'}</span><div><span class="message-label">{message.role === 'user' ? 'You' : 'Gov AI'}</span>{#if message.role === 'assistant'}<div class="markdown">{@html renderMarkdown(message.content)}</div>{:else}<p>{message.content}</p>{/if}</div></article>{/each}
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
      {#if busy}<p class="thinking" role="status"><span></span> Thinking…</p>{/if}
    </div>
    <div class="composer-area">
      {#if cacheError}<p class="cache-notice" role="status">{cacheError}</p>{/if}
      {#if error}<p class="error" role="alert">{error}</p>{/if}
      <form class="composer" onsubmit={submit}>
        <label class="sr-only" for="message">Your message</label><textarea id="message" bind:value={input} maxlength="8000" rows="1" placeholder="Ask GOVAI" disabled={busy} onkeydown={(event) => { if (event.key === 'Enter' && !event.shiftKey && !event.isComposing) { event.preventDefault(); void send(); } }}></textarea>
        <button class="send-button" disabled={busy || !input.trim()} type="submit" aria-label="Send message"><svg viewBox="0 0 24 24" aria-hidden="true"><path d="m5 12 7-7 7 7M12 5v15" /></svg></button>
      </form>
      <p class="privacy-note">Your chat is sent to the configured AI provider. Lookup details go to the official results site. Chats and results are saved in this browser. Delete them from Chats. Never share passwords or one-time codes.</p>
    </div>
  </section>
  </div>
</main>
