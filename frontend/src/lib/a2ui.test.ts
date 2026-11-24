import { test } from 'node:test';
import assert from 'node:assert/strict';
import { parseA2UI } from './a2ui.ts';

function form(exam = '', year = '') {
  const surfaceId = 'exam_lookup_0123456789abcdef01234567';
  const components: Record<string, unknown>[] = [{ id: 'root', component: 'Column', align: 'stretch', children: [] }];
  const children = (components[0] as { children: string[] }).children;
  components.push({ id: 'title', component: 'Text', text: 'Lookup', variant: 'h3' }); children.push('title');
  if (!exam) {
    components.push({ id: 'exam', component: 'ChoicePicker', variant: 'mutuallyExclusive', options: [{ label: 'A/L', value: 'al' }, { label: 'O/L', value: 'ol' }, { label: 'Scholarship', value: 'scholarship' }], value: { path: '/exam' } }); children.push('exam');
  }
  if (!year) { components.push({ id: 'year', component: 'TextField', label: 'Year', variant: 'shortText', value: { path: '/year' } }); children.push('year'); }
  components.push({ id: 'index', component: 'TextField', label: 'Index', variant: 'shortText', value: { path: '/indexNumber' } }); children.push('index');
  components.push({ id: 'button', component: 'Button', child: 'title', variant: 'primary', action: { event: { name: 'submitExamLookup', context: { surfaceId } } } }); children.push('button');
  return [
    { version: 'v0.9.1', createSurface: { surfaceId, catalogId: 'https://a2ui.org/specification/v0_9/catalogs/basic/catalog.json' } },
    { version: 'v0.9.1', updateComponents: { surfaceId, components } },
    { version: 'v0.9.1', updateDataModel: { surfaceId, path: '/', value: { exam, year } } },
  ];
}

test('accepts documented v0.9.1 form messages and allowlisted field bindings', () => {
  const parsed = parseA2UI(form());
  assert.ok(parsed);
  assert.equal(parsed.components.size, 6);
  assert.deepEqual(parsed.model, { exam: '', year: '', indexNumber: '' });
});

test('accepts dynamic exam schemas and injects index number only into local parsed state', () => {
  const indexOnly = parseA2UI(form('al', '2024'));
  assert.ok(indexOnly);
  assert.deepEqual(indexOnly.model, { exam: 'al', year: '2024', indexNumber: '' });
  assert.equal([...indexOnly.components.values()].some(component => component.value?.path === '/exam' || component.value?.path === '/year'), false);

  const yearAndIndex = parseA2UI(form('ol', ''));
  assert.ok(yearAndIndex);
  assert.deepEqual(yearAndIndex.model, { exam: 'ol', year: '', indexNumber: '' });
  assert.equal([...yearAndIndex.components.values()].some(component => component.value?.path === '/exam'), false);

  const allThree = parseA2UI(form('', ''));
  assert.ok(allThree);
  assert.equal([...allThree.components.values()].filter(component => component.value?.path === '/exam' || component.value?.path === '/year' || component.value?.path === '/indexNumber').length, 3);
  const legacyEmptyIndex = form('al', '2024');
  (legacyEmptyIndex[2] as any).updateDataModel.value.indexNumber = '';
  assert.ok(parseA2UI(legacyEmptyIndex));
});

test('accepts valid public defaults and rejects missing controls for unknown values', () => {
  assert.ok(parseA2UI(form('scholarship', '2025')));
  const missingExam = form('', '2025');
  (missingExam[1] as any).updateComponents.components = (missingExam[1] as any).updateComponents.components.filter((component: any) => component.id !== 'exam');
  assert.equal(parseA2UI(missingExam), null);
  const missingYear = form('al', '');
  (missingYear[1] as any).updateComponents.components = (missingYear[1] as any).updateComponents.components.filter((component: any) => component.id !== 'year');
  assert.equal(parseA2UI(missingYear), null);
});

