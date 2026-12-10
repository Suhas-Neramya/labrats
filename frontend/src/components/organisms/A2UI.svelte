<script lang="ts">
  import A2UITree from '../a2ui/A2UITree.svelte';
  import SensitiveValue from '../a2ui/SensitiveValue.svelte';
  import { untrack } from 'svelte';
  import { parseA2UI, surfaceIdOf } from '../../lib/a2ui/parser.ts';
  import type { A2UIMessage, A2UISurface } from '../../lib/a2ui/parser.ts';
  import type { A2UIRuntime } from '../../lib/a2ui/runtime.ts';
  import { formValues, parseFormEvent, type FormEvent } from '../../lib/a2ui/forms.ts';
  import { createProtectedWriter, protectedPaths } from '../../lib/a2ui/protected.ts';
  import { translate, type AppLanguage } from '../../lib/i18n';
  type ExamInput = { exam: string; year: string; indexNumber: string };
  type ExamPreparation = { exam: string; year?: string };
  type ServiceInput = { section: string; query: string; language: string };
  let {
    messages,
    updates = [],
    onsubmit,
    onprepare,
    onservice,
    onform,
    busy = false,
    language = 'en',
  }: {
    messages: A2UIMessage[];
    /** Update messages already folded into `messages`; the mounted surface applies them in place. */
    updates?: A2UIMessage[];
    onsubmit?: (data: ExamInput) => void | Promise<void>;
    onprepare?: (data: ExamPreparation) => void | Promise<void>;
    onservice?: (data: ServiceInput) => void | Promise<void>;
    /** A generated form: the host keeps multi-step values (advanceForm) and calls submitForm on the last step. */
    onform?: (event: FormEvent, values: Record<string, string>) => void | 'reset' | Promise<void | 'reset'>;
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
  const surfaceId = $derived(surfaceIdOf(messages));
  let applied = 0;
  // A new surface (a different id) builds a new runtime. Changes to the same surface arrive as `updates` below.
  $effect(() => {
    surfaceId;
    const input = untrack(() => messages);
    const seen = untrack(() => updates.length);
    let cancelled = false;
    runtime = null;
    writer = undefined;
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
      applied = seen;
      model = { ...next.surface.model, ...(next.surface.profile === 'doenets' ? { language: [language] } : {}) };
    }).catch(() => { if (!cancelled) failed = true; });
    return () => { cancelled = true; runtime?.dispose(); };
  });
  $effect(() => {
    const list = updates;
    const live = runtime;
    if (live && list.length < applied) applied = list.length;
    if (!live || list.length <= applied) return;
    const fresh = list.slice(applied);
    applied = list.length;
    validation = '';
    if (live.apply(fresh)) { model = live.values(); return; }
    // The live surface may be half updated: rebuild it from the saved snapshot, which the policy layer already accepted.
    void import('../../lib/a2ui/runtime.ts').then(({ createRuntime }) => {
      const next = createRuntime(messages);
      if (!next || runtime !== live) { next?.dispose(); if (!next) failed = true; return; }
      live.dispose(); runtime = next; model = next.values();
    }).catch(() => { failed = true; });
  });

  function updateValue(path: string, value: string[] | string) {
    const changed = path === '/exam' && String((model.exam as string[] | undefined)?.[0]) !== String((value as string[])[0]);
    runtime?.set(path, value);
    model = { ...model, [path.slice(1)]: value };
    // Choosing another examination asks the server to update this same form (year list, index rules).
    if (changed && surface?.profile === 'exam' && offered('/exam', (value as string[])[0]) && onprepare && !submitting && !busy) void prepare();
  }

  // Protected fields: the value goes to the backend and only a handle enters the model. Submit waits for stores still running.
  let writer: ReturnType<typeof createProtectedWriter> | undefined;
  function protect(path: string, value: string): Promise<string> {
    const tool = parseFormEvent(button?.action?.event.name ?? '')?.tool;
    if (!tool || !runtime) return Promise.resolve('unavailable');
    writer ??= createProtectedWriter(tool, updateValue);
    return writer.commit(path, value).then(result => result.ok ? '' : result.error);
  }

  async function prepare() {
    if (!runtime || !onprepare) return;
    const exam = (runtime.get('/exam') as string[] | undefined)?.[0];
    const year = (runtime.get('/year') as string[] | undefined)?.[0];
    if (!exam) return;
    validation = '';
    submitting = true;
    try { await onprepare({ exam, ...(year && offered('/year', year) ? { year } : {}) }); }
    finally { submitting = false; }
  }

  const button = $derived(surface ? [...surface.components.values()].find(component => component.component === 'Button') : undefined);
  const offered = (path: string, value: unknown) => [...(surface?.components.values() ?? [])].find(component => component.component === 'ChoicePicker' && component.value?.['@path'] === path)?.options?.some(option => option.value === value) ?? false;

  async function submit(event: SubmitEvent) {
    event.preventDefault();
    if (!surface || !runtime || !button || submitting || busy) return;
    if (surface.profile === 'form') {
      await writer?.settled();
      for (const component of surface.components.values()) {
        const failed = runtime.failures(component)[0];
        if (failed) { validation = t(failed); return; }
      }
      const formEvent = parseFormEvent(button.action?.event.name ?? '');
      if (!formEvent || !onform) return;
      validation = '';
      submitting = true;
      try {
        if (await onform(formEvent, formValues(runtime.context(button))) === 'reset') for (const path of protectedPaths(surface)) void protect(path, '');
      }
      finally { submitting = false; }
      return;
    }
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
        await prepare();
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
  // A result card is named by its own heading, so a request receipt is not announced as examination results.
  const resultLabel = $derived((() => { const title = surface?.components.get('title')?.text; return typeof title === 'string' && title.startsWith('### ') ? title.slice(4) : 'Examination results'; })());
  const resultLike = $derived(Array.isArray(messages) && /^exam_result_/.test(String((messages[0] as any)?.createSurface?.surfaceId ?? '')));
</script>

{#if surface && runtime && runtime.surface.surfaceId === surface.surfaceId}
  {#if surface.profile === 'sensitive'}
    <SensitiveValue handle={surface.model.handle as string} label={(() => { const text = surface.components.get('label')?.text; return typeof text === 'string' ? text : 'Your value'; })()} {language} />
  {:else if surface.profile === 'result'}
    <section class="a2ui-card a2ui-result" aria-label={t(resultLabel)}>
      <A2UITree {surface} values={model} {language} onchange={updateValue} />
    </section>
  {:else}
    <section class="a2ui-card" aria-label={surface.profile === 'exam' ? t('Examination lookup form') : t('Government services form')}>
      <form onsubmit={submit}>
        <A2UITree {surface} values={model} {language} disabled={busy || submitting} {submitting} invalid={!!validation} describedby={validation ? validationId : undefined} onchange={updateValue} onprotect={protect} />
        {#if validation}<p id={validationId} class="a2ui-error" role="alert">{validation}</p>{/if}
      </form>
    </section>
  {/if}
{:else if surface && !failed}
  <!-- A new surface is drawn only once its own runtime exists; until then the old model must not meet the new components. -->
  <p class="a2ui-text" role="status" aria-busy="true">{t('Working…')}</p>
{:else}
  <p class="a2ui-error" role="status">{t(resultLike ? 'These examination results could not be displayed safely.' : 'This interactive form could not be displayed safely. Ask Gov AI to show it again.')}</p>
{/if}
