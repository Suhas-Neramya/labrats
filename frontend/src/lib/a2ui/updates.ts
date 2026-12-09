// Policy for A2UI v1.0 update messages (updateComponents, updateDataModel,
// deleteSurface). The messages must come from the trusted tool-result path and
// name a surface that already exists. They are folded onto that surface's
// createSurface snapshot and the result goes through parseA2UI again, so an
// update can never produce anything a createSurface could not. Whatever fails is
// dropped whole and the surface stays as it was. @a2ui/web_core then applies the
// same messages to the live surface (see runtime.ts).
import { knownComponents, parseA2UI, record } from './parser.ts';
import type { A2UIMessage } from './parser.ts';

export type UpdateOutcome = { kind: 'updated'; snapshot: A2UIMessage[] } | { kind: 'deleted' } | null;

const MAX_MESSAGES = 20;
const MAX_BYTES = 131072;
// JSON, not structuredClone: the saved surface is a Svelte $state proxy in the browser, which structuredClone refuses.
const clone = <T>(value: T): T => JSON.parse(JSON.stringify(value));
const modelKey = /^\/[A-Za-z][A-Za-z0-9_]{0,40}$/;
const onlyKeys = (value: Record<string, unknown>, required: string[], optional: string[] = []) =>
  required.every(key => key in value) && Object.keys(value).every(key => required.includes(key) || optional.includes(key));

/** Component ids that are unreachable from root; they are removed because v1.0 has no way to delete a component. */
function reachable(components: Map<string, any>): Set<string> {
  const seen = new Set<string>();
  const visit = (id: unknown) => {
    if (typeof id !== 'string' || seen.has(id) || !components.has(id)) return;
    seen.add(id);
    const node = components.get(id);
    for (const child of Array.isArray(node.children) ? node.children : []) visit(child);
    if (node.child !== undefined) visit(node.child);
  };
  visit('root');
  return seen;
}

/** Applies update messages to a trusted snapshot. Returns the new snapshot, `deleted`, or null when anything is not allowed. */
export function foldUpdates(snapshot: A2UIMessage[], updates: unknown): UpdateOutcome {
  try {
    const current = parseA2UI(snapshot);
    if (!current || !Array.isArray(updates) || updates.length === 0 || updates.length > MAX_MESSAGES) return null;
    if (new TextEncoder().encode(JSON.stringify(updates)).length > MAX_BYTES) return null;
    // Result cards are static: only deleting one is allowed.
    if (current.profile === 'result' && !(updates.length === 1 && record(updates[0]) && 'deleteSurface' in updates[0])) return null;
    const base = (snapshot[0] as any).createSurface;
    const components = new Map<string, any>(base.components.map((item: any) => [item.id, clone(item)]));
    let model: Record<string, unknown> = clone(base.dataModel);
    for (const [index, message] of updates.entries()) {
      if (!record(message) || message.version !== '1.0') return null;
      const types = Object.keys(message).filter(key => key !== 'version');
      if (types.length !== 1 || Object.keys(message).length !== 2) return null;
      const payload = message[types[0]];
      if (!record(payload) || payload.surfaceId !== current.surfaceId) return null;
      if (types[0] === 'deleteSurface') return onlyKeys(payload, ['surfaceId']) && index === updates.length - 1 ? { kind: 'deleted' } : null;
      if (types[0] === 'updateComponents') {
        if (!onlyKeys(payload, ['surfaceId', 'components']) || !Array.isArray(payload.components) || payload.components.length === 0 || payload.components.length > 200) return null;
        for (const item of payload.components) {
          if (!record(item) || typeof item.id !== 'string' || !knownComponents.includes(item.component)) return null;
          components.set(item.id, clone(item));
        }
      } else if (types[0] === 'updateDataModel') {
        if (!onlyKeys(payload, ['surfaceId', 'value'], ['path'])) return null;
        if (payload.path === undefined || payload.path === '') {
          if (!record(payload.value)) return null;
          model = clone(payload.value);
        } else {
          if (typeof payload.path !== 'string' || !modelKey.test(payload.path) || !(payload.path.slice(1) in model)) return null;
          model[payload.path.slice(1)] = clone(payload.value);
        }
      } else return null;
    }
    const keep = reachable(components);
    const next: A2UIMessage[] = [{
      version: '1.0',
      createSurface: {
        surfaceId: current.surfaceId, catalogId: base.catalogId, dataModel: model,
        components: [...components.values()].filter(item => keep.has(item.id)),
      },
    }];
    return parseA2UI(next) ? { kind: 'updated', snapshot: next } : null;
  } catch { return null; }
}
