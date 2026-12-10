<script lang="ts">
  import Avatar from '../atoms/Avatar.svelte';
  import FileCard from './FileCard.svelte';
  import type { Message } from '../../lib/api';
  import { renderer } from '../../lib/content/renderer.svelte';
  import { hidePlaceholders, userSegments } from '../../lib/chat/placeholders.ts';
  import type { Resolved } from '../../lib/chat/placeholders.ts';
  import { t } from '../../lib/preferences/preferences.svelte';

  let { message, resolved = {} }: { message: Message; resolved?: Resolved } = $props();
  const assistant = $derived(message.role === 'assistant');
  // Placeholders in assistant text show as lock chips; only the person's own messages show their values.
  const shown = $derived(assistant ? hidePlaceholders(message.content) : message.content);
  const html = $derived(assistant ? renderer.parser?.renderMarkdown(shown) : undefined);
  const files = $derived(assistant ? renderer.parser?.extractResourceFiles(shown) ?? [] : []);
  const segments = $derived(assistant ? [] : userSegments(message.content, resolved));
</script>

<article class:user-message={!assistant} class="message">
  {#if assistant}<Avatar />{/if}
  <div>
    <span class="message-label">{assistant ? 'Gov AI' : t('You')}</span>
    {#if html !== undefined}
      <!-- The renderer disables raw HTML, images and unsafe link protocols. -->
      <div class="markdown">{@html html}</div>
      {#if files.length}<div class="message-file-cards" role="group" aria-label={t('Files mentioned in this response')}>{#each files as file (file.url)}<FileCard {file} />{/each}</div>{/if}
    {:else}
      <p>{#each segments as segment}{#if 'chip' in segment}<span class="value-chip" role="img" aria-label={t('Hidden value')}>{segment.chip}</span>{:else}{segment.text}{/if}{/each}</p>
    {/if}
  </div>
</article>
