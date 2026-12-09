// Runs a surface that parser.ts already accepted on @a2ui/web_core: the
// MessageProcessor validates it against the Basic catalog v1, the DataModel
// holds the values, and a DataContext evaluates @checks and action contexts.
// Loaded with import() so the library stays out of the first page load.
import { DataContext, MessageProcessor } from '@a2ui/web_core';
import { basicCatalog } from '@a2ui/web_core/catalogs/basic/v1';
import { parseA2UI } from './parser.ts';
import { foldUpdates } from './updates.ts';
import type { A2UIComponent, A2UIMessage, A2UISurface } from './parser.ts';

export type A2UIRuntime = {
  /** The surface as it stands now, after any updates. */
  readonly surface: A2UISurface;
  get(path: string): unknown;
  set(path: string, value: unknown): void;
  /** Messages of the component's @checks that currently fail. */
  failures(component: A2UIComponent): string[];
  /** Resolves an action context's bindings against the current data model. */
  context(component: A2UIComponent): Record<string, unknown>;
  /** Every bound value the surface shows, by data model key. */
  values(): Record<string, string[] | string>;
  /**
   * Applies updateComponents / updateDataModel messages to this same surface
   * through the web_core processor. Returns false, leaving the surface as it
   * was, when the policy layer refuses them (or web_core fails: then rebuild).
   * Typed values survive; picker values the surface no longer offers are cleared.
   */
  apply(updates: A2UIMessage[]): boolean;
  dispose(): void;
};

// A validation call resolves to { valid, message? }; a logic call to a boolean.
const passes = (result: unknown) => result === true || (typeof result === 'object' && result !== null && (result as { valid?: unknown }).valid === true);

/** Returns null when the policy layer or web_core rejects the surface. */
export function createRuntime(messages: A2UIMessage[]): A2UIRuntime | null {
  let surface = parseA2UI(messages);
  if (!surface) return null;
  let snapshot = messages;
  const processor = new MessageProcessor([basicCatalog]);
  try {
    if (processor.processMessagesWithErrors(messages).length) { processor.dispose(); return null; }
    const model = processor.getSurface(surface.surfaceId);
    if (!model) { processor.dispose(); return null; }
    const data = new DataContext(model, '/');
    return {
      get surface() { return surface!; },
      get: (path) => model.dataModel.get(path),
      set: (path, value) => { model.dataModel.set(path, value); },
      failures: (component) => (component['@checks'] ?? []).filter(check => !passes(data.resolveDynamicValue(check.condition))).map(check => check.message),
      context: (component) => data.resolveDynamicValue<Record<string, unknown>>(component.action?.event.context ?? {}),
      values: () => Object.fromEntries([...surface!.components.values()].filter(item => item.value).map(item => [item.value!['@path'].slice(1), model.dataModel.get(item.value!['@path'])])) as Record<string, string[] | string>,
      apply: (updates) => {
        const next = foldUpdates(snapshot, updates);
        if (next?.kind !== 'updated') return false;
        const parsed = parseA2UI(next.snapshot);
        if (!parsed) return false;
        try {
          if (processor.processMessagesWithErrors(updates).length) return false;
          // v1.0 cannot delete a component; the ones the policy layer pruned leave the live surface here.
          for (const id of [...model.componentsModel.keys]) if (!parsed.components.has(id)) model.componentsModel.removeComponent(id);
          for (const item of parsed.components.values()) {
            const path = item.value?.['@path'];
            if (item.component !== 'ChoicePicker' || !path) continue;
            const live = model.dataModel.get(path);
            if (!Array.isArray(live) || !live.every(value => item.options?.some(option => option.value === value))) model.dataModel.set(path, []);
          }
        } catch { return false; }
        surface = parsed; snapshot = next.snapshot;
        return true;
      },
      dispose: () => processor.dispose(),
    };
  } catch {
    processor.dispose();
    return null;
  }
}
