<script lang="ts">
  import { tick } from 'svelte';
  type Option = { value: string; label: string; lang?: string };
  let { value = '', options, label, placeholder = 'Choose an option', disabled = false, invalid = false, describedby, placement = 'bottom', compact = false, onchange }: {
    value?: string; options: Option[]; label: string; placeholder?: string; disabled?: boolean;
    invalid?: boolean; describedby?: string; placement?: 'top' | 'bottom'; compact?: boolean;
    onchange: (value: string) => void;
  } = $props();
  const id = $props.id();
  let trigger: HTMLButtonElement;
  let menu: HTMLDivElement;
  let open = $state(false);
  let active = $state(0);
  let position = $state('');
  let search = '';
  let searchTime = 0;
  const selected = $derived(options.find(option => option.value === value));
  $effect(() => { if (disabled) close(); });
  function close() { menu?.hidePopover(); open = false; }
  async function show() {
    if (disabled || !options.length) return;
    active = Math.max(0, options.findIndex(option => option.value === value));
    open = true;
    menu.showPopover();
    await tick();
    const rect = trigger.getBoundingClientRect();
    const gap = 6;
    const below = window.innerHeight - rect.bottom - gap - 8;
    const above = rect.top - gap - 8;
    const up = placement === 'top' ? above >= Math.min(menu.scrollHeight, 240) || above > below : below < Math.min(menu.scrollHeight, 240) && above > below;
    const width = Math.min(Math.max(rect.width, 180), window.innerWidth - 16);
    position = `left:${Math.max(8, Math.min(rect.left, window.innerWidth - width - 8))}px;width:${width}px;max-height:${Math.max(0, Math.min(280, up ? above : below))}px;${up ? `bottom:${window.innerHeight - rect.top + gap}px;top:auto` : `top:${rect.bottom + gap}px;bottom:auto`}`;
    await tick();
    reveal();
  }
  function reveal() { menu?.querySelector('[data-active="true"]')?.scrollIntoView({ block: 'nearest' }); }
  function choose(index: number) { onchange(options[index].value); close(); trigger.focus(); }
  async function keydown(event: KeyboardEvent) {
    if (event.key === 'Tab') { close(); return; }
    if (event.key === 'Escape') { close(); return; }
    if (['ArrowDown', 'ArrowUp', 'Home', 'End', 'Enter', ' '].includes(event.key)) {
      event.preventDefault();
      if (!open) { await show(); return; }
      if (event.key === 'Enter' || event.key === ' ') { choose(active); return; }
      active = event.key === 'Home' ? 0 : event.key === 'End' ? options.length - 1 : (active + (event.key === 'ArrowDown' ? 1 : -1) + options.length) % options.length;
    } else if (event.key.length === 1 && !event.ctrlKey && !event.metaKey && !event.altKey) {
      event.preventDefault();
      if (!open) await show();
      search = Date.now() - searchTime > 700 ? event.key : search + event.key;
      searchTime = Date.now();
      const index = options.findIndex(option => option.label.toLocaleLowerCase().startsWith(search.toLocaleLowerCase()));
      if (index >= 0) active = index;
    }
    await tick(); reveal();
  }
</script>

<svelte:window onresize={close} />
<svelte:document onscrollcapture={(event) => { if (open && event.target instanceof Node && !menu.contains(event.target)) close(); }} />
<div class="custom-dropdown" class:compact>
  <button bind:this={trigger} type="button" class="dropdown-trigger" role="combobox" aria-label={label} aria-expanded={open} aria-controls={`${id}-menu`} aria-haspopup="listbox" aria-activedescendant={open ? `${id}-${active}` : undefined} aria-invalid={invalid || undefined} aria-describedby={describedby} {disabled} onkeydown={keydown} onclick={() => open ? close() : show()}>
    <span class="dropdown-value" lang={selected?.lang}>{selected?.label ?? placeholder}</span>
    <svg class="dropdown-chevron" class:expanded={open} viewBox="0 0 24 24" aria-hidden="true"><path d="m7 10 5 5 5-5" /></svg>
  </button>
  <div bind:this={menu} id={`${id}-menu`} class="dropdown-menu" popover="auto" role="listbox" aria-label={label} style={position} ontoggle={(event) => { open = event.newState === 'open'; }}>
    {#each options as option, index (option.value)}
      <button type="button" tabindex="-1" id={`${id}-${index}`} role="option" aria-selected={option.value === value} data-active={index === active} class="dropdown-option" lang={option.lang} onpointermove={() => active = index} onmousedown={(event) => event.preventDefault()} onclick={() => choose(index)}>
        <span>{option.label}</span>{#if option.value === value}<svg viewBox="0 0 24 24" aria-hidden="true"><path d="m5 12 4 4L19 6" /></svg>{/if}
      </button>
    {/each}
  </div>
</div>
