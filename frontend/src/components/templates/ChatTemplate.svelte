<script lang="ts">
  import { tick } from 'svelte';
  import ChatFeed from '../organisms/ChatFeed.svelte';
  import Composer from '../organisms/Composer.svelte';
  import Sidebar from '../organisms/Sidebar.svelte';
  import Topbar from '../organisms/Topbar.svelte';
  import type { ChatSession } from '../../lib/chat/session.svelte';
  import { t } from '../../lib/preferences/preferences.svelte';

  let { session }: { session: ChatSession } = $props();
  let historyOpen = $state(false);
  let composer = $state<HTMLFormElement>();
  let previousLayout: boolean | undefined;
  let motion: Animation | undefined;

  // Glide the composer between its centered and docked positions.
  $effect.pre(() => {
    const changed = previousLayout !== undefined && previousLayout !== session.started;
    previousLayout = session.started;
    const form = composer;
    if (!changed || !form) return;
    motion?.cancel();
    if (window.matchMedia('(prefers-reduced-motion: reduce)').matches) return;
    const before = form.getBoundingClientRect().top;
    let superseded = false;
    void tick().then(() => {
      if (superseded) return;
      const y = before - form.getBoundingClientRect().top;
      if (y) motion = form.animate([{ translate: `0 ${y}px` }, { translate: '0 0' }], { duration: 380, easing: 'cubic-bezier(.22, 1, .36, 1)' });
    });
    return () => { superseded = true; };
  });
</script>

<main class="app-shell">
  {#if historyOpen}<button class="sidebar-backdrop" aria-label={t('Close chat history')} onclick={() => { historyOpen = false; }}></button>{/if}
  <Sidebar {session} bind:open={historyOpen} />
  <div class="workspace" class:has-chat={session.started}>
    <Topbar {historyOpen} onmenu={() => { historyOpen = true; }} />
    <div class="colombo-skyline skyline-left" aria-hidden="true"></div>
    <div class="colombo-skyline skyline-right" aria-hidden="true"></div>
    <section class="chat-column" class:is-empty={!session.started} aria-label={t('Examination results assistant')}>
      <ChatFeed {session} />
      <Composer {session} bind:form={composer} />
    </section>
  </div>
</main>
