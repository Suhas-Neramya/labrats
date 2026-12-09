<script lang="ts">
  import ThinkingDots from '../atoms/ThinkingDots.svelte';
  import ChatMessage from '../molecules/ChatMessage.svelte';
  import Welcome from '../molecules/Welcome.svelte';
  import A2UI from './A2UI.svelte';
  import DoenetsCard from './DoenetsCard.svelte';
  import LookupCard from './LookupCard.svelte';
  import { formVisible, lookupSlot } from '../../lib/chat/placement.ts';
  import type { ChatSession } from '../../lib/chat/session.svelte';
  import { preferences, t } from '../../lib/preferences/preferences.svelte';

  let { session }: { session: ChatSession } = $props();
  const services = $derived(session.services);
  const slot = $derived(lookupSlot(session.lookup.anchor, session.messages.length));
</script>

{#snippet lookupCard()}
  <LookupCard lookup={session.lookup} item={session.lookup.current!} ondismiss={() => session.dismissLookup()} />
{/snippet}

<div class="chat-scroll" bind:this={session.feed}>
  {#if services.busy && !services.form.length}<ThinkingDots label={t('Loading government services…')} />{/if}
  {#if session.messages.length === 0}
    <Welcome disabled={session.busy} onselect={(text) => void session.send(text)} />
  {:else}
    <div role="log" aria-label={t('Conversation')} aria-live="polite" aria-relevant="additions" class="messages">
      {#each session.messages as message, index}<ChatMessage {message} />{#if session.lookup.current && slot === index + 1 && slot < session.messages.length}{@render lookupCard()}{/if}{/each}
    </div>
  {/if}
  {#if session.lookup.current && slot >= session.messages.length}{@render lookupCard()}{/if}
  {#each services.content as content (content.section)}<DoenetsCard {content} />{/each}
  {#if services.error}<p class="error" role="alert">{t(services.error)}</p>{/if}
  {#if services.notice}<p class="service-notice" role="status">{t(services.notice)}</p>{/if}
  {#if services.form.length && formVisible(session.submittedForm === services.form && !!session.lookup.current, session.lookup.current?.status)}<A2UI messages={services.form} language={preferences.language} onsubmit={(data) => session.submitExamLookup(data)} onprepare={(data) => services.prepareExam(data)} onservice={(data) => services.read(data)} busy={services.busy} />{/if}
  {#if session.busy}<ThinkingDots label={t('Thinking…')} />{/if}
</div>
