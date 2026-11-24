export type A2UIMessage = Record<string, unknown>;
export type A2UIOption = { label: string; value: string };
export type A2UIComponent = {
  id: string; component: string; children?: string[]; text?: string; variant?: string;
  options?: A2UIOption[]; value?: { path: string };
  label?: string; child?: string; action?: { event: { name: string; context: { surfaceId: string } } };
};
export type A2UISurface = {
  surfaceId: string;
  profile: 'exam' | 'doenets';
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
const exactKeys = (value: Record<string, unknown>, keys: string[]) => Object.keys(value).every(key => keys.includes(key)) && keys.every(key => key in value);

export function parseA2UI(input: unknown): A2UISurface | null {
  try {
    if (!Array.isArray(input) || input.length !== 3 || JSON.stringify(input).length > 65536) return null;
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
      : /^doenets_services_[a-f0-9]{24}$/.test(surfaceId) ? 'doenets' : null;
    if (!profile || !exactKeys(create, ['surfaceId', 'catalogId']) || !exactKeys(update, ['surfaceId', 'components']) || !exactKeys(data, ['surfaceId', 'path', 'value']) || create.catalogId !== allowedCatalog || update.surfaceId !== surfaceId || data.surfaceId !== surfaceId || data.path !== '/') return null;
    if (!Array.isArray(update.components) || update.components.length > 30 || !record(data.value)) return null;
    const components = new Map<string, A2UIComponent>();
    const choicePaths = new Set<string>();
    const textPaths = new Set<string>();
    let choiceCount = 0;
    let textCount = 0;
    let buttonCount = 0;
    for (const raw of update.components) {
      if (!record(raw) || typeof raw.id !== 'string' || !/^[a-z][a-z0-9_]{0,40}$/.test(raw.id) || components.has(raw.id) || !['Column', 'Text', 'ChoicePicker', 'TextField', 'Button'].includes(String(raw.component))) return null;
      const component = String(raw.component);
      if (component === 'Column' && (!exactKeys(raw, ['id', 'component', 'children', 'align']) || raw.align !== 'stretch' || !Array.isArray(raw.children) || raw.children.length > 20 || raw.children.some((id: unknown) => typeof id !== 'string'))) return null;
      if (component === 'Text' && (!exactKeys(raw, ['id', 'component', 'text', 'variant']) || !boundedText(raw.text) || !['body', 'caption', 'h3'].includes(String(raw.variant)))) return null;
      if (component === 'ChoicePicker') {
        if (!exactKeys(raw, ['id', 'component', 'variant', 'options', 'value']) || raw.variant !== 'mutuallyExclusive' || !Array.isArray(raw.options) || !record(raw.value) || !exactKeys(raw.value, ['path'])) return null;
        const options = raw.options as unknown[];
        if (options.length !== (profile === 'exam' ? examValues.size : raw.value.path === '/section' ? serviceSections.size : languages.size) || !options.every(option => record(option) && exactKeys(option, ['label', 'value']) && boundedText(option.label) && boundedText(option.value, 64))) return null;
        const allowedValues = profile === 'exam' ? examValues : raw.value.path === '/section' ? serviceSections : raw.value.path === '/language' ? languages : new Set<string>();
        if (!options.every(option => allowedValues.has(String((option as any).value))) || new Set(options.map(option => (option as any).value)).size !== options.length) return null;
        if (profile === 'exam' ? raw.value.path !== '/exam' : !['/section', '/language'].includes(String(raw.value.path))) return null;
        if (choicePaths.has(String(raw.value.path))) return null;
        choiceCount++;
        choicePaths.add(String(raw.value.path));
      }
      if (component === 'TextField') {
        if (!exactKeys(raw, ['id', 'component', 'label', 'variant', 'value']) || !boundedText(raw.label) || raw.variant !== 'shortText' || !record(raw.value) || !exactKeys(raw.value, ['path'])) return null;
        const path = raw.value.path;
        if (profile === 'exam' ? !['/year', '/indexNumber'].includes(String(path)) : path !== '/query') return null;
        if (textPaths.has(String(path))) return null;
        textCount++;
        textPaths.add(String(path));
      }
      if (component === 'Button') {
        buttonCount++;
        if (!exactKeys(raw, ['id', 'component', 'child', 'variant', 'action']) || typeof raw.child !== 'string' || raw.variant !== 'primary' || !record(raw.action) || !exactKeys(raw.action, ['event']) || !record(raw.action.event) || !record(raw.action.event.context) || !exactKeys(raw.action.event, ['name', 'context']) || !exactKeys(raw.action.event.context, ['surfaceId']) || raw.action.event.context.surfaceId !== surfaceId || raw.action.event.name !== (profile === 'exam' ? 'submitExamLookup' : 'readDoenetsService')) return null;
      }
      components.set(raw.id, raw as A2UIComponent);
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
      if (!exactKeys(model, ['exam', 'year']) && !(exactKeys(model, ['exam', 'year', 'indexNumber']) && model.indexNumber === '')) return null;
      if (!(model.exam === '' || examValues.has(String(model.exam))) || typeof model.year !== 'string' || !(model.year === '' || /^(19|20)\d{2}$/.test(model.year))) return null;
      const hasExamPicker = choicePaths.has('/exam');
      const hasYearField = textPaths.has('/year');
      if (hasExamPicker !== (model.exam === '') || hasYearField !== (model.year === '') || !textPaths.has('/indexNumber')) return null;
      if (choiceCount !== (hasExamPicker ? 1 : 0) || textCount !== (hasYearField ? 2 : 1)) return null;
      return { surfaceId, profile, components, model: { exam: String(model.exam), year: model.year, indexNumber: '' } };
    }
    const expectedChoices = ['/section', '/language'];
    const expectedTexts = ['/query'];
    if (choiceCount !== expectedChoices.length || choicePaths.size !== expectedChoices.length || expectedChoices.some(path => !choicePaths.has(path)) || textCount !== expectedTexts.length || textPaths.size !== expectedTexts.length || expectedTexts.some(path => !textPaths.has(path))) return null;
    if (!exactKeys(model, ['section', 'query', 'language']) || !serviceSections.has(String(model.section)) || !boundedText(model.query, 200) || !languages.has(String(model.language))) return null;
    return { surfaceId, profile, components, model: { section: String(model.section), query: String(model.query), language: String(model.language) } };
  } catch { return null; }
}
