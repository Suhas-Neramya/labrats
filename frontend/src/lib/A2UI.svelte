<script lang="ts">
  import { parseA2UI } from './a2ui';
  import type { A2UIComponent, A2UIMessage, A2UISurface } from './a2ui';
  import { translate, type AppLanguage } from './i18n';
  type ExamInput = { exam: string; year: string; indexNumber: string };
  type ExamPreparation = { exam: string; year?: string };
  type ServiceInput = { section: string; query: string; language: string };
  let {
    messages,
    onsubmit,
    onprepare,
    onservice,
    busy = false,
    language = 'en',
  }: {
    messages: A2UIMessage[];
    onsubmit?: (data: ExamInput) => void | Promise<void>;
    onprepare?: (data: ExamPreparation) => void | Promise<void>;
    onservice?: (data: ServiceInput) => void | Promise<void>;
    busy?: boolean;
    language?: AppLanguage;
  } = $props();
  let surface = $state<A2UISurface | null>(null);
  let model = $state<Record<string, string>>({});
  const t = (key: string) => translate(key, language);
  let validation = $state('');
  let submitting = $state(false);
  $effect(() => {
    const next = parseA2UI(messages);
    surface = next;
    model = next ? { ...next.model, ...(next.profile === 'doenets' ? { language } : {}) } : {};
    validation = '';
    submitting = false;
  });

  function updateValue(path: string, value: string) {
    model = { ...model, [path.slice(1)]: value };
  }

  async function submit(event: SubmitEvent) {
    event.preventDefault();
    if (!surface || submitting || busy) return;
    if (surface.profile === 'exam') {
      const exam = model.exam;
      const year = model.year;
      const examPicker = [...surface.components.values()].find(component => component.component === 'ChoicePicker' && component.value?.path === '/exam');
      const yearPicker = [...surface.components.values()].find(component => component.component === 'ChoicePicker' && component.value?.path === '/year');
      if (examPicker) {
        if (!examPicker.options?.some(option => option.value === exam)) { validation = t('Choose a listed examination.'); return; }
        if (!onprepare) return;
        validation = '';
        submitting = true;
        try { await onprepare({ exam }); }
        finally { submitting = false; }
        return;
      }
      const indexNumber = model.indexNumber.trim();
      if (!['al', 'ol', 'scholarship'].includes(exam) || !/^\d{4}(?:\(\d{4}\))?$/.test(year ?? '') || (yearPicker && !yearPicker.options?.some(option => option.value === year)) || !new RegExp(exam === 'ol' ? '^\\d{8}$' : '^\\d{7}$').test(indexNumber)) {
        validation = t('Choose an offered year and enter a valid index number.');
        return;
      }
      if (!onsubmit) return;
      validation = '';
      submitting = true;
      try { await onsubmit({ exam, year, indexNumber }); }
      finally { submitting = false; }
      return;
    }
    const section = model.section;
    const query = model.query;
    const language = model.language;
    const sectionField = [...surface.components.values()].find(component => component.component === 'ChoicePicker' && component.value?.path === '/section');
    const languageField = [...surface.components.values()].find(component => component.component === 'ChoicePicker' && component.value?.path === '/language');
    if (!sectionField?.options?.some(option => option.value === section) || !languageField?.options?.some(option => option.value === language) || typeof query !== 'string' || query.length > 200) {
      validation = t('Choose a listed service and language, and keep your search under 200 characters.');
      return;
    }
    if (!onservice) return;
    validation = '';
    submitting = true;
    try { await onservice({ section, query, language }); }
    finally { submitting = false; }
  }

  function labelFor(component: A2UIComponent) {
    const label = component.label ?? (component.value?.path === '/exam' ? 'Examination' : component.value?.path === '/year' ? 'Year' : component.value?.path === '/section' ? 'Government service' : component.value?.path === '/language' ? 'Language' : '');
    return t(label);
  }
  const resultLike = $derived(Array.isArray(messages) && /^exam_result_/.test(String((messages[0] as any)?.createSurface?.surfaceId ?? '')));
</script>

{#if surface}
  {@const activeSurface = surface}
  {#snippet render(id: string)}
    {@const component = activeSurface.components.get(id)!}
    {#if component.component === 'Column'}
      <div class="a2ui-column">{#each component.children ?? [] as child}<div class="a2ui-item">{@render render(child)}</div>{/each}</div>
    {:else if component.component === 'Row'}
      <div class="a2ui-row">{#each component.children ?? [] as child}<div class="a2ui-result-cell">{@render render(child)}</div>{/each}</div>
    {:else if component.component === 'Text' && ![...activeSurface.components.values()].some(node => node.component === 'Button' && node.child === id)}
      {#if component.variant === 'h3'}<h3 class="a2ui-title">{t(component.text ?? '')}</h3>{:else if component.variant === 'caption'}{#if activeSurface.profile === 'result'}<p class="a2ui-label">{t(component.text ?? '')}</p>{:else}<span class="a2ui-label sr-only">{t(component.text ?? '')}</span>{/if}{:else}<p class="a2ui-text">{t(component.text ?? '')}</p>{/if}
    {:else if component.component === 'ChoicePicker'}
      <label class="a2ui-control">{labelFor(component)}<select value={model[component.value!.path.slice(1)]} aria-label={labelFor(component)} disabled={busy || submitting} aria-invalid={validation ? 'true' : undefined} aria-describedby={validation ? 'a2ui-validation' : undefined} onchange={(event) => updateValue(component.value!.path, event.currentTarget.value)}>{#if !model[component.value!.path.slice(1)]}<option value="" disabled>{t('Choose an option')}</option>{/if}{#each component.options ?? [] as option (option.value)}<option value={option.value}>{t(option.label)}</option>{/each}</select></label>
    {:else if component.component === 'TextField'}
      <label class="a2ui-control">{t(component.label ?? '')}<input type="text" value={model[component.value!.path.slice(1)]} maxlength={component.value!.path === '/year' ? 4 : component.value!.path === '/indexNumber' ? (model.exam === 'ol' ? 8 : 7) : 200} autocomplete="off" disabled={busy || submitting} aria-invalid={validation ? 'true' : undefined} aria-describedby={validation ? 'a2ui-validation' : undefined} oninput={(event) => updateValue(component.value!.path, event.currentTarget.value)} /></label>
    {:else if component.component === 'Button'}
      <button class="a2ui-submit" type="submit" disabled={busy || submitting}>{submitting ? t('Working…') : t(activeSurface.components.get(String(component.child))?.text ?? 'Continue')}</button>
    {/if}
  {/snippet}
  {#if surface.profile === 'result'}
    <section class="a2ui-card a2ui-result" aria-label={t('Examination results')}>
      {@render render('root')}
    </section>
  {:else}
    <section class="a2ui-card" aria-label={surface.profile === 'exam' ? t('Examination lookup form') : t('Government services form')}>
      <form onsubmit={submit}>
        {@render render('root')}
        {#if validation}<p id="a2ui-validation" class="a2ui-error" role="alert">{validation}</p>{/if}
      </form>
    </section>
  {/if}
{:else}
  <p class="a2ui-error" role="status">{resultLike ? 'These examination results could not be displayed safely.' : 'This interactive form could not be displayed safely. Ask Gov AI to show it again.'}</p>
{/if}
