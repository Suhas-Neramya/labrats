<script lang="ts">
  import { onMount } from 'svelte';
  import Dropdown from '../atoms/Dropdown.svelte';
  import { createCredential, deleteCredential, listCredentials } from '../../lib/api';
  import type { Credential } from '../../lib/api';
  import { translate, type AppLanguage } from '../../lib/i18n';
  let { language = 'en' }: { language?: AppLanguage } = $props();
  const t = (key: string) => translate(key, language);
  let credentials = $state<Credential[]>([]);
  let serviceId = $state('exams');
  let label = $state('');
  let username = $state('');
  let password = $state('');
  let message = $state('');
  let busy = $state(false);
  onMount(() => { void refresh(); });
  async function refresh() {
    try { credentials = await listCredentials(); }
    catch { message = t('Saved credential metadata could not be loaded.'); }
  }
  async function submit(event: SubmitEvent) {
    event.preventDefault(); if (busy) return;
    busy = true; message = '';
    try {
      await createCredential({ serviceId, label: label.trim(), username, password });
      username = ''; password = ''; label = '';
      message = t('Credential saved in the protected local vault. Agents cannot read its values.');
      credentials = await listCredentials();
    } catch { message = t('Credential was not saved. Check the fields and try again.'); }
    finally { busy = false; }
  }
  async function remove(id: string) {
    try { await deleteCredential(id); credentials = credentials.filter(item => item.id !== id); }
    catch { message = t('Credential could not be deleted.'); }
  }
</script>

<section class="vault-panel" aria-label={t('Protected credentials')}>
  <p class="vault-note">{t('Protected input: credentials go directly to the local vault endpoint. Their values are never added to chat, A2UI data, or agent context.')}</p>
  <form onsubmit={submit}>
    <label>{t('Service')}<Dropdown value={serviceId} label={t('Service')} options={[{ value: 'exams', label: t('Department of Examinations') }, { value: 'ird', label: t('Inland Revenue Department') }, { value: 'police', label: t('Police') }, { value: 'registrar', label: t('Registrar') }]} onchange={(value) => serviceId = value} /></label>
    <label>{t('Label')}<input bind:value={label} maxlength="80" required autocomplete="off" placeholder={t('Personal account')} /></label>
    <label>{t('Username')}<input bind:value={username} maxlength="256" required autocomplete="username" /></label>
    <label>{t('Password')}<input type="password" bind:value={password} required autocomplete="new-password" /></label>
    <button class="secondary-button" type="submit" disabled={busy || !label.trim() || !username || !password}>{busy ? t('Saving…') : t('Save protected credential')}</button>
  </form>
  {#if message}<p role="status" class="vault-status">{message}</p>{/if}
  <ul class="vault-list">{#each credentials as credential (credential.id)}<li><span>{credential.label} · {credential.serviceId}</span><button type="button" aria-label={`${t('Delete')} ${credential.label}`} onclick={() => remove(credential.id)}>{t('Delete')}</button></li>{/each}</ul>
</section>
