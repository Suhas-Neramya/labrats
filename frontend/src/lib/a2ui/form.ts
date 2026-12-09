// Policy for forms the server builds from a tool's input schema (profile 'form').
// Exam and Department surfaces are fixed; these are generic, so the rules are
// structural instead: the same components and checks the Go builder emits
// (internal/a2ui/forms.go), every binding a flat top-level path, and a button
// whose event names the tool and carries bindings only.
import type { A2UIComponent, A2UISurface } from './parser.ts';

export const FORM_SURFACE = /^form_[a-f0-9]{24}$/;
const FIELD = /^[A-Za-z][A-Za-z0-9_]{0,40}$/;
const EVENT = /^(submit|next):([a-z][a-z0-9_]{0,63})$/;
const ID = /^[a-z][a-z0-9_]{0,40}$/;
const MAX_FIELDS = 20;

const record = (value: unknown): value is Record<string, any> => !!value && typeof value === 'object' && !Array.isArray(value);
const keysAre = (value: Record<string, unknown>, required: string[], optional: string[] = []) =>
  required.every(key => key in value) && Object.keys(value).every(key => required.includes(key) || optional.includes(key));
const text = (value: unknown, limit: number): value is string => typeof value === 'string' && value.length <= limit && new TextEncoder().encode(value).length <= limit * 4;
const binding = (value: unknown, path: string) => record(value) && keysAre(value, ['@path']) && value['@path'] === path;

function validChecks(checks: unknown, path: string): boolean {
  if (!Array.isArray(checks) || checks.length === 0 || checks.length > 5) return false;
  return checks.every(check => {
    if (!record(check) || !keysAre(check, ['condition', 'message']) || !text(check.message, 200) || !check.message) return false;
    const { condition } = check;
    if (!record(condition) || !keysAre(condition, ['@call', 'args']) || !record(condition.args)) return false;
    if (condition['@call'] === 'required') return keysAre(condition.args, ['value']) && binding(condition.args.value, path);
    if (condition['@call'] !== 'regex' || !keysAre(condition.args, ['value', 'pattern']) || !binding(condition.args.value, path)) return false;
    if (!text(condition.args.pattern, 300)) return false;
    try { new RegExp(condition.args.pattern); return true; } catch { return false; }
  });
}

export function parseFormSurface(surfaceId: string, create: Record<string, any>): A2UISurface | null {
  const model = create.dataModel, list = create.components;
  if (!record(model) || !Array.isArray(list) || list.length > MAX_FIELDS + 6) return null;
  if (new TextEncoder().encode(JSON.stringify(create)).length > 65536) return null;

  const components = new Map<string, A2UIComponent>();
  const paths = new Map<string, string>();
  let button: A2UIComponent | undefined;
  for (const raw of list) {
    if (!record(raw) || typeof raw.id !== 'string' || !ID.test(raw.id) || components.has(raw.id)) return null;
    const kind = String(raw.component);
    if (kind === 'Column') {
      if (!keysAre(raw, ['id', 'component', 'children']) || !Array.isArray(raw.children) || raw.children.length > MAX_FIELDS + 4 || raw.children.some((id: unknown) => typeof id !== 'string')) return null;
    } else if (kind === 'Text') {
      if (!keysAre(raw, ['id', 'component', 'text', 'variant']) || !text(raw.text, 500) || !['body', 'caption'].includes(String(raw.variant))) return null;
    } else if (kind === 'ChoicePicker' || kind === 'TextField') {
      if (!keysAre(raw, ['id', 'component', 'label', 'variant', 'options', 'value'].filter(key => kind === 'ChoicePicker' || key !== 'options'), ['@checks'])) return null;
      if (!text(raw.label, 500) || !String(raw.label).trim()) return null;
      const path = record(raw.value) ? String(raw.value['@path']) : '';
      if (!path.startsWith('/') || !FIELD.test(path.slice(1)) || !binding(raw.value, path) || paths.has(path)) return null;
      paths.set(path, raw.id);
      if (raw['@checks'] !== undefined && !validChecks(raw['@checks'], path)) return null;
      const value = model[path.slice(1)];
      if (kind === 'TextField') {
        if (raw.variant !== 'shortText' || !text(value, 200)) return null;
      } else {
        const options = raw.options;
        if (raw.variant !== 'mutuallyExclusive' || !Array.isArray(options) || !options.length || options.length > 50) return null;
        if (!options.every(option => record(option) && keysAre(option, ['label', 'value']) && text(option.label, 500) && text(option.value, 500) && option.label.trim() && option.value)) return null;
        if (new Set(options.map(option => option.value)).size !== options.length) return null;
        if (!Array.isArray(value) || value.length > 1 || !value.every(item => options.some(option => option.value === item))) return null;
      }
    } else if (kind === 'Button') {
      if (button || !keysAre(raw, ['id', 'component', 'child', 'variant', 'action']) || raw.variant !== 'primary' || typeof raw.child !== 'string') return null;
      const action = raw.action, event = record(action) && keysAre(action, ['event']) ? action.event : null;
      if (!record(event) || !keysAre(event, ['name', 'context']) || !EVENT.test(String(event.name)) || !record(event.context)) return null;
      button = raw as A2UIComponent;
    } else return null;
    components.set(raw.id, raw as A2UIComponent);
  }
  if (!button) return null;

  // The data model, the bound fields and the button context describe the same set of fields.
  const context = button.action!.event.context;
  if (Object.keys(model).length !== paths.size || [...paths.keys()].some(path => !(path.slice(1) in model))) return null;
  if (Object.keys(context).length !== paths.size || [...paths.keys()].some(path => !binding(context[path.slice(1)], path))) return null;

  const root = components.get('root');
  if (root?.component !== 'Column') return null;
  const visiting = new Set<string>(), visited = new Set<string>();
  const visit = (id: string): boolean => {
    const node = components.get(id);
    if (!node || visiting.has(id) || visited.has(id)) return false;
    visiting.add(id); visited.add(id);
    const refs = node.component === 'Column' ? node.children! : node.component === 'Button' ? [node.child!] : [];
    if (!refs.every(visit)) return false;
    visiting.delete(id); return true;
  };
  if (!visit('root') || visited.size !== components.size) return null;
  if (components.get(String(button.child))?.component !== 'Text') return null;
  return { surfaceId, profile: 'form', components, model: model as A2UISurface['model'] };
}
