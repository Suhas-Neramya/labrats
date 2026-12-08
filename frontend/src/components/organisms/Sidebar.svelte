<script lang="ts">
  import Icon from '../atoms/Icon.svelte';
  import HistoryList from '../molecules/HistoryList.svelte';
  import LanguagePicker from '../molecules/LanguagePicker.svelte';
  import SidebarHeading from '../molecules/SidebarHeading.svelte';
  import Credentials from './Credentials.svelte';
  import type { ChatSession } from '../../lib/chat/session.svelte';
  import { preferences, t } from '../../lib/preferences/preferences.svelte';

  let { session, open = $bindable() }: { session: ChatSession; open: boolean } = $props();
  let collapsed = $state(false);
  let credentialsOpen = $state(false);
</script>

<aside class="sidebar" class:collapsed class:open aria-label={t('Recent')}>
  <SidebarHeading {collapsed} ontoggle={() => { collapsed = !collapsed; }} onclose={() => { open = false; }} />
  <button class="new-chat" aria-label={t('New chat')} title={t('New chat')} onclick={() => { session.newChat(); open = false; }}><Icon name="compose" /><span>{t('New chat')}</span></button>
  <div class="sidebar-actions"><button class="sidebar-action" aria-label={t('Protected credentials')} title={t('Protected credentials')} aria-expanded={credentialsOpen} onclick={() => { collapsed = false; credentialsOpen = !credentialsOpen; }}><Icon name="lock" /><span>{t('Protected credentials')}</span></button></div>
  {#if credentialsOpen}<Credentials language={preferences.language} />{/if}
  <p class="history-label">{t('Recent')}</p>
  <HistoryList chats={session.conversations.list} activeId={session.conversations.activeId} onopen={(chat) => { session.openChat(chat); open = false; }} onremove={(chat) => session.removeChat(chat)} />
  <LanguagePicker />
</aside>
