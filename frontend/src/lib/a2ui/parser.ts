// Fail-closed policy layer for A2UI v1.0. It decides whether a surface may be
// shown at all, before @a2ui/web_core (see runtime.ts) ever processes it.
// Anything not explicitly allowed here is dropped: unknown components, unknown
// keys, literal values where a binding is required, untrusted surface ids and
// checks the server did not build.
import { FORM_SURFACE, parseFormSurface } from './form.ts';

export type A2UIMessage = Record<string, unknown>;
export type A2UIOption = { label: string; value: string };
export type A2UIBinding = { '@path': string };
export type A2UICheck = { condition: { '@call': 'required' | 'regex'; args: { value: A2UIBinding; pattern?: string } }; message: string };
export type A2UIComponent = {
  id: string; component: string; children?: string[]; text?: string | A2UIBinding; variant?: string;
  options?: A2UIOption[]; value?: A2UIBinding; label?: string; child?: string;
  action?: { event: { name: string; context: Record<string, A2UIBinding> } };
  '@checks'?: A2UICheck[];
};
export type A2UISurface = {
  surfaceId: string;
  profile: 'exam' | 'doenets' | 'result' | 'form' | 'sensitive';
  components: Map<string, A2UIComponent>;
  /** Initial data model. Picker paths hold string lists, text paths hold strings. */
  model: Record<string, string[] | string>;
};

export const A2UI_VERSION = '1.0';
export const A2UI_CATALOG = 'https://a2ui.org/specification/v1_0/catalogs/basic/catalog.json';
const examValues = new Set(['al', 'ol', 'scholarship']);
const serviceSections = new Set([
  'examresults', 'examcalendar', 'downloads', 'gallery', 'contactus', 'tellcommissioner',
  'procurementnotices', 'services', 'news', 'articles', 'evaluationreports', 'pastpapers',
  'otherexamresults', 'statistics', 'applicationcalledexams', 'resultsreleased',
]);
const languages = new Set(['en', 'si', 'ta']);
const profiles = [
  ['exam', /^exam_lookup_[a-f0-9]{24}$/],
  ['doenets', /^doenets_services_[a-f0-9]{24}$/],
  ['result', /^exam_result_[a-f0-9]{24}$/],
  ['sensitive', /^sensitive_value_[a-f0-9]{24}$/],
] as const;
const placeholderPattern = /^⟦pii:[a-z_]+:[0-9a-f]{32}⟧$/;
const componentKeys: Record<string, string[]> = {
  Column: ['id', 'component', 'children'],
  Row: ['id', 'component', 'children'],
  Text: ['id', 'component', 'text', 'variant'],
  ChoicePicker: ['id', 'component', 'label', 'variant', 'options', 'value', '@checks'],
  TextField: ['id', 'component', 'label', 'variant', 'value', '@checks'],
  Button: ['id', 'component', 'child', 'variant', 'action'],
};

export const knownComponents = Object.keys(componentKeys);
export const record = (value: unknown): value is Record<string, any> => !!value && typeof value === 'object' && !Array.isArray(value);
const boundedText = (value: unknown, limit = 500) => typeof value === 'string' && value.length <= limit;
const canonicalYear = (value: unknown): value is string => typeof value === 'string' && /^\d{4}(?:\(\d{4}\))?$/.test(value);
const hasKeys = (value: Record<string, unknown>, required: string[], optional: string[] = []) =>
  required.every(key => key in value) && Object.keys(value).every(key => required.includes(key) || optional.includes(key));
const binding = (value: unknown, path: string) => record(value) && hasKeys(value, ['@path']) && value['@path'] === path;
const picked = (value: unknown, allowed: (item: string) => boolean): string[] | null =>
  Array.isArray(value) && value.length <= 1 && value.every(item => typeof item === 'string' && allowed(item)) ? value : null;
const canonical = (value: unknown): string => Array.isArray(value) ? `[${value.map(canonical)}]`
  : record(value) ? `{${Object.keys(value).sort().map(key => `${JSON.stringify(key)}:${canonical(value[key])}`)}}` : JSON.stringify(value);
const sameJSON = (a: unknown, b: unknown) => canonical(a) === canonical(b);

// The only checks a surface may carry; the server builds exactly these.
function expectedChecks(path: string, exam: string): A2UICheck[] | null {
  const value = { '@path': path };
  if (path === '/exam') return [{ condition: { '@call': 'required', args: { value } }, message: 'Choose an examination.' }];
  if (path === '/year') return [{ condition: { '@call': 'required', args: { value } }, message: 'Choose an offered year.' }];
  if (path === '/index') return [{ condition: { '@call': 'regex', args: { value, pattern: exam === 'ol' ? '^\\d{8}$' : '^\\d{7}$' } }, message: 'Enter a valid index number.' }];
  return null;
}

