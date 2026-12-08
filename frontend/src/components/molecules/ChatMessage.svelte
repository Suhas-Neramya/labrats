<script lang="ts">
  import Avatar from '../atoms/Avatar.svelte';
  import FileCard from './FileCard.svelte';
  import type { Message } from '../../lib/api';
  import { renderer } from '../../lib/content/renderer.svelte';
  import { t } from '../../lib/preferences/preferences.svelte';

  let { message }: { message: Message } = $props();
  const assistant = $derived(message.role === 'assistant');
  const html = $derived(assistant ? renderer.parser?.renderMarkdown(message.content) : undefined);
  const files = $derived(assistant ? renderer.parser?.extractResourceFiles(message.content) ?? [] : []);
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
      <p>{message.content}</p>
    {/if}
  </div>
</article>
