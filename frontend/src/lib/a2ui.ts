export type A2UIMessage = Record<string, unknown>;
export type A2UIOption = { label: string; value: string };
export type A2UIComponent = {
  id: string; component: string; children?: string[]; text?: string; variant?: string;
  options?: A2UIOption[]; value?: { path: string };
  label?: string; child?: string; action?: { event: { name: string; context: { surfaceId: string } } };
};
export type A2UISurface = {
  surfaceId: string;
  profile: 'exam' | 'doenets' | 'result';
  components: Map<string, A2UIComponent>;
  model: Record<string, string>;
};

const allowedCatalog = 'https://a2ui.org/specification/v0_9/catalogs/basic/catalog.json';
const examValues = new Set(['al', 'ol', 'scholarship']);
const serviceSections = new Set([
  'examresults', 'examcalendar', 'downloads', 'gallery', 'contactus', 'tellcommissioner',
  'procurementnotices', 'services', 'news', 'articles', 'evaluationreports', 'pastpapers',
  'otherexamresults', 'statistics', 'applicationcalledexams', 'resultsreleased',
]);
const languages = new Set(['en', 'si', 'ta']);

const record = (value: unknown): value is Record<string, any> => !!value && typeof value === 'object' && !Array.isArray(value);
const boundedText = (value: unknown, limit = 500) => typeof value === 'string' && value.length <= limit;
const canonicalYear = (value: unknown): value is string => typeof value === 'string' && /^\d{4}(?:\(\d{4}\))?$/.test(value);
const exactKeys = (value: Record<string, unknown>, keys: string[]) => Object.keys(value).every(key => keys.includes(key)) && keys.every(key => key in value);

