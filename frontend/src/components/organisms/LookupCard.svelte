<script lang="ts">
  import NativeCaptcha from '../molecules/NativeCaptcha.svelte';
  import SavedResult from '../molecules/SavedResult.svelte';
  import VerificationChallenge from '../molecules/VerificationChallenge.svelte';
  import A2UI from './A2UI.svelte';
  import { parseA2UI } from '../../lib/a2ui/parser.ts';
  import type { LookupController } from '../../lib/chat/lookup.svelte';
  import type { Lookup } from '../../lib/api';
  import { preferences, t } from '../../lib/preferences/preferences.svelte';

  let { lookup, item, ondismiss }: { lookup: LookupController; item: Lookup; ondismiss: () => void } = $props();
  const waiting = $derived(item.status === 'awaiting_verification');
  const heading = $derived(item.status === 'complete' ? 'Results received' : item.status === 'failed' ? 'Lookup needs attention' : 'Opening results lookup');
</script>

<section class="lookup-card" class:verification-only={waiting} aria-live="polite" aria-label={t('OFFICIAL RESULTS LOOKUP')}>
  {#if waiting}
    {#if item.verification?.type === 'hcaptcha'}
      {#key item.id}<NativeCaptcha siteKey={item.verification.siteKey} onverify={(token) => lookup.submitCaptcha(token)} />{/key}
    {:else}
      <VerificationChallenge verification={lookup.verification} busy={lookup.busy} oninput={(input) => void lookup.interact(input)} />
    {/if}
  {:else}
    <div class="lookup-heading"><span class="assistant-icon" aria-hidden="true">▤</span><div><span class="eyebrow">{t('OFFICIAL RESULTS LOOKUP')}</span><h2>{t(heading)}</h2></div></div>
    <p class="lookup-message">{t(item.message)}</p>
    {#if item.status === 'complete'}
      {#if item.a2ui && parseA2UI(item.a2ui)}<A2UI messages={item.a2ui} language={preferences.language} />{:else if item.result}<SavedResult result={item.result} />{/if}
    {:else if item.status === 'failed'}
      <button class="secondary-button" onclick={ondismiss}>{t('Dismiss')}</button>
    {/if}
  {/if}
</section>
