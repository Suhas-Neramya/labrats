<script lang="ts">
  import { onMount } from 'svelte';
  import { createCredential, deleteCredential, listCredentials } from './api';
  import type { Credential } from './api';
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
    catch { message = 'Saved credential metadata could not be loaded.'; }
  }
  async function submit(event: SubmitEvent) {
    event.preventDefault(); if (busy) return;
    busy = true; message = '';
    try {
      await createCredential({ serviceId, label: label.trim(), username, password });
      username = ''; password = ''; label = '';
      message = 'Credential saved in the protected local vault. Agents cannot read its values.';
      credentials = await listCredentials();
    } catch { message = 'Credential was not saved. Check the fields and try again.'; }
    finally { busy = false; }
  }
  async function remove(id: string) {
    try { await deleteCredential(id); credentials = credentials.filter(item => item.id !== id); }
    catch { message = 'Credential could not be deleted.'; }
  }
</script>

<section class="vault-panel" aria-label="Protected credentials">
  <p class="vault-note">Protected input: credentials go directly to the local vault endpoint. Their values are never added to chat, A2UI data, or agent context.</p>
  <form onsubmit={submit}>
    <label>Service<select bind:value={serviceId}><option value="exams">Department of Examinations</option><option value="ird">Inland Revenue Department</option><option value="police">Police</option><option value="registrar">Registrar</option></select></label>
    <label>Label<input bind:value={label} maxlength="80" required autocomplete="off" placeholder="Personal account" /></label>
    <label>Username<input bind:value={username} maxlength="256" required autocomplete="username" /></label>
    <label>Password<input type="password" bind:value={password} required autocomplete="new-password" /></label>
    <button class="secondary-button" type="submit" disabled={busy || !label.trim() || !username || !password}>{busy ? 'Saving…' : 'Save protected credential'}</button>
  </form>
  {#if message}<p role="status" class="vault-status">{message}</p>{/if}
  <ul class="vault-list">{#each credentials as credential (credential.id)}<li><span>{credential.label} · {credential.serviceId}</span><button type="button" aria-label={`Delete ${credential.label}`} onclick={() => remove(credential.id)}>Delete</button></li>{/each}</ul>
</section>
