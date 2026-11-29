<script lang="ts">
  import Avatar from '../atoms/Avatar.svelte';
  import FileCard from './FileCard.svelte';
  import type { Message } from '../../lib/api';
  import { extractResourceFiles } from '../../lib/content/extractResourceFiles';
  import { renderMarkdown } from '../../lib/content/markdown';
  import { t } from '../../lib/preferences/preferences.svelte';

  let { message }: { message: Message } = $props();
  const assistant = $derived(message.role === 'assistant');
  const files = $derived(assistant ? extractResourceFiles(message.content) : []);
</script>

<article class:user-message={!assistant} class="message">
  {#if assistant}<Avatar />{/if}
  <div>
    <span class="message-label">{assistant ? 'Gov AI' : t('You')}</span>
    {#if assistant}
      <div class="markdown">{@html renderMarkdown(message.content)}</div>
      {#if files.length}<div class="message-file-cards" role="group" aria-label={t('Files mentioned in this response')}>{#each files as file (file.url)}<FileCard {file} />{/each}</div>{/if}
    {:else}
      <p>{message.content}</p>
    {/if}
  </div>
</article>
