<script lang="ts">
  // Thin renderer for the Basic catalog components GOVAI allows. It draws a
  // surface that the policy layer already accepted; it holds no state of its own.
  import Dropdown from '../atoms/Dropdown.svelte';
  import ProtectedField from './ProtectedField.svelte';
  import type { A2UIComponent, A2UISurface } from '../../lib/a2ui/parser.ts';
  import { translate, type AppLanguage } from '../../lib/i18n';
  let {
    surface,
    values,
    disabled = false,
    submitting = false,
    invalid = false,
    describedby,
    language = 'en',
    onchange,
    onprotect,
  }: {
    surface: A2UISurface;
    values: Record<string, string[] | string>;
    disabled?: boolean;
    submitting?: boolean;
    invalid?: boolean;
    describedby?: string;
    language?: AppLanguage;
    onchange: (path: string, value: string[] | string) => void;
    /** Stores a protected field's value and sets its handle; resolves to an error message or ''. */
    onprotect?: (path: string, value: string) => Promise<string>;
  } = $props();
  const t = (key: string) => translate(key, language);
  const result = $derived(surface.profile === 'result');
  const key = (component: A2UIComponent) => component.value!['@path'].slice(1);
  const plain = (component?: A2UIComponent) => typeof component?.text === 'string' ? component.text : '';
  const heading = (text: string) => text.startsWith('### ') ? text.slice(4) : null;
  const indexLength = $derived(String((values.exam as string[])?.[0]) === 'ol' ? 8 : 7);
</script>

{#snippet render(id: string)}
  {@const component = surface.components.get(id)!}
  {#if component.component === 'Column'}
    <div class="a2ui-column">{#each component.children ?? [] as child}<div class="a2ui-item">{@render render(child)}</div>{/each}</div>
  {:else if component.component === 'Row'}
    <div class="a2ui-row">{#each component.children ?? [] as child}<div class="a2ui-result-cell">{@render render(child)}</div>{/each}</div>
  {:else if component.component === 'Text'}
    {#if heading(plain(component)) !== null}<h3 class="a2ui-title">{t(heading(plain(component))!)}</h3>{:else if component.variant === 'caption'}<p class="a2ui-label">{t(plain(component))}</p>{:else}<p class="a2ui-text">{t(plain(component))}</p>{/if}
  {:else if component.component === 'ChoicePicker'}
    <label class="a2ui-control">{t(component.label ?? '')}<Dropdown value={(values[key(component)] as string[])[0]} label={t(component.label ?? '')} placeholder={t('Choose an option')} {disabled} {invalid} {describedby} options={(component.options ?? []).map(option => ({ value: option.value, label: t(option.label) }))} onchange={(value) => onchange(component.value!['@path'], [value])} /></label>
  {:else if component.component === 'TextField' && component.variant === 'obscured'}
    <ProtectedField label={t(component.label ?? '')} handle={String(values[key(component)] ?? '')} {disabled} {invalid} {describedby} {language} onprotect={(value) => onprotect ? onprotect(component.value!['@path'], value) : Promise.resolve('unavailable')} />
  {:else if component.component === 'TextField'}
    <label class="a2ui-control">{t(component.label ?? '')}<input type="text" value={values[key(component)] as string} maxlength={component.value!['@path'] === '/index' ? indexLength : 200} autocomplete="off" {disabled} aria-invalid={invalid ? 'true' : undefined} aria-describedby={invalid ? describedby : undefined} oninput={(event) => onchange(component.value!['@path'], event.currentTarget.value)} /></label>
  {:else if component.component === 'Button'}
    <button class="a2ui-submit" type="submit" {disabled}>{submitting ? t('Working…') : t(plain(surface.components.get(String(component.child))) || 'Continue')}</button>
  {/if}
{/snippet}

{@render render('root')}
