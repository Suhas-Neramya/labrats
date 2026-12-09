<script lang="ts">
  import A2UITree from '../a2ui/A2UITree.svelte';
  import { parseA2UI } from '../../lib/a2ui/parser.ts';
  import type { A2UIMessage, A2UISurface } from '../../lib/a2ui/parser.ts';
  import type { A2UIRuntime } from '../../lib/a2ui/runtime.ts';
  import { translate, type AppLanguage } from '../../lib/i18n';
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
  // The policy layer decides synchronously whether a surface is shown at all;
  // the @a2ui/web_core runtime behind it loads on demand (it is a large chunk).
  const surface = $derived<A2UISurface | null>(parseA2UI(messages));
  let runtime = $state<A2UIRuntime | null>(null);
  let failed = $state(false);
  let model = $state<Record<string, string[] | string>>({});
  const t = (key: string) => translate(key, language);
  let validation = $state('');
  let submitting = $state(false);
  const validationId = $props.id();
  $effect(() => {
    const input = messages;
    let cancelled = false;
    runtime = null;
    failed = false;
    model = {};
    validation = '';
    submitting = false;
    if (!parseA2UI(input)) return;
    import('../../lib/a2ui/runtime.ts').then(({ createRuntime }) => {
      const next = cancelled ? null : createRuntime(input);
      if (cancelled) { next?.dispose(); return; }
      if (!next) { failed = true; return; }
      if (next.surface.profile === 'doenets') next.set('/language', [language]);
      runtime = next;
      model = { ...next.surface.model, ...(next.surface.profile === 'doenets' ? { language: [language] } : {}) };
    }).catch(() => { if (!cancelled) failed = true; });
    return () => { cancelled = true; runtime?.dispose(); };
  });

  function updateValue(path: string, value: string[] | string) {
    runtime?.set(path, value);
    model = { ...model, [path.slice(1)]: value };
  }

  const button = $derived(surface ? [...surface.components.values()].find(component => component.component === 'Button') : undefined);
  const offered = (path: string, value: unknown) => [...(surface?.components.values() ?? [])].find(component => component.component === 'ChoicePicker' && component.value?.['@path'] === path)?.options?.some(option => option.value === value) ?? false;

  async function submit(event: SubmitEvent) {
    event.preventDefault();
    if (!surface || !runtime || !button || submitting || busy) return;
    if (surface.profile === 'exam') {
      if (runtime.get('/index') !== undefined) runtime.set('/index', String(runtime.get('/index')).trim());
      for (const component of surface.components.values()) {
        const failed = runtime.failures(component)[0];
        if (failed) { validation = t(failed); return; }
      }
      const context = runtime.context(button) as { exam: string[]; year?: string[]; index?: string };
      const exam = context.exam[0];
      if (!offered('/exam', exam) && surface.components.has('exam')) { validation = t('Choose a listed examination.'); return; }
      if (button.action?.event.name === 'prepareExamLookup') {
        if (!onprepare) return;
        validation = '';
        submitting = true;
        try { await onprepare({ exam }); }
        finally { submitting = false; }
        return;
      }
      const year = context.year?.[0] ?? '';
      if (surface.components.has('year') && !offered('/year', year)) { validation = t('Choose an offered year and enter a valid index number.'); return; }
      if (!onsubmit) return;
      validation = '';
      submitting = true;
      try { await onsubmit({ exam, year, indexNumber: context.index ?? '' }); }
      finally { submitting = false; }
      return;
    }
    const context = runtime.context(button) as { section: string[]; query: string; language: string[] };
    const section = context.section[0], query = context.query, lang = context.language[0];
    if (!offered('/section', section) || !offered('/language', lang) || typeof query !== 'string' || query.length > 200) {
      validation = t('Choose a listed service and language, and keep your search under 200 characters.');
      return;
    }
    if (!onservice) return;
    validation = '';
    submitting = true;
    try { await onservice({ section, query, language: lang }); }
    finally { submitting = false; }
  }
  const resultLike = $derived(Array.isArray(messages) && /^exam_result_/.test(String((messages[0] as any)?.createSurface?.surfaceId ?? '')));
</script>

{#if surface && runtime}
  {#if surface.profile === 'result'}
    <section class="a2ui-card a2ui-result" aria-label={t('Examination results')}>
      <A2UITree {surface} values={model} {language} onchange={updateValue} />
    </section>
  {:else}
    <section class="a2ui-card" aria-label={surface.profile === 'exam' ? t('Examination lookup form') : t('Government services form')}>
      <form onsubmit={submit}>
        <A2UITree {surface} values={model} {language} disabled={busy || submitting} {submitting} invalid={!!validation} describedby={validation ? validationId : undefined} onchange={updateValue} />
        {#if validation}<p id={validationId} class="a2ui-error" role="alert">{validation}</p>{/if}
      </form>
    </section>
  {/if}
{:else if surface && !failed}
  <p class="a2ui-text" role="status" aria-busy="true">{t('Working…')}</p>
{:else}
  <p class="a2ui-error" role="status">{t(resultLike ? 'These examination results could not be displayed safely.' : 'This interactive form could not be displayed safely. Ask Gov AI to show it again.')}</p>
{/if}
