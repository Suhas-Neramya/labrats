<script lang="ts">
  // Shows one masked value to its owner. It fetches the value from the backend
  // with the surface's handle and keeps it in this component only: never in the
  // chat history, the surface or any model request.
  import { revealSensitiveValue } from '../../lib/api';
  import { translate, type AppLanguage } from '../../lib/i18n';
  let { handle, label, language = 'en' }: { handle: string; label: string; language?: AppLanguage } = $props();
  const t = (key: string) => translate(key, language);
  let value = $state('');
  let failed = $state(false);
  $effect(() => {
    const controller = new AbortController();
    value = '';
    failed = false;
    revealSensitiveValue(handle, controller.signal)
      .then(result => { value = result.value; })
      .catch(() => { if (!controller.signal.aborted) failed = true; });
    return () => controller.abort();
  });
</script>

<section class="a2ui-card" aria-label={t(label)}>
  <p class="a2ui-label">{t(label)}</p>
  {#if failed}
    <p class="a2ui-error" role="alert">{t('This value could not be shown. It may belong to another session.')}</p>
  {:else if value}
    <p class="a2ui-text" translate="no">{value}</p>
  {:else}
    <p class="a2ui-text" role="status" aria-busy="true">{t('Working…')}</p>
  {/if}
</section>