export function parseA2UI(input: unknown): A2UISurface | null {
  try {
    if (!Array.isArray(input) || input.length !== 3) return null;
    const [created, updated, modeled] = input;
    if (![created, updated, modeled].every(m => record(m) && m.version === 'v0.9.1')) return null;
    const create = (created as A2UIMessage).createSurface as Record<string, unknown>;
    const update = (updated as A2UIMessage).updateComponents as Record<string, unknown>;
    const data = (modeled as A2UIMessage).updateDataModel as Record<string, unknown>;
    if (!record(create) || !record(update) || !record(data) || Object.keys(created as object).length !== 2 || Object.keys(updated as object).length !== 2 || Object.keys(modeled as object).length !== 2) return null;
    const surfaceId = create.surfaceId;
    if (typeof surfaceId !== 'string') return null;
    const profile = /^exam_lookup_[a-f0-9]{24}$/.test(surfaceId)
      ? 'exam'
      : /^doenets_services_[a-f0-9]{24}$/.test(surfaceId) ? 'doenets'
        : /^exam_result_[a-f0-9]{24}$/.test(surfaceId) ? 'result' : null;
    if (input.reduce((size, message) => size + new TextEncoder().encode(JSON.stringify(message)).length, 0) > (profile === 'result' ? 131072 : 65536)) return null;
    if (!profile || !exactKeys(create, ['surfaceId', 'catalogId']) || !exactKeys(update, ['surfaceId', 'components']) || !exactKeys(data, ['surfaceId', 'path', 'value']) || create.catalogId !== allowedCatalog || update.surfaceId !== surfaceId || data.surfaceId !== surfaceId || data.path !== '/') return null;
    if (!Array.isArray(update.components) || update.components.length > (profile === 'result' ? 200 : 30) || !record(data.value)) return null;
    const components = new Map<string, A2UIComponent>();
    const choicePaths = new Set<string>();
    const textPaths = new Set<string>();
    let choiceCount = 0;
    let textCount = 0;
    let buttonCount = 0;
    let rowCount = 0;
    for (const raw of update.components) {
      if (!record(raw) || typeof raw.id !== 'string' || !/^[a-z][a-z0-9_]{0,40}$/.test(raw.id) || components.has(raw.id) || !['Column', 'Row', 'Text', 'ChoicePicker', 'TextField', 'Button'].includes(String(raw.component))) return null;
      const component = String(raw.component);
      if (component === 'Column' || component === 'Row') {
        if (!exactKeys(raw, ['id', 'component', 'children', 'align']) || raw.align !== 'stretch' || !Array.isArray(raw.children) || raw.children.length > (profile === 'result' ? 200 : 20) || raw.children.some((id: unknown) => typeof id !== 'string')) return null;
        if (component === 'Row') rowCount++;
        if (profile !== 'result' && component !== 'Column') return null;
      }
      if (component === 'Text' && (!exactKeys(raw, ['id', 'component', 'text', 'variant']) || !boundedText(raw.text, profile === 'result' ? 4000 : 500) || !['body', 'caption', 'h3'].includes(String(raw.variant)))) return null;
      if (profile === 'result' && component === 'Text' && new TextEncoder().encode(raw.text as string).length > 4000) return null;
      if (profile === 'result' && !['Column', 'Row', 'Text'].includes(component)) return null;
      if (component === 'ChoicePicker') {
        if (!exactKeys(raw, ['id', 'component', 'variant', 'options', 'value']) || raw.variant !== 'mutuallyExclusive' || !Array.isArray(raw.options) || !record(raw.value) || !exactKeys(raw.value, ['path'])) return null;
        const options = raw.options as unknown[];
        const path = String(raw.value.path);
        const dynamicYear = profile === 'exam' && path === '/year';
        const allowedValues = profile === 'exam' ? examValues : path === '/section' ? serviceSections : path === '/language' ? languages : new Set<string>();
        if (!options.length || options.length > (dynamicYear ? 20 : profile === 'exam' ? 3 : path === '/section' ? 16 : 3) || !options.every(option => record(option) && exactKeys(option, ['label', 'value']) && boundedText(option.label, dynamicYear ? 120 : 500) && option.label.trim().length > 0 && boundedText(option.value, 64))) return null;
        if (profile === 'doenets' && options.length !== allowedValues.size) return null;
        if (profile === 'exam' && path === '/exam') {
          if (!options.every(option => allowedValues.has(String((option as any).value)))) return null;
        } else if (dynamicYear) {
          if (!options.every(option => canonicalYear((option as any).value))) return null;
        } else if (!options.every(option => allowedValues.has(String((option as any).value)))) return null;
        if (new Set(options.map(option => (option as any).value)).size !== options.length || new Set(options.map(option => (option as any).label)).size !== options.length) return null;
        if (profile === 'exam' ? !['/exam', '/year'].includes(path) : !['/section', '/language'].includes(path)) return null;
        if (choicePaths.has(String(raw.value.path))) return null;
        choiceCount++;
        choicePaths.add(String(raw.value.path));
      }
      if (component === 'TextField') {
        if (!exactKeys(raw, ['id', 'component', 'label', 'variant', 'value']) || !boundedText(raw.label) || raw.label.trim().length === 0 || raw.variant !== 'shortText' || !record(raw.value) || !exactKeys(raw.value, ['path'])) return null;
        const path = raw.value.path;
        if (profile === 'exam' ? path !== '/indexNumber' : path !== '/query') return null;
        if (textPaths.has(String(path))) return null;
        textCount++;
        textPaths.add(String(path));
      }
      if (component === 'Button') {
        buttonCount++;
        const allowedEvents = profile === 'exam' ? ['submitExamLookup', 'prepareExamLookup'] : ['readDoenetsService'];
        if (!exactKeys(raw, ['id', 'component', 'child', 'variant', 'action']) || typeof raw.child !== 'string' || raw.variant !== 'primary' || !record(raw.action) || !exactKeys(raw.action, ['event']) || !record(raw.action.event) || !record(raw.action.event.context) || !exactKeys(raw.action.event, ['name', 'context']) || !exactKeys(raw.action.event.context, ['surfaceId']) || raw.action.event.context.surfaceId !== surfaceId || !allowedEvents.includes(String(raw.action.event.name))) return null;
      }
      components.set(raw.id, raw as A2UIComponent);
    }
    if (profile === 'result') {
      if (buttonCount !== 0 || rowCount > 50 || !exactKeys(data.value, []) || !components.has('root') || components.get('root')?.component !== 'Column') return null;
      const visiting = new Set<string>(), visited = new Set<string>();
      const visit = (id: string): boolean => {
        if (visiting.has(id) || visited.has(id)) return false;
        const node = components.get(id);
        if (!node) return false;
        visiting.add(id);
        const refs = node.component === 'Column' || node.component === 'Row' ? node.children as string[] : [];
        if (refs.some(child => !visit(child))) return false;
        visiting.delete(id); visited.add(id); return true;
      };
      if (!visit('root') || visited.size !== components.size) return null;
      return { surfaceId, profile, components, model: {} };
    }
    if (buttonCount !== 1) return null;
    if (!components.has('root') || components.get('root')?.component !== 'Column') return null;
    if ([...components.values()].some(component => component.component === 'Button' && components.get(String(component.child))?.component !== 'Text')) return null;
    const visiting = new Set<string>(), visited = new Set<string>();
    const visit = (id: string): boolean => {
      if (visiting.has(id)) return false;
      if (visited.has(id)) return false;
      const node = components.get(id);
      if (!node) return false;
      visiting.add(id);
      const refs = node.component === 'Column' ? node.children as string[] : [];
      if (refs.some(child => !visit(child))) return false;
      visiting.delete(id); visited.add(id); return true;
    };
    if (!visit('root') || visited.size !== components.size) return null;
    const model = data.value as Record<string, unknown>;
    if (profile === 'exam') {
      if (!exactKeys(model, ['exam', 'year'])) return null;
      if (!(model.exam === '' || examValues.has(String(model.exam))) || !(model.year === '' || canonicalYear(model.year))) return null;
      const hasExamPicker = choicePaths.has('/exam');
      const hasYearPicker = choicePaths.has('/year');
      const hasIndex = textPaths.has('/indexNumber');
      const button = [...components.values()].find(component => component.component === 'Button');
      const eventName = button?.action?.event.name;
      if (hasExamPicker) {
        if (model.exam !== '' || model.year !== '' || hasYearPicker || hasIndex || choiceCount !== 1 || textCount !== 0 || eventName !== 'prepareExamLookup') return null;
      } else {
        if (!examValues.has(String(model.exam)) || !hasIndex || textCount !== 1 || choiceCount !== (model.year === '' ? 1 : 0) || hasYearPicker !== (model.year === '') || eventName !== 'submitExamLookup') return null;
        if (hasYearPicker && [...components.values()].some(component => component.component === 'ChoicePicker' && component.value?.path === '/year' && component.options?.some(option => option.value === model.year))) return null;
      }
      if (hasExamPicker !== (eventName === 'prepareExamLookup')) return null;
      return { surfaceId, profile, components, model: { exam: String(model.exam), year: model.year, indexNumber: '' } };
    }
    const expectedChoices = ['/section', '/language'];
    const expectedTexts = ['/query'];
    if (choiceCount !== expectedChoices.length || choicePaths.size !== expectedChoices.length || expectedChoices.some(path => !choicePaths.has(path)) || textCount !== expectedTexts.length || textPaths.size !== expectedTexts.length || expectedTexts.some(path => !textPaths.has(path))) return null;
    if (!exactKeys(model, ['section', 'query', 'language']) || !serviceSections.has(String(model.section)) || !boundedText(model.query, 200) || !languages.has(String(model.language))) return null;
    return { surfaceId, profile, components, model: { section: String(model.section), query: String(model.query), language: String(model.language) } };
  } catch { return null; }
}
