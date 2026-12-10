<script lang="ts">
  import NativeCaptcha from '../molecules/NativeCaptcha.svelte';
  import SavedResult from '../molecules/SavedResult.svelte';
  import VerificationChallenge from '../molecules/VerificationChallenge.svelte';
  import A2UI from './A2UI.svelte';
  import { parseA2UI, surfaceIdOf } from '../../lib/a2ui/parser.ts';
  import type { LookupController } from '../../lib/chat/lookup.svelte';
  import type { Lookup } from '../../lib/api';
  import { preferences, t } from '../../lib/preferences/preferences.svelte';

  let { lookup, item, ondismiss }: { lookup: LookupController; item: Lookup; ondismiss: () => void } = $props();
  const waiting = $derived(item.status === 'awaiting_verification' && !item.step);
  let pin = $state('');
  function answerPin() { const text = pin.trim(); pin = ''; void lookup.interact({ type: 'otp', text }); }
  const officialLink = (url?: string) => { try { return url && new URL(url).protocol === 'https:' ? url : undefined; } catch { return undefined; } };
  // A finished lookup whose surface the policy layer refuses, and that has no saved result, must say so instead of showing an empty card.
  const surfaceShown = $derived(!!item.a2ui && !!parseA2UI(item.a2ui));
  const dropped = $derived(item.status === 'complete' && !surfaceShown && !item.result && !!item.a2ui);
  $effect(() => { if (dropped) console.warn('a2ui: job surface dropped by the policy layer', { surfaceId: surfaceIdOf(item.a2ui) }); });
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
    {#if item.step?.kind === 'otp'}
      <form class="step-form" onsubmit={(event) => { event.preventDefault(); answerPin(); }}>
        <label for="job-pin">{item.step.prompt}</label>
        <input id="job-pin" bind:value={pin} autocomplete="one-time-code" maxlength="6" inputmode="text" />
        <button disabled={lookup.busy || pin.trim().length !== 6}>{t('Submit PIN')}</button>
        <button type="button" class="secondary-button" disabled={lookup.busy} onclick={ondismiss}>{t('Cancel')}</button>
      </form>
    {:else if item.step?.kind === 'confirm'}
      <div class="step-form">
        <p class="step-summary">{item.step.prompt}</p>
        <button disabled={lookup.busy} onclick={() => void lookup.interact({ type: 'confirm', confirm: true })}>{t('Confirm and submit')}</button>
        <button class="secondary-button" disabled={lookup.busy} onclick={() => void lookup.interact({ type: 'confirm', confirm: false })}>{t('Do not submit')}</button>
      </div>
    {:else if item.step?.kind === 'payment_handoff' || item.step?.kind === 'upload'}
      <div class="step-form">
        <p class="step-summary">{item.step.prompt}</p>
        {#if officialLink(item.step.url)}<p><a href={officialLink(item.step.url)} target="_blank" rel="noopener noreferrer">{officialLink(item.step.url)}</a></p>{/if}
        <button type="button" class="secondary-button" disabled={lookup.busy} onclick={ondismiss}>{t('Dismiss')}</button>
      </div>
    {/if}
    {#if item.status === 'complete'}
      {#if surfaceShown}<A2UI messages={item.a2ui!} language={preferences.language} />{:else if item.result}<SavedResult result={item.result} />{:else if dropped}<p class="a2ui-error" role="status">{t('These examination results could not be displayed safely.')}</p>{/if}
    {:else if item.status === 'failed'}
      <button class="secondary-button" onclick={ondismiss}>{t('Dismiss')}</button>
    {/if}
  {/if}
</section>
