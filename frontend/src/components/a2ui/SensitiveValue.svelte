<script lang="ts">
  import { revealSensitiveValue } from '../../lib/api';
  import Icon from '../atoms/Icon.svelte';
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

<section class="a2ui-card a2ui-sensitive" aria-label={t(label)}>
  <p class="a2ui-label">{t(label)}</p>
  {#if failed}
    <p class="a2ui-error" role="alert">{t('This value could not be shown. It may belong to another session.')}</p>
  {:else if value}
    <p class="a2ui-text a2ui-value" translate="no">{value}</p>
    <p class="a2ui-label a2ui-secure"><span class="a2ui-secure-icon" role="img" aria-label={t('Secure field')}><Icon name="lock" /></span> {t('Secure field: sent privately, the AI never sees it')}</p>
  {:else}
    <p class="a2ui-text" role="status" aria-busy="true">{t('Working…')}</p>
  {/if}
</section>
