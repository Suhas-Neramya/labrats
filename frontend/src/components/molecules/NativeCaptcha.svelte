<script lang="ts">
  import { onMount } from 'svelte';
  import { loadHCaptcha } from '../../lib/verification/hcaptcha';
  import type { HCaptcha } from '../../lib/verification/hcaptcha';

  let { siteKey, onverify }: { siteKey: string; onverify: (token: string) => Promise<string | null> } = $props();
  let element: HTMLDivElement;
  let message = $state('Loading verification…');
  let submitting = $state(false);
  let disposed = false;
  let captcha: HCaptcha | undefined;
  let widget: string | undefined;

  async function mountWidget() {
    message = 'Loading verification…';
    try {
      captcha = await loadHCaptcha();
      if (disposed) return;
      message = '';
      widget = captcha.render(element, {
        sitekey: siteKey,
        callback: (token) => { void verify(token); },
        'error-callback': (code) => {
          if (!disposed && !submitting) message = code === 'network-error'
            ? 'The CAPTCHA could not connect. Check your connection, then retry verification. Your lookup details are unchanged.'
            : 'The CAPTCHA widget could not complete verification. Retry verification; your lookup details are unchanged.';
        },
        'expired-callback': () => { if (!disposed && !submitting) message = 'Verification expired. Retry verification to get a fresh challenge for the same lookup.'; },
      });
    } catch (error) { if (!disposed) message = error instanceof Error ? error.message : 'Verification could not load.'; }
  }

  async function verify(token: string) {
    if (submitting || disposed) return;
    submitting = true; message = 'Retrieving your official results…';
    try {
      const failure = await onverify(token);
      if (!disposed && failure) { if (widget !== undefined) captcha?.reset(widget); message = failure; }
    } catch (error) {
      if (!disposed) {
        if (widget !== undefined) captcha?.reset(widget);
        message = error instanceof Error ? error.message : 'Results could not be retrieved. Try a fresh challenge.';
      }
    } finally { if (!disposed) submitting = false; }
  }

  function retry() {
    if (widget !== undefined && captcha) { captcha.reset(widget); message = ''; }
    else void mountWidget();
  }

  onMount(() => {
    void mountWidget();
    return () => { disposed = true; if (widget !== undefined) captcha?.remove(widget); };
  });
</script>

<div class="native-captcha" aria-label="Official human verification">
  <div bind:this={element}></div>
  {#if message}<p class="verification-loading" role="status">{message}</p>{/if}
  {#if message && !submitting && message !== 'Loading verification…'}<button class="secondary-button" onclick={retry}>Retry verification</button>{/if}
</div>
