<script lang="ts">
  import Icon from '../atoms/Icon.svelte';
  import DocumentPicker from '../molecules/DocumentPicker.svelte';
  import type { ChatSession } from '../../lib/chat/session.svelte';
  import { t } from '../../lib/preferences/preferences.svelte';

  let { session, form = $bindable() }: { session: ChatSession; form: HTMLFormElement | undefined } = $props();
  const uploadLabel = 'Upload a PDF or image; sensitive details are masked before the AI reads it';
  let fileInput: HTMLInputElement | undefined;
  const notice = $derived(session.conversations.serverError);

  function upload(event: Event & { currentTarget: HTMLInputElement }) {
    const files = Array.from(event.currentTarget.files ?? []);
    event.currentTarget.value = '';
    void session.documents.upload(files);
  }
  function submitOnEnter(event: KeyboardEvent) {
    if (event.key !== 'Enter' || event.shiftKey || event.isComposing) return;
    event.preventDefault();
    void session.send();
  }
</script>

<div class="composer-area">
  {#if notice}<p class="cache-notice" role="status">{t(notice)}</p>{/if}
  {#if session.error}<p class="error" role="alert">{t(session.error)}</p>{/if}
  <form class="composer" bind:this={form} class:is-busy={session.busy} onsubmit={(event) => { event.preventDefault(); void session.send(); }}>
    <button class="attach-button" type="button" title={t(uploadLabel)} aria-label={t(uploadLabel)} onclick={() => fileInput?.click()}><span aria-hidden="true">＋</span></button>
    <input bind:this={fileInput} class="file-input" type="file" hidden tabindex="-1" aria-hidden="true" accept="text/plain,application/pdf,image/png,image/jpeg,image/webp" multiple onchange={upload} />
    <label class="sr-only" for="message">{t('Your message')}</label>
    <textarea id="message" bind:value={session.input} maxlength="8000" rows="1" placeholder={t('Ask GOVAI')} disabled={session.busy} onkeydown={submitOnEnter}></textarea>
    <button class="send-button" disabled={session.busy || !session.input.trim()} type="submit" aria-label={t('Send message')}><Icon name="send" /></button>
  </form>
  <DocumentPicker documents={session.documents} />
  <p class="privacy-note">{t('Your chat, uploaded PDFs and images, and selected document text are shared with the AI provider. Lookup details go to the official results site; index numbers stay out of chat. Protected credentials stay hidden from AI. Never share secrets in chat.')}</p>
</div>
