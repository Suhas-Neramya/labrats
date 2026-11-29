import { test } from 'node:test';
import assert from 'node:assert/strict';
import { parseA2UI } from './parser.ts';

const examOptions = [{ label: 'A/L', value: 'al' }, { label: 'O/L', value: 'ol' }, { label: 'Scholarship', value: 'scholarship' }];
const offeredYears = [{ label: '2025', value: '2025' }, { label: '2025(2026)', value: '2025(2026)' }];

function form(exam = '', year = '', years = offeredYears, exams = examOptions) {
  const surfaceId = 'exam_lookup_0123456789abcdef01234567';
  const components: Record<string, unknown>[] = [{ id: 'root', component: 'Column', align: 'stretch', children: [] }];
  const children = (components[0] as { children: string[] }).children;
  components.push({ id: 'title', component: 'Text', text: 'Lookup', variant: 'h3' }); children.push('title');
  if (!exam) {
    components.push({ id: 'exam', component: 'ChoicePicker', variant: 'mutuallyExclusive', options: exams, value: { path: '/exam' } }); children.push('exam');
  } else {
    if (!year) { components.push({ id: 'year', component: 'ChoicePicker', variant: 'mutuallyExclusive', options: years, value: { path: '/year' } }); children.push('year'); }
    components.push({ id: 'index', component: 'TextField', label: 'Index number', variant: 'shortText', value: { path: '/indexNumber' } }); children.push('index');
  }
  components.push({ id: 'button', component: 'Button', child: 'title', variant: 'primary', action: { event: { name: exam ? 'submitExamLookup' : 'prepareExamLookup', context: { surfaceId } } } }); children.push('button');
  return [
    { version: 'v0.9.1', createSurface: { surfaceId, catalogId: 'https://a2ui.org/specification/v0_9/catalogs/basic/catalog.json' } },
    { version: 'v0.9.1', updateComponents: { surfaceId, components } },
    { version: 'v0.9.1', updateDataModel: { surfaceId, path: '/', value: { exam, year } } },
  ];
}

test('accepts documented v0.9.1 form messages and allowlisted field bindings', () => {
  const parsed = parseA2UI(form());
  assert.ok(parsed);
  assert.equal(parsed.components.size, 4);
  assert.deepEqual(parsed.model, { exam: '', year: '', indexNumber: '' });
});

test('accepts staged schemas with dynamic offered years and exact composite labels', () => {
  const examChoice = parseA2UI(form('', '', [], examOptions.slice(0, 2)));
  assert.ok(examChoice);
  assert.equal(examChoice.components.get('button')?.action?.event.name, 'prepareExamLookup');
  assert.equal(examChoice.components.has('index'), false);

  const yearChoice = parseA2UI(form('ol'));
  assert.ok(yearChoice);
  assert.deepEqual(yearChoice.model, { exam: 'ol', year: '', indexNumber: '' });
  assert.deepEqual(yearChoice.components.get('year')?.options, offeredYears);
  assert.equal(yearChoice.components.has('index'), true);
  const onlyOneYear = parseA2UI(form('ol', '', offeredYears.slice(0, 1)));
  assert.ok(onlyOneYear);
  assert.equal(onlyOneYear.model.year, '');
  assert.deepEqual(onlyOneYear.components.get('year')?.options, offeredYears.slice(0, 1));

  const canonicalComposite = parseA2UI(form('ol', '2025(2026)'));
  assert.ok(canonicalComposite);
  assert.equal(canonicalComposite.model.year, '2025(2026)');
  assert.equal(canonicalComposite.components.has('year'), false);
  assert.equal(canonicalComposite.model.indexNumber, '');
});

test('rejects unavailable requested years rather than selecting a different year', () => {
  const unavailable = form('ol');
  (unavailable[2] as any).updateDataModel.value.year = '2025';
  assert.equal(parseA2UI(unavailable), null);
  const unknownExamWithYearControl = form();
  (unknownExamWithYearControl[1] as any).updateComponents.components.push({ id: 'year', component: 'ChoicePicker', variant: 'mutuallyExclusive', options: offeredYears, value: { path: '/year' } });
  (unknownExamWithYearControl[1] as any).updateComponents.components[0].children.push('year');
  assert.equal(parseA2UI(unknownExamWithYearControl), null);
});

