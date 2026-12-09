<script lang="ts">
  import A2UI from '../components/organisms/A2UI.svelte';
  import { a2uiExamples, rejectedExample } from './a2uiExamples';
  import type { AppLanguage } from '../lib/i18n';

  let theme = $state('light');
  let language = $state<AppLanguage>('en');
  let busy = $state(false);
  let revision = $state(0);
  let status = $state('');
  $effect(() => { document.documentElement.dataset.theme = theme; });
  async function demoAction() {
    status = 'Running a local demo action…';
    await new Promise(resolve => setTimeout(resolve, 800));
    status = 'Demo action completed locally. No data was sent or saved.';
  }
</script>

<svelte:head><title>A2UI component gallery · GOVAI</title></svelte:head>

<main class="gallery">
  <header>
    <a href="/">← Back to GOVAI</a>
    <p class="eyebrow">Development only</p>
    <h1>A2UI component gallery</h1>
    <p>Live examples of the A2UI v1.0 renderer and application styles. All data is fictional; actions stay in this page.</p>
  </header>
  <section class="toolbar" aria-label="Gallery controls">
    <label>Theme<select bind:value={theme}><option value="light">Light</option><option value="dark">Dark</option></select></label>
    <label>UI language<select bind:value={language}><option value="en">English</option><option value="si">සිංහල</option><option value="ta">தமிழ்</option></select></label>
    <label class="toggle"><input type="checkbox" bind:checked={busy} /> Busy / disabled forms</label>
    <button type="button" onclick={() => { revision++; status = ''; }}>Reset examples</button>
  </section>
  <p class="status" role="status">{status || 'Try the dropdowns, keyboard navigation, form validation, and theme controls.'}</p>
  <section class="inventory" aria-label="Supported components">
    <h2>Supported catalog</h2>
    <dl>
      <div><dt>Column / Row</dt><dd>Stacked layout; two-column result rows.</dd></div>
      <div><dt>Text</dt><dd>Body and caption variants; a heading is a body Text starting with <code>### </code>. Form captions are visually hidden; result captions are visible.</dd></div>
      <div><dt>ChoicePicker</dt><dd>Single selection bound to a string list, with a custom dropdown and keyboard controls.</dd></div>
      <div><dt>TextField</dt><dd>Short text bound to <code>/index</code> or <code>/query</code>.</dd></div>
      <div><dt>Button</dt><dd>Primary action with enabled, hover, focus, disabled, and submitting styles.</dd></div>
      <div><dt>@checks</dt><dd>Server-built <code>required</code> and <code>regex</code> checks run by the web_core runtime on submit.</dd></div>
    </dl>
    <p>Each example is a recorded surface from <code>lib/a2ui/fixtures</code>, the same JSON the Go builder is tested against. OTP, password, date, upload, and checkbox components are not part of the allowed catalog. Controls above are ordinary page controls.</p>
  </section>
  <div class="examples">
    {#key revision}
      {#each a2uiExamples as example (example.id)}
        <section class="example" aria-labelledby={`heading-${example.id}`}>
          <h2 id={`heading-${example.id}`}>{example.title}</h2>
          <p>{example.description}</p>
          <A2UI messages={example.messages} {language} {busy} onprepare={demoAction} onsubmit={demoAction} onservice={demoAction} />
        </section>
      {/each}
      <section class="example" aria-labelledby="heading-rejected">
        <h2 id="heading-rejected">{rejectedExample.title}</h2>
        <p>{rejectedExample.description}</p>
        <A2UI messages={rejectedExample.messages} {language} />
      </section>
    {/key}
  </div>
</main>

<style>
  .gallery { max-width: 1180px; margin: 0 auto; padding: 40px 24px 64px; }
  header { max-width: 760px; }
  header a { color: var(--link); }
  .eyebrow { margin-top: 32px; color: var(--accent); font-size: 12px; font-weight: 700; letter-spacing: .1em; text-transform: uppercase; }
  h1 { margin: 8px 0 12px; font-size: clamp(28px, 4vw, 40px); letter-spacing: -.04em; }
  h2 { margin: 0 0 10px; font-size: 18px; }
  p, dd { color: var(--text-secondary); line-height: 1.65; }
  .toolbar { display: flex; align-items: end; flex-wrap: wrap; gap: 20px; margin-top: 28px; padding: 20px; border: 1px solid var(--border); border-radius: 16px; background: var(--surface); }
  .toolbar label { display: grid; gap: 8px; font-size: 13px; }
  .toolbar select, .toolbar button { min-height: 42px; border: 1px solid var(--border); border-radius: 10px; background: var(--surface); padding: 9px 12px; }
  .toolbar .toggle { display: flex; align-items: center; min-height: 42px; }
  .toggle input { accent-color: var(--accent); }
  .status { min-height: 24px; font-size: 13px; }
  .inventory { margin: 28px 0; padding: 24px; border: 1px solid var(--border); border-radius: 20px; background: var(--surface); }
  dl { margin: 0; display: grid; gap: 12px; }
  dl div { display: grid; grid-template-columns: 150px 1fr; gap: 16px; }
  dt { font-weight: 700; }
  dd { margin: 0; }
  .inventory p { margin-bottom: 0; font-size: 13px; }
  .examples { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 24px; }
  .example { min-width: 0; padding: 24px; border: 1px solid var(--border); border-radius: 20px; }
  .example > p { font-size: 13px; margin-bottom: 20px; }
  .example :global(.a2ui-card) { margin: 0; }
  @media (max-width: 760px) {
    .gallery { padding: 24px 16px; }
    .examples { grid-template-columns: 1fr; }
    dl div { grid-template-columns: 1fr; gap: 4px; }
  }
</style>
