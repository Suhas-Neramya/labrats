<script lang="ts">
  import type { LookupInput, VerificationImage } from '../../lib/api';
  import { t } from '../../lib/preferences/preferences.svelte';
  import { scalePoint } from '../../lib/verification/pointer';

  let { verification, busy, oninput }: { verification: VerificationImage | null; busy: boolean; oninput: (input: LookupInput) => void } = $props();
  let text = $state('');

  function click(event: MouseEvent) {
    if (event.detail === 0 || !verification) return;
    const image = (event.currentTarget as HTMLButtonElement).querySelector('img')!;
    const { x, y } = scalePoint(event.clientX, event.clientY, image.getBoundingClientRect(), verification);
    oninput({ type: 'click', x, y, viewportId: verification.viewportId });
  }
  function imageKey(event: KeyboardEvent) {
    if (event.key !== 'Enter' && event.key !== ' ') return;
    event.preventDefault();
    oninput({ type: 'key', key: event.key === ' ' ? 'Space' : 'Enter' });
  }
  function type() { const value = text; text = ''; oninput({ type: 'text', text: value }); }
</script>

{#if verification}
  <button class="verification-image-button" type="button" aria-label={t('Click the official verification challenge')} onclick={click} onkeydown={imageKey}><img class="verification-image" width={verification.width} height={verification.height} src={`data:image/png;base64,${verification.image}`} alt={t('Click the official verification challenge')} /></button>
{:else}<p class="verification-loading" role="status">{t('Loading the verification challenge…')}</p>{/if}
<details class="verification-keyboard">
  <summary>{t('Keyboard controls')}</summary>
  <div class="verification-controls">
    <label class="sr-only" for="verification-input">{t('Type into the official verification challenge')}</label>
    <input id="verification-input" bind:value={text} placeholder={t('Type here to enter text on the page')} onkeydown={(event) => { if (event.key === 'Enter') { event.preventDefault(); oninput({ type: 'key', key: 'Enter' }); } }} />
    <button disabled={busy || !text} onclick={type}>{t('Type')}</button>
    <button disabled={busy} onclick={() => oninput({ type: 'key', key: 'Enter' })}>{t('Enter')}</button>
    <button disabled={busy} onclick={() => oninput({ type: 'key', key: 'Tab' })}>{t('Tab')}</button>
  </div>
</details>
