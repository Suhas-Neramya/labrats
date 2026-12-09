<script lang="ts">
  import Icon from '../atoms/Icon.svelte';
  import { chatTitle } from '../../lib/chat/history';
  import type { SavedChat } from '../../lib/chat/history';
  import { t } from '../../lib/preferences/preferences.svelte';

  let { chats, activeId, onopen, onremove }: { chats: SavedChat[]; activeId: string; onopen: (chat: SavedChat) => void; onremove: (chat: SavedChat) => void } = $props();
</script>

<nav class="history-menu" aria-label={t('Saved conversations')}>
  {#if chats.length === 0}<p class="history-empty">{t('Your conversations will appear here.')}</p>{/if}
  {#each chats as chat (chat.id)}
    {@const title = chatTitle(chat)}
    <div class="history-row" class:active={chat.id === activeId}>
      <button class="history-chat" title={title} aria-current={chat.id === activeId ? 'true' : undefined} onclick={() => onopen(chat)}><span class="history-title">{title}</span></button>
      <button class="history-delete" aria-label={`${t('Delete chat')}: ${title}`} onclick={() => onremove(chat)}><Icon name="remove" /></button>
    </div>
  {/each}
</nav>
