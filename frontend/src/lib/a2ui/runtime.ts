// Runs a surface that parser.ts already accepted on @a2ui/web_core: the
// MessageProcessor validates it against the Basic catalog v1, the DataModel
// holds the values, and a DataContext evaluates @checks and action contexts.
// Loaded with import() so the library stays out of the first page load.
import { DataContext, MessageProcessor } from '@a2ui/web_core';
import { basicCatalog } from '@a2ui/web_core/catalogs/basic/v1';
import { parseA2UI } from './parser.ts';
import type { A2UIComponent, A2UIMessage, A2UISurface } from './parser.ts';

export type A2UIRuntime = {
  surface: A2UISurface;
  get(path: string): unknown;
  set(path: string, value: unknown): void;
  /** Messages of the component's @checks that currently fail. */
  failures(component: A2UIComponent): string[];
  /** Resolves an action context's bindings against the current data model. */
  context(component: A2UIComponent): Record<string, unknown>;
  dispose(): void;
};

// A validation call resolves to { valid, message? }; a logic call to a boolean.
const passes = (result: unknown) => result === true || (typeof result === 'object' && result !== null && (result as { valid?: unknown }).valid === true);

/** Returns null when the policy layer or web_core rejects the surface. */
export function createRuntime(messages: A2UIMessage[]): A2UIRuntime | null {
  const surface = parseA2UI(messages);
  if (!surface) return null;
  const processor = new MessageProcessor([basicCatalog]);
  try {
    if (processor.processMessagesWithErrors(messages).length) { processor.dispose(); return null; }
    const model = processor.getSurface(surface.surfaceId);
    if (!model) { processor.dispose(); return null; }
    const data = new DataContext(model, '/');
    return {
      surface,
      get: (path) => model.dataModel.get(path),
      set: (path, value) => { model.dataModel.set(path, value); },
      failures: (component) => (component['@checks'] ?? []).filter(check => !passes(data.resolveDynamicValue(check.condition))).map(check => check.message),
      context: (component) => data.resolveDynamicValue<Record<string, unknown>>(component.action?.event.context ?? {}),
      dispose: () => processor.dispose(),
    };
  } catch {
    processor.dispose();
    return null;
  }
}