test('rejects invalid dynamic options, labels, values and missing stage controls', () => {
  const missingExam = form();
  (missingExam[1] as any).updateComponents.components = (missingExam[1] as any).updateComponents.components.filter((component: any) => component.id !== 'exam');
  assert.equal(parseA2UI(missingExam), null);
  const missingYear = form('al');
  (missingYear[1] as any).updateComponents.components = (missingYear[1] as any).updateComponents.components.filter((component: any) => component.id !== 'year');
  assert.equal(parseA2UI(missingYear), null);
  for (const mutate of [
    (data: any[]) => { data[1].updateComponents.components[2].options[0].value = 'bad'; },
    (data: any[]) => { data[1].updateComponents.components[2].options[1].value = '2025'; },
    (data: any[]) => { data[1].updateComponents.components[2].options[1].label = data[1].updateComponents.components[2].options[0].label; },
    (data: any[]) => { data[1].updateComponents.components[2].options.push({ label: '2030', value: '2030' }); },
  ]) { const data = form('ol'); mutate(data); assert.equal(parseA2UI(data), null); }
});

test('rejects unknown components, unsafe action names, unbound secret values, and cyclic references', () => {
  const cases = [
    (data: any[]) => { data[1].updateComponents.components[1].component = 'HTML'; },
    (data: any[]) => { data[1].updateComponents.components[3].action.event.name = 'runJavascript'; },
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

function resultSurface(rows = 2) {
  const surfaceId = 'exam_result_0123456789abcdef01234567';
  const components: Record<string, unknown>[] = [{ id: 'root', component: 'Column', align: 'stretch', children: [] }];
  const children = (components[0] as { children: string[] }).children;
  components.push({ id: 'title', component: 'Text', text: 'Examination results', variant: 'h3' }); children.push('title');
  for (let index = 0; index < rows; index++) {
    const rowId = `row_${index}`;
    const subjectId = `subject_${index}`;
    const gradeId = `grade_${index}`;
    components.push({ id: rowId, component: 'Row', align: 'stretch', children: [subjectId, gradeId] }); children.push(rowId);
    components.push({ id: subjectId, component: 'Text', text: `Subject ${index}`, variant: 'body' });
    components.push({ id: gradeId, component: 'Text', text: index === 0 ? '<img src=x onerror=alert(1)>' : 'A', variant: 'h3' });
  }
  return [
    { version: 'v0.9.1', createSurface: { surfaceId, catalogId: 'https://a2ui.org/specification/v0_9/catalogs/basic/catalog.json' } },
    { version: 'v0.9.1', updateComponents: { surfaceId, components } },
    { version: 'v0.9.1', updateDataModel: { surfaceId, path: '/', value: {} } },
  ];
}

test('accepts bounded read-only result surfaces with Row and Text', () => {
  const parsed = parseA2UI(resultSurface());
  assert.ok(parsed);
  assert.equal(parsed.profile, 'result');
  assert.equal(parsed.model && Object.keys(parsed.model).length, 0);
  assert.equal([...parsed.components.values()].filter(component => component.component === 'Row').length, 2);
  assert.equal([...parsed.components.values()].find(component => component.id === 'grade_0')?.text, '<img src=x onerror=alert(1)>');
});

test('rejects result actions, inputs, invalid data, references, attributes, and excessive content', () => {
  const invalid: unknown[][] = [];
  const action = resultSurface(1);
  (action[1] as any).updateComponents.components[1] = { id: 'button', component: 'Button', child: 'title', variant: 'primary', action: { event: { name: 'submitExamLookup', context: { surfaceId: 'exam_result_0123456789abcdef01234567' } } } };
  invalid.push(action);
  const input = resultSurface(1); (input[1] as any).updateComponents.components[2].component = 'TextField'; invalid.push(input);
  const data = resultSurface(1); (data[2] as any).updateDataModel.value.indexNumber = '12345678'; invalid.push(data);
  const cycle = resultSurface(1); (cycle[1] as any).updateComponents.components[0].children.push('root'); invalid.push(cycle);
  const unknown = resultSurface(1); (unknown[1] as any).updateComponents.components[1].onclick = 'alert(1)'; invalid.push(unknown);
  const longText = resultSurface(1); (longText[1] as any).updateComponents.components[1].text = 'x'.repeat(4001); invalid.push(longText);
  const longUtf8 = resultSurface(1); (longUtf8[1] as any).updateComponents.components[1].text = 'é'.repeat(2001); invalid.push(longUtf8);
  const tooManyRows = resultSurface(51); invalid.push(tooManyRows);
  const tooLarge = resultSurface(31);
  for (const component of (tooLarge[1] as any).updateComponents.components) if (component.component === 'Text') component.text = 'x'.repeat(4000);
  invalid.push(tooLarge);
  for (const surface of invalid) assert.equal(parseA2UI(surface), null);
});
