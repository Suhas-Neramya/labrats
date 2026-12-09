<script lang="ts">
  // A protected form field: a visible text box for sensitive values (`visible`) or a masked input for secrets, both with a secure-field lock. The typed value lives only in
  // this component's local state; when the user leaves the field it is posted
  // straight to the backend through `onprotect`, and only the returned handle
  // reaches the data model. The value is never passed to `values` or `onchange`.
  import { translate, type AppLanguage } from '../../lib/i18n';
  import { protectedInputType } from '../../lib/a2ui/protected';
  import Icon from '../atoms/Icon.svelte';
  let {
    label,
    handle,
    disabled = false,
    invalid = false,
    visible = false,
    describedby,
    language = 'en',
    onprotect,
  }: {
    label: string;
    /** The handle in the data model: '' until the value is stored. */
    handle: string;
    disabled?: boolean;
    invalid?: boolean;
    /** Sensitive (not secret) values show as plain text; the value still goes only to the protected route. */
    visible?: boolean;
    describedby?: string;
    language?: AppLanguage;
    /** Stores the value and sets the handle; resolves to an error message, or '' when stored. */
    onprotect: (value: string) => Promise<string>;
  } = $props();
  const t = (key: string) => translate(key, language);
  const statusId = $props.id();
  const hintId = `${statusId}-hint`;
  let typed = $state('');
  let error = $state('');
  let inflight = 0;

  async function commit() {
    // Leaving a field that was not edited keeps whatever handle it holds.
    const value = typed;
    if (value === '') return;
    inflight++;
    error = await onprotect(value);
    inflight--;
    // The typed value is dropped once it is stored; text typed meanwhile is kept.
    if (!error && typed === value) typed = '';
  }
  function edit(value: string) {
    typed = value;
    error = '';
    // Editing invalidates the stored handle, and any store still running, until the new value is stored.
    if (handle || inflight) void onprotect('');
  }
</script>

<label class="a2ui-control">{label}
  <input
    type={protectedInputType(visible)}
    value={typed}
    placeholder={handle && !visible ? '••••••••' : ''}
    maxlength={200}
    autocomplete={visible ? 'off' : 'new-password'}
    spellcheck="false"
    {disabled}
    aria-invalid={invalid || error ? 'true' : undefined}
    aria-describedby={[hintId, error || handle ? statusId : invalid ? describedby : ''].filter(Boolean).join(' ')}
    oninput={(event) => edit(event.currentTarget.value)}
    onblur={commit}
    onkeydown={(event) => { if (event.key === 'Enter') void commit(); }}
  />
</label>
<p id={hintId} class="a2ui-label a2ui-secure"><span class="a2ui-secure-icon" role="img" aria-label={t('Secure field')}><Icon name="lock" /></span> {t('Secure field: sent privately, the AI never sees it')}</p>
<p id={statusId} class="a2ui-label" role="status">{#if error}{t('This value could not be stored. Try again.')}{:else if handle}{t('Stored securely. It is not shown to the AI.')}{/if}</p>
