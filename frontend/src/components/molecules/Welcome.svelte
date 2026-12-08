<script lang="ts">
  import Icon, { type IconName } from '../atoms/Icon.svelte';
  import { t } from '../../lib/preferences/preferences.svelte';

  let { disabled, onselect }: { disabled: boolean; onselect: (text: string) => void } = $props();
  const suggestions: { icon: IconName; text: string }[] = [
    { icon: 'document', text: 'How can I check A/L results?' },
    { icon: 'search', text: 'What do I need to look up O/L results?' },
    { icon: 'graduation', text: 'Check Grade 5 Scholarship results' },
  ];
</script>

<div class="welcome"><h1>{t('Where should we start?')}</h1></div>
<div class="suggestions">
  {#each suggestions as { icon, text }, i}<button style={`--suggestion-index: ${i}`} onclick={() => onselect(text)} {disabled}><Icon name={icon} /><span>{t(text)}</span></button>{/each}
</div>
