<script lang="ts">
  import type { DoenetsContent } from '../../lib/api';
  import FileCard from '../molecules/FileCard.svelte';
  import { getTrustedResourceFile } from '../../lib/content/resourceFiles';

  let { content }: { content: DoenetsContent } = $props();

  function officialHref(raw?: string): string | undefined {
    if (!raw) return undefined;
    try {
      const url = new URL(raw);
      const host = url.hostname.toLowerCase();
      const official = ['doenets.lk', 'exams.gov.lk'].some(domain => host === domain || host.endsWith(`.${domain}`));
      return url.protocol === 'https:' && official ? url.href : undefined;
    } catch {
      return undefined;
    }
  }
</script>

<section class="doenets-card" aria-label={`Official information: ${content.section}`}>
  <div class="doenets-card-heading">
    <div><span class="eyebrow">OFFICIAL DoENETS INFORMATION</span><h2>{content.section}</h2></div>
    {#if officialHref(content.source)}<a class="doenets-source" href={officialHref(content.source)} target="_blank" rel="noopener noreferrer">Official source</a>{:else}<span class="doenets-source">{content.source}</span>{/if}
  </div>
  {#if content.notice}<p class="doenets-notice">{content.notice}</p>{/if}
  {#if content.items.length}
    <ul class="doenets-items">
      {#each content.items.slice(0, 8) as item}
        {@const href = officialHref(item.url)}
        {@const file = item.url ? getTrustedResourceFile(item.url, item.title) : undefined}
        <li>
          <h3>{item.title}</h3>
          {#if item.summary}<p>{item.summary}</p>{/if}
          <div class="doenets-item-meta">
            {#if item.publishedAt}<span>{item.publishedAt}</span>{/if}
            {#if file}<FileCard {file} title={item.title} />{:else if href}<a href={href} target="_blank" rel="noopener noreferrer">Open official page</a>{/if}
          </div>
        </li>
      {/each}
    </ul>
  {:else if !content.notice}
    <p class="doenets-notice">No matching public information was returned.</p>
  {/if}
  <p class="doenets-fetched">Retrieved {content.fetchedAt}</p>
</section>
