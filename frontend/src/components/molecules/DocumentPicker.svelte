<script lang="ts">
  import type { Documents } from '../../lib/chat/documents.svelte';
  import { t } from '../../lib/preferences/preferences.svelte';

  let { documents }: { documents: Documents } = $props();
</script>

{#if documents.list.length}
  <div class="available-documents">
    <span>{t('Private documents')}</span>
    {#each documents.list as doc (doc.id)}
      {@const checked = documents.selected.includes(doc.id)}
      <label class="document-option"><input type="checkbox" {checked} disabled={!checked && documents.selected.length >= 3} onchange={(event) => documents.select(doc.id, event.currentTarget.checked)} /><span>{doc.name}</span><button type="button" aria-label={`${t('Delete')} ${doc.name}`} onclick={() => documents.remove(doc)}>{t('Delete')}</button></label>
    {/each}
  </div>
{/if}
{#if documents.selected.length}
  <div class="selected-documents">
    <span>{t('Selected documents will be sent to AI:')}</span>
    {#each documents.selected as id (id)}
      {@const doc = documents.list.find(item => item.id === id)}
      {#if doc}<span class="document-chip">{doc.name}<button type="button" aria-label={`${t('Remove from selection')}: ${doc.name}`} onclick={() => documents.select(id, false)}>×</button><button type="button" aria-label={`${t('Delete')} ${doc.name}`} onclick={() => documents.remove(doc)}>{t('Delete')}</button></span>{/if}
    {/each}
  </div>
{/if}
{#if documents.error}<p class="error" role="alert">{t(documents.error)}</p>{/if}
