<script lang="ts">
  import Icon from '../atoms/Icon.svelte';
  import { suggestions } from '../../lib/suggestions';
  import { t } from '../../lib/preferences/preferences.svelte';

  let { disabled, onselect }: { disabled: boolean; onselect: (text: string) => void } = $props();
</script>

<div class="welcome"><h1>{t('Where should we start?')}</h1></div>
<div class="suggestions">
  {#each suggestions as { icon, text }, i}<button style={`--suggestion-index: ${i}`} onclick={() => onselect(text)} {disabled}><Icon name={icon} /><span>{t(text)}</span></button>{/each}
</div>
