<script lang="ts">
  import type { ResourceFile } from '../../lib/content/resourceFiles';
  import { resourceFileEndpoint } from '../../lib/content/resourceFiles';

  let { file, title = file.title }: { file: ResourceFile; title?: string } = $props();
  let previewOpen = $state(false);

  const previewUrl = $derived(resourceFileEndpoint(file));
  const downloadUrl = $derived(resourceFileEndpoint(file, true));
  const fileType = $derived(file.extension.toUpperCase());
</script>

<section class="file-card" aria-label={`${title} file`}>
  <div class="file-card-icon" aria-hidden="true">{fileType === 'PDF' ? 'PDF' : 'FILE'}</div>
  <div class="file-card-details">
    <strong class="file-card-title">{title}</strong>
    <span class="file-card-meta">{fileType} · {file.filename}</span>
  </div>
  <div class="file-card-actions">
    {#if file.extension === 'pdf'}
      <button type="button" class="file-card-button" aria-expanded={previewOpen} onclick={() => { previewOpen = !previewOpen; }}>{previewOpen ? 'Close preview' : 'Preview'}</button>
    {/if}
    <a class="file-card-button file-card-download" href={downloadUrl}>Download</a>
  </div>
  {#if previewOpen && file.extension === 'pdf'}
    <div class="file-card-preview">
      <div class="file-card-preview-heading"><strong>{title}</strong><button type="button" aria-label="Close PDF preview" onclick={() => { previewOpen = false; }}>Close</button></div>
      <iframe src={previewUrl} title={`PDF preview: ${title}`} loading="lazy"></iframe>
      <p class="file-card-fallback">If the PDF does not appear here, <a href={downloadUrl}>download {file.filename}</a> to open it.</p>
    </div>
  {/if}
</section>
