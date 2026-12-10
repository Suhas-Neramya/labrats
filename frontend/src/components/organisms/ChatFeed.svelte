<script lang="ts">
  import ThinkingDots from '../atoms/ThinkingDots.svelte';
  import ChatMessage from '../molecules/ChatMessage.svelte';
  import Welcome from '../molecules/Welcome.svelte';
  import A2UI from './A2UI.svelte';
  import DoenetsCard from './DoenetsCard.svelte';
  import LookupCard from './LookupCard.svelte';
  import { cardsAfter, cardsAtEnd, formVisible, lookupSlot } from '../../lib/chat/placement.ts';
  import { surfaceIdOf } from '../../lib/a2ui/parser.ts';
  import type { Lookup } from '../../lib/api/types.ts';
  import type { ChatSession } from '../../lib/chat/session.svelte';
  import { preferences, t } from '../../lib/preferences/preferences.svelte';

  let { session }: { session: ChatSession } = $props();
  const services = $derived(session.services);
  const cards = $derived([...session.lookup.earlier, ...(session.lookup.current ? [{ ...session.lookup.current, anchor: session.lookup.anchor }] : [])]);
  const count = $derived(session.messages.length);
  const formShown = $derived(services.form.length > 0 && formVisible(!!session.submittedForm && surfaceIdOf(session.submittedForm) === surfaceIdOf(services.form) && !!session.lookup.current, session.lookup.current?.status));
  const at = (anchor: number, index: number) => lookupSlot(anchor, count) === index + 1 && index + 1 < count;
  const atEnd = (anchor: number) => lookupSlot(anchor, count) >= count;
</script>

{#snippet generatedCards(show: (anchor: number) => boolean)}
  {#each services.revealed.filter(item => show(item.anchor)) as item (surfaceIdOf(item.messages))}<A2UI messages={item.messages} language={preferences.language} />{/each}
  {#if services.result.length && show(services.resultAnchor)}<A2UI messages={services.result} language={preferences.language} />{/if}
{/snippet}

{#snippet lookupCard(item: Lookup)}
  <LookupCard lookup={session.lookup} {item} ondismiss={() => item.id === session.lookup.current?.id ? session.dismissLookup() : session.dismissEarlierLookup(item.id)} />
{/snippet}

<div class="chat-scroll" bind:this={session.feed}>
  {#if services.busy && !services.form.length}<ThinkingDots label={t('Loading government services…')} />{/if}
  {#if session.messages.length === 0}
    <Welcome disabled={session.busy} onselect={(text) => void session.send(text)} />
  {:else}
    <div role="log" aria-label={t('Conversation')} aria-live="polite" aria-relevant="additions" class="messages">
      {#each session.messages as message, index}<ChatMessage {message} resolved={session.resolved} />{#each cardsAfter(cards, index, count) as item (item.id)}{@render lookupCard(item)}{/each}{@render generatedCards(anchor => at(anchor, index))}{/each}
    </div>
  {/if}
  {#each cardsAtEnd(cards, count) as item (item.id)}{@render lookupCard(item)}{/each}
  {#each services.content as content (content.section)}<DoenetsCard {content} />{/each}
  {#if services.error}<p class="error" role="alert">{t(services.error)}</p>{/if}
  {#if services.notice}<p class="service-notice" role="status">{t(services.notice)}</p>{/if}
  {@render generatedCards(atEnd)}
  {#if formShown}<A2UI messages={services.form} updates={services.formUpdates} language={preferences.language} onsubmit={(data) => session.submitExamLookup(data)} onprepare={(data) => services.prepareExam(data)} onservice={(data) => services.read(data)} onform={(event, values) => services.submitGeneratedForm(event, values)} busy={services.busy} />{/if}
  {#if session.busy}<ThinkingDots label={t('Thinking…')} />{/if}
</div>