const updateKeys = ['updateComponents', 'updateDataModel', 'deleteSurface'];
/** True when every message is an update or delete for an existing surface rather than a createSurface. */
export const isUpdateBatch = (input: unknown): input is A2UIMessage[] =>
  Array.isArray(input) && input.length > 0 && input.every(item => record(item) && updateKeys.some(key => key in item));
/** The surface id a message list creates, or '' when it creates none. */
export const surfaceIdOf = (input: unknown): string => String((Array.isArray(input) ? (input[0] as any)?.createSurface?.surfaceId : '') ?? '');

export function parseA2UI(input: unknown): A2UISurface | null {
  try {
    if (!Array.isArray(input) || input.length !== 1) return null;
    const [message] = input;
    if (!record(message) || !hasKeys(message, ['version', 'createSurface']) || message.version !== A2UI_VERSION || !record(message.createSurface)) return null;
    const create = message.createSurface;
    if (!hasKeys(create, ['surfaceId', 'catalogId', 'dataModel', 'components']) || create.catalogId !== A2UI_CATALOG) return null;
    const surfaceId = create.surfaceId;
    if (typeof surfaceId === 'string' && FORM_SURFACE.test(surfaceId)) return parseFormSurface(surfaceId, create);
    const profile = typeof surfaceId === 'string' ? profiles.find(([, pattern]) => pattern.test(surfaceId))?.[0] : undefined;
    if (!profile) return null;
    const sensitive = profile === 'sensitive';
    const result = profile === 'result' || sensitive;
    if (new TextEncoder().encode(JSON.stringify(message)).length > (result ? 131072 : 65536)) return null;
    if (!Array.isArray(create.components) || create.components.length > (result ? 200 : 30) || !record(create.dataModel)) return null;
    const model = create.dataModel;

    // Expected model shape and the exam the surface is about, per profile.
    let exam = '';
    if (profile === 'exam') {
      if (!hasKeys(model, ['exam', 'year', 'index']) || model.index !== '') return null;
      const examChoice = picked(model.exam, item => examValues.has(item));
      const yearChoice = picked(model.year, canonicalYear);
      if (!examChoice || !yearChoice || (!examChoice.length && yearChoice.length)) return null;
      exam = examChoice[0] ?? '';
    } else if (profile === 'doenets') {
      const section = picked(model.section, item => serviceSections.has(item));
      const language = picked(model.language, item => languages.has(item));
      if (!hasKeys(model, ['section', 'query', 'language']) || section?.length !== 1 || language?.length !== 1 || !boundedText(model.query, 200)) return null;
    } else if (sensitive) {
      // The value is never in the surface: only the handle the frontend uses to fetch it for its owner.
      if (!hasKeys(model, ['handle', 'value']) || typeof model.handle !== 'string' || !placeholderPattern.test(model.handle) || model.value !== '') return null;
    } else if (Object.keys(model).length) return null;

    const components = new Map<string, A2UIComponent>();
    const paths = new Map<string, string>();
    let buttons = 0;
    for (const raw of create.components) {
      if (!record(raw) || typeof raw.id !== 'string' || !/^[a-z][a-z0-9_]{0,40}$/.test(raw.id) || components.has(raw.id)) return null;
      const component = String(raw.component);
      const allowed = componentKeys[component];
      if (!allowed || !hasKeys(raw, allowed.filter(key => key !== '@checks'), ['@checks'])) return null;
      if (result ? !['Column', 'Row', 'Text'].includes(component) : component === 'Row') return null;
      if (component === 'Column' || component === 'Row') {
        if (!Array.isArray(raw.children) || raw.children.length > (result ? 200 : 20) || raw.children.some((id: unknown) => typeof id !== 'string')) return null;
      }
      if (component === 'Text') {
        const text = raw.text;
        if (sensitive && binding(text, '/value') && raw.variant === 'body') { components.set(raw.id, raw as A2UIComponent); continue; }
        if (typeof text !== 'string' || !boundedText(text, result ? 4000 : 500) || new TextEncoder().encode(text).length > (result ? 4000 : 2000) || !['body', 'caption'].includes(String(raw.variant))) return null;
      }
      if (component === 'ChoicePicker' || component === 'TextField') {
        const path = record(raw.value) ? String(raw.value['@path']) : '';
        if (!binding(raw.value, path) || !boundedText(raw.label) || raw.label.trim().length === 0 || paths.has(path)) return null;
        paths.set(path, raw.id);
        if (component === 'TextField' && (raw.variant !== 'shortText' || path !== (profile === 'exam' ? '/index' : '/query'))) return null;
        if (raw['@checks'] !== undefined && !sameJSON(raw['@checks'], expectedChecks(path, exam))) return null;
        if (profile === 'exam' && path === '/index' && raw['@checks'] === undefined) return null;
        if (profile === 'exam' && component === 'ChoicePicker' && raw['@checks'] === undefined) return null;
        if (profile === 'doenets' && raw['@checks'] !== undefined) return null;
      }
      if (component === 'ChoicePicker') {
        if (raw.variant !== 'mutuallyExclusive' || !Array.isArray(raw.options)) return null;
        const options = raw.options as unknown[];
        const path = raw.value['@path'];
        const dynamicYear = profile === 'exam' && path === '/year';
        const allowedValues = profile === 'exam' ? examValues : path === '/section' ? serviceSections : languages;
        if (profile === 'exam' ? !['/exam', '/year'].includes(path) : !['/section', '/language'].includes(path)) return null;
        if (!options.length || options.length > (dynamicYear ? 20 : allowedValues.size) || !options.every(option => record(option) && hasKeys(option, ['label', 'value']) && boundedText(option.label, dynamicYear ? 120 : 500) && option.label.trim().length > 0 && boundedText(option.value, 64))) return null;
        if (profile === 'doenets' && options.length !== allowedValues.size) return null;
        if (!options.every(option => dynamicYear ? canonicalYear((option as any).value) : allowedValues.has(String((option as any).value)))) return null;
        if (new Set(options.map(option => (option as any).value)).size !== options.length || new Set(options.map(option => (option as any).label)).size !== options.length) return null;
      }
      if (component === 'Button') {
        buttons++;
        const action = raw.action;
        const event = record(action) && hasKeys(action, ['event']) ? action.event : null;
        if (raw.variant !== 'primary' || typeof raw.child !== 'string' || !record(event) || !hasKeys(event, ['name', 'context']) || !record(event.context)) return null;
        const expected = profile === 'doenets' ? { readDoenetsService: ['section', 'query', 'language'] }
          : { prepareExamLookup: ['exam'], submitExamLookup: ['exam', 'year', 'index'] } as Record<string, string[]>;
        const fields = (expected as Record<string, string[]>)[String(event.name)];
        if (profile === 'result' || !fields || !hasKeys(event.context, fields) || !fields.every(field => binding(event.context[field], `/${field}`))) return null;
      }
      components.set(raw.id, raw as A2UIComponent);
    }

    const root = components.get('root');
    if (root?.component !== 'Column') return null;
    const visiting = new Set<string>(), visited = new Set<string>();
    const visit = (id: string): boolean => {
      const node = components.get(id);
      if (!node || visiting.has(id) || visited.has(id)) return false;
      visiting.add(id); visited.add(id);
      const refs = node.component === 'Column' || node.component === 'Row' ? node.children! : node.component === 'Button' ? [node.child!] : [];
      if (!refs.every(visit)) return false;
      visiting.delete(id); return true;
    };
    if (!visit('root') || visited.size !== components.size) return null;
    if (sensitive && !binding(components.get('value')?.text, '/value')) return null;
    if (result) return buttons === 0 ? { surfaceId, profile, components, model: sensitive ? { handle: String(model.handle) } : {} } : null;
    if (buttons !== 1 || [...components.values()].some(item => item.component === 'Button' && components.get(String(item.child))?.component !== 'Text')) return null;
    for (const path of paths.keys()) if (!(path.slice(1) in model)) return null;

    if (profile === 'exam') {
      const eventName = [...components.values()].find(item => item.component === 'Button')?.action?.event.name;
      if (!paths.has('/exam')) return null;
      if (exam === '') {
        if (paths.size !== 1 || eventName !== 'prepareExamLookup') return null;
      } else if (paths.size !== 3 || !paths.has('/year') || !paths.has('/index') || eventName !== 'submitExamLookup') return null;
      // A chosen exam or year must be one the surface offers.
      for (const path of ['/exam', '/year']) {
        const chosen = (model[path.slice(1)] as string[])[0];
        const options = [...components.values()].find(item => item.value?.['@path'] === path)?.options;
        if (chosen !== undefined && !options?.some(option => option.value === chosen)) return null;
      }
    } else if (paths.size !== 3 || !['/section', '/language', '/query'].every(path => paths.has(path))) return null;
    return { surfaceId, profile, components, model: model as A2UISurface['model'] };
  } catch { return null; }
}