test('rejects unknown components, unsafe action names, unbound secret values, and cyclic references', () => {
  const cases = [
    (data: any[]) => { data[1].updateComponents.components[1].component = 'HTML'; },
    (data: any[]) => { data[1].updateComponents.components[5].action.event.name = 'runJavascript'; },
    (data: any[]) => { data[2].updateDataModel.value.password = 'secret'; },
    (data: any[]) => { data[2].updateDataModel.value.indexNumber = '1234567'; },
    (data: any[]) => { data[1].updateComponents.components[0].children = ['root']; },
    (data: any[]) => { data[1].updateComponents.components[0].children.push('index'); },
    (data: any[]) => { data[1].updateComponents.components[1].url = 'javascript:alert(1)'; },
  ];
  for (const mutate of cases) { const data = form(); mutate(data); assert.equal(parseA2UI(data), null); }
});

function servicesForm() {
  const surfaceId = 'doenets_services_0123456789abcdef01234567';
  const sectionIds = ['examresults', 'examcalendar', 'downloads', 'gallery', 'contactus', 'tellcommissioner', 'procurementnotices', 'services', 'news', 'articles', 'evaluationreports', 'pastpapers', 'otherexamresults', 'statistics', 'applicationcalledexams', 'resultsreleased'];
  return [
    { version: 'v0.9.1', createSurface: { surfaceId, catalogId: 'https://a2ui.org/specification/v0_9/catalogs/basic/catalog.json' } },
    { version: 'v0.9.1', updateComponents: { surfaceId, components: [
      { id: 'root', component: 'Column', align: 'stretch', children: ['title', 'section_label', 'section', 'query_label', 'query', 'language_label', 'language', 'button'] },
      { id: 'title', component: 'Text', text: 'Government services', variant: 'h3' },
      { id: 'section_label', component: 'Text', text: 'Choose a service', variant: 'caption' },
      { id: 'section', component: 'ChoicePicker', variant: 'mutuallyExclusive', options: sectionIds.map(value => ({ label: value, value })), value: { path: '/section' } },
      { id: 'query_label', component: 'Text', text: 'Search this service', variant: 'caption' },
      { id: 'query', component: 'TextField', label: 'Search query (optional)', variant: 'shortText', value: { path: '/query' } },
      { id: 'language_label', component: 'Text', text: 'Language', variant: 'caption' },
      { id: 'language', component: 'ChoicePicker', variant: 'mutuallyExclusive', options: [{ label: 'English', value: 'en' }, { label: 'සිංහල', value: 'si' }, { label: 'தமிழ்', value: 'ta' }], value: { path: '/language' } },
      { id: 'button', component: 'Button', child: 'title', variant: 'primary', action: { event: { name: 'readDoenetsService', context: { surfaceId } } } },
    ] } },
    { version: 'v0.9.1', updateDataModel: { surfaceId, path: '/', value: { section: 'news', query: '', language: 'en' } } },
  ];
}

test('accepts the bounded DoENETS service profile and official option IDs', () => {
  const parsed = parseA2UI(servicesForm());
  assert.ok(parsed);
  assert.equal(parsed.profile, 'doenets');
  assert.deepEqual(parsed.model, { section: 'news', query: '', language: 'en' });
});

test('rejects unauthorized service fields, actions, option values, and secret model values', () => {
  const cases = [
    (data: any[]) => { data[2].updateDataModel.value.password = 'private'; },
    (data: any[]) => { data[2].updateDataModel.value.query = 'x'.repeat(201); },
    (data: any[]) => { data[1].updateComponents.components[3].options[0].value = 'runJavascript'; },
    (data: any[]) => { data[1].updateComponents.components[8].action.event.name = 'submitAnything'; },
    (data: any[]) => { data[1].updateComponents.components[5].value.path = '/secret'; },
    (data: any[]) => { data[2].updateDataModel.value.section = 'unlisted-section'; },
  ];
  for (const mutate of cases) { const data = servicesForm(); mutate(data); assert.equal(parseA2UI(data), null); }
});
