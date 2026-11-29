<script lang="ts">
  import Icon from '../atoms/Icon.svelte';
  import Wordmark from '../atoms/Wordmark.svelte';
  import { t } from '../../lib/preferences/preferences.svelte';

  let { collapsed, ontoggle, onclose }: { collapsed: boolean; ontoggle: () => void; onclose: () => void } = $props();
</script>

<div class="sidebar-heading">
  <button class="sidebar-toggle icon-button" type="button" aria-label={collapsed ? t('Expand sidebar') : t('Collapse sidebar')} aria-expanded={!collapsed} onclick={ontoggle}>
    <span class="sidebar-toggle-default" aria-hidden="true">{#if collapsed}<img src="/favicon.svg" alt="" width="26" height="26" />{:else}<Icon name="sidebar" />{/if}</span>
    <span class="sidebar-toggle-hover" aria-hidden="true"><Icon name={collapsed ? 'sidebarOpen' : 'sidebarClose'} /></span>
  </button>
  <a class="brand" href="/" aria-label={t('GOVAI home')}><Wordmark /></a>
  <button class="mobile-menu icon-button" aria-label={t('Close chat history')} onclick={onclose}><Icon name="close" /></button>
</div>
