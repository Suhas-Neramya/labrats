import { test } from 'node:test';
import assert from 'node:assert/strict';
import { parseA2UI } from './a2ui.ts';

function form() {
  const surfaceId = 'exam_lookup_0123456789abcdef01234567';
  return [
    { version: 'v0.9.1', createSurface: { surfaceId, catalogId: 'https://a2ui.org/specification/v0_9/catalogs/basic/catalog.json' } },
    { version: 'v0.9.1', updateComponents: { surfaceId, components: [
      { id: 'root', component: 'Column', align: 'stretch', children: ['title', 'exam', 'year', 'index', 'button'] },
      { id: 'title', component: 'Text', text: 'Lookup', variant: 'h3' },
      { id: 'exam', component: 'ChoicePicker', variant: 'mutuallyExclusive', options: [{ label: 'A/L', value: 'al' }, { label: 'O/L', value: 'ol' }, { label: 'Scholarship', value: 'scholarship' }], value: { path: '/exam' } },
      { id: 'year', component: 'TextField', label: 'Year', variant: 'shortText', value: { path: '/year' } },
      { id: 'index', component: 'TextField', label: 'Index', variant: 'shortText', value: { path: '/indexNumber' } },
      { id: 'button', component: 'Button', child: 'title', variant: 'primary', action: { event: { name: 'submitExamLookup', context: { surfaceId } } } },
    ] } },
    { version: 'v0.9.1', updateDataModel: { surfaceId, path: '/', value: { exam: 'al', year: '' } } },
  ];
}

test('accepts documented v0.9.1 form messages and allowlisted field bindings', () => {
  const parsed = parseA2UI(form());
  assert.ok(parsed);
  assert.equal(parsed.components.size, 6);
  assert.deepEqual(parsed.model, { exam: 'al', year: '', indexNumber: '' });
});

test('rejects unknown components, unsafe action names, unbound secret values, and cyclic references', () => {
  const cases = [
    (data: any[]) => { data[1].updateComponents.components[1].component = 'HTML'; },
    (data: any[]) => { data[1].updateComponents.components[5].action.event.name = 'runJavascript'; },
    (data: any[]) => { data[2].updateDataModel.value.password = 'secret'; },
    (data: any[]) => { data[1].updateComponents.components[0].children = ['root']; },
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
