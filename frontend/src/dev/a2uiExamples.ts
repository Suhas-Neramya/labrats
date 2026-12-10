import type { A2UIMessage } from '../lib/a2ui/parser.ts';
import examChooseExam from '../lib/a2ui/fixtures/exam_choose_exam.json';
import examChooseYear from '../lib/a2ui/fixtures/exam_choose_year.json';
import examReady from '../lib/a2ui/fixtures/exam_ready.json';
import doenetsServices from '../lib/a2ui/fixtures/doenets_services.json';
import examResult from '../lib/a2ui/fixtures/exam_result.json';
import specExample from '../lib/a2ui/fixtures/spec_example.json';

type Example = { id: string; title: string; description: string; messages: A2UIMessage[] };

export const a2uiExamples: Example[] = [
  { id: 'exam', title: 'Examination selection', description: 'Column, heading and body Text, ChoicePicker, and primary Button. Submit without selecting an exam to see the required check.', messages: examChooseExam },
  { id: 'year', title: 'Year and protected index input', description: 'Year ChoicePicker and TextField with a regex check on the index number. Enter eight dummy digits to exercise local validation.', messages: examChooseYear },
  { id: 'ready', title: 'Known examination and year', description: 'Only the missing index field is rendered. No field values are sent or saved by this gallery.', messages: examReady },
  { id: 'services', title: 'Government service browser', description: 'Service and language dropdowns, optional search input, and primary action.', messages: doenetsServices },
  { id: 'result', title: 'Read-only result layout', description: 'Column and Row layouts with heading, body, and caption Text. No inputs or actions.', messages: examResult },
];

// A valid A2UI v1.0 surface whose id the policy layer does not trust.
export const rejectedExample: Example = {
  id: 'rejected', title: 'Rejected surface',
  description: 'A well-formed v1.0 surface with an untrusted surface id. The policy layer drops it and shows the fallback.',
  messages: specExample,
};
