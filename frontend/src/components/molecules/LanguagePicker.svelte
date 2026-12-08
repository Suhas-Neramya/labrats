<script lang="ts">
  import Dropdown from '../atoms/Dropdown.svelte';
  import Icon from '../atoms/Icon.svelte';
  import { preferences, t } from '../../lib/preferences/preferences.svelte';

  const options = [{ value: 'en', label: 'English', lang: 'en' }, { value: 'si', label: 'සිංහල', lang: 'si' }, { value: 'ta', label: 'தமிழ்', lang: 'ta' }];
</script>

<div class="language-picker">
  <Icon name="globe" class="language-globe" />
  <Dropdown value={preferences.language} label={t('Language')} placement="top" compact {options} onchange={(value) => preferences.setLanguage(value)} />
</div>
