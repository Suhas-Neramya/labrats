<script lang="ts">
  import { parseA2UI } from './a2ui';
  import type { A2UIComponent, A2UIMessage, A2UISurface } from './a2ui';
  type ExamInput = { exam: string; year: string; indexNumber: string };
  type ServiceInput = { section: string; query: string; language: string };
  let {
    messages,
    onsubmit,
    onservice,
    busy = false,
  }: {
    messages: A2UIMessage[];
    onsubmit?: (data: ExamInput) => void | Promise<void>;
    onservice?: (data: ServiceInput) => void | Promise<void>;
    busy?: boolean;
  } = $props();
  let surface = $state<A2UISurface | null>(null);
  let model = $state<Record<string, string>>({});
  let validation = $state('');
  let submitting = $state(false);
  $effect(() => {
    const next = parseA2UI(messages);
    surface = next;
    model = next ? { ...next.model } : {};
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
      const indexNumber = model.indexNumber.trim();
      if (!['al', 'ol', 'scholarship'].includes(exam) || !/^(19|20)\d{2}$/.test(year ?? '') || !new RegExp(exam === 'ol' ? '^\\d{8}$' : '^\\d{7}$').test(indexNumber)) {
        validation = 'Enter a four digit year and a valid index number.';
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
      validation = 'Choose a listed service and language, and keep your search under 200 characters.';
      return;
    }
    if (!onservice) return;
    validation = '';
    submitting = true;
    try { await onservice({ section, query, language }); }
    finally { submitting = false; }
  }

  function labelFor(component: A2UIComponent) {
    return component.label ?? (component.value?.path === '/exam' ? 'Examination' : component.value?.path === '/section' ? 'Government service' : component.value?.path === '/language' ? 'Language' : '');
  }
</script>

{#if surface}
  {@const activeSurface = surface}
  {#snippet render(id: string)}
    {@const component = activeSurface.components.get(id)!}
    {#if component.component === 'Column'}
      <div class="a2ui-column">{#each component.children ?? [] as child}<div class="a2ui-item">{@render render(child)}</div>{/each}</div>
    {:else if component.component === 'Text'}
      {#if component.variant === 'h3'}<h3 class="a2ui-title">{component.text}</h3>{:else if component.variant === 'caption'}<p class="a2ui-label">{component.text}</p>{:else}<p>{component.text}</p>{/if}
    {:else if component.component === 'ChoicePicker'}
      <label class="a2ui-control">{labelFor(component)}<select value={model[component.value!.path.slice(1)]} aria-label={labelFor(component)} onchange={(event) => updateValue(component.value!.path, event.currentTarget.value)}>{#each component.options ?? [] as option (option.value)}<option value={option.value}>{option.label}</option>{/each}</select></label>
    {:else if component.component === 'TextField'}
      <label class="a2ui-control">{component.label}<input type="text" value={model[component.value!.path.slice(1)]} maxlength={component.value!.path === '/year' ? 4 : component.value!.path === '/indexNumber' ? (model.exam === 'ol' ? 8 : 7) : 200} autocomplete="off" oninput={(event) => updateValue(component.value!.path, event.currentTarget.value)} /></label>
    {:else if component.component === 'Button'}
      <button class="a2ui-submit" type="submit" disabled={busy || submitting}>{submitting ? 'Working…' : activeSurface.components.get(String(component.child))?.text ?? 'Continue'}</button>
    {/if}
  {/snippet}
  <section class="a2ui-card" aria-label={surface.profile === 'exam' ? 'Examination lookup form' : 'Government services form'}>
    <form onsubmit={submit}>
      {@render render('root')}
      {#if validation}<p class="a2ui-error" role="alert">{validation}</p>{/if}
    </form>
  </section>
{:else}
  <p class="a2ui-error" role="status">This interactive form could not be displayed safely. Ask Gov AI to show it again.</p>
{/if}
