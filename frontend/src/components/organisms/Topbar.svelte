<script lang="ts">
  import Icon from '../atoms/Icon.svelte';
  import Wordmark from '../atoms/Wordmark.svelte';
  import { preferences, t } from '../../lib/preferences/preferences.svelte';

  let { historyOpen, onmenu }: { historyOpen: boolean; onmenu: () => void } = $props();
</script>

<header class="topbar">
  <button class="mobile-menu icon-button" aria-label={t('Open chat history')} aria-expanded={historyOpen} onclick={onmenu}><Icon name="menu" /></button>
  <span class="mobile-brand" role="img" aria-label={t('GOVAI home')}><Wordmark /></span>
  <button class="theme-toggle" type="button" aria-label={preferences.dark ? t('Switch to light theme') : t('Switch to dark theme')} title={t('Toggle color theme')} onclick={() => preferences.toggleTheme()}>
    {#if preferences.dark}<Icon name="moon" />{:else}<Icon name="sun" />{/if}
  </button>
</header>
