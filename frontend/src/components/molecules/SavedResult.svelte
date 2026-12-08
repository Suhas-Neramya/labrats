<script lang="ts">
  import type { LookupResult } from '../../lib/api';
  import { t } from '../../lib/preferences/preferences.svelte';

  let { result }: { result: LookupResult } = $props();
</script>

<div class="result">
  <p class="a2ui-result-saved-label">{t('Saved result')}</p>
  <p>{result.candidateName ?? ''}</p>
  <h3>{result.exam} · {result.year}</h3>
  <dl>{#each result.subjects as subject}<div><dt>{subject.subject}</dt><dd>{subject.grade}</dd></div>{/each}</dl>
  {#if result.details}<p class="result-details">{result.details}</p>{/if}
</div>
