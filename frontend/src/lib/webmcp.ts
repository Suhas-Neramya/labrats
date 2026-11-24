import { api, listDoenetsSections, readDoenetsContent, requestDoenetsForm, requestExamLookupForm, startLookup } from './api.ts';
import type { DoenetsContent, DoenetsLanguage, Exam, Guide, Lookup } from './api.ts';
import type { A2UIMessage } from './a2ui.ts';

type Tool = {
  name: string;
  description: string;
  inputSchema: Record<string, unknown>;
  annotations: { readOnlyHint: boolean };
  execute: (args: Record<string, unknown>, options?: { signal?: AbortSignal }) => Promise<unknown>;
};

export type ModelContext = { registerTool: (tool: Tool, options: { signal: AbortSignal }) => void | Promise<void> };
export type ContentCallback = (content: DoenetsContent) => void;
export type FormCallback = (messages: A2UIMessage[]) => void;

const exams = ['al', 'ol', 'scholarship'];
const languages: DoenetsLanguage[] = ['en', 'si', 'ta'];

function rejectUnknownArgs(args: Record<string, unknown>, allowed: string[]) {
  if (!args || typeof args !== 'object' || Array.isArray(args) || Object.keys(args).some((key) => !allowed.includes(key))) {
    throw new Error('Unexpected tool arguments.');
  }
}

function callSignal(lifecycle: AbortSignal, invocation?: AbortSignal) {
  if (!invocation) return lifecycle;
  return AbortSignal.any([lifecycle, invocation]);
}

export async function registerExamTools(
  context: ModelContext | undefined,
  signal: AbortSignal,
  select: (lookup: Lookup) => void,
  onContent?: ContentCallback,
  onForm?: FormCallback,
): Promise<boolean> {
  if (!context || signal.aborted) return false;

  await context.registerTool({
    name: 'list_exam_services',
    description: 'List supported Sri Lankan examination result services.',
    inputSchema: { type: 'object', properties: {}, additionalProperties: false },
    annotations: { readOnlyHint: true },
    execute: async (args, options) => {
      rejectUnknownArgs(args, []);
      return api<Exam[]>('/api/services/exams', { signal: callSignal(signal, options?.signal) });
    },
  }, { signal });
  await context.registerTool({
    name: 'get_exam_service',
    description: 'Get instructions and the official results portal for an exam. Does not retrieve candidate results.',
    inputSchema: { type: 'object', properties: { exam: { type: 'string', enum: exams } }, required: ['exam'], additionalProperties: false },
    annotations: { readOnlyHint: true },
    execute: async (args, options) => {
      rejectUnknownArgs(args, ['exam']);
      if (typeof args.exam !== 'string' || !exams.includes(args.exam)) throw new Error('Choose al, ol, or scholarship.');
      return api<Guide>(`/api/services/exams/${args.exam}`, { signal: callSignal(signal, options?.signal) });
    },
  }, { signal });
  await context.registerTool({
    name: 'start_exam_lookup',
    description: 'Show an official results lookup in chat. The user completes the private lookup form and any CAPTCHA there.',
    inputSchema: { type: 'object', properties: {
      exam: { type: 'string', enum: exams }, year: { type: 'string', minLength: 4, maxLength: 4 }, indexNumber: { type: 'string', minLength: 1, maxLength: 32 },
    }, required: ['exam', 'year', 'indexNumber'], additionalProperties: false },
    annotations: { readOnlyHint: false },
    execute: async (args, options) => {
      rejectUnknownArgs(args, ['exam', 'year', 'indexNumber']);
      if (typeof args.exam !== 'string' || !exams.includes(args.exam) || typeof args.year !== 'string' || !/^\d{4}$/.test(args.year) || typeof args.indexNumber !== 'string' || !new RegExp(args.exam === 'ol' ? '^\\d{8}$' : '^\\d{7}$').test(args.indexNumber)) {
        throw new Error('Provide an exam, four digit year, and valid index number.');
      }
      const lookup = await startLookup(args.exam as Exam['id'], args.year, args.indexNumber, callSignal(signal, options?.signal));
      if (!signal.aborted && !options?.signal?.aborted) select(lookup);
      // Lookup results and candidate details belong only in the protected chat UI.
      return { status: lookup.status, message: 'The secure lookup is ready in chat. Complete it there.' };
    },
  }, { signal });

  await context.registerTool({
    name: 'list_doenets_sections',
    description: 'List the Department of Examinations information sections available on doenets.lk.',
    inputSchema: { type: 'object', properties: {}, additionalProperties: false },
    annotations: { readOnlyHint: true },
    execute: async (args, options) => {
      rejectUnknownArgs(args, []);
      return listDoenetsSections(callSignal(signal, options?.signal));
    },
  }, { signal });
  await context.registerTool({
    name: 'read_doenets_content',
    description: 'Read public content from an allowlisted Department of Examinations section. This tool cannot open arbitrary URLs.',
    inputSchema: { type: 'object', properties: {
      section: { type: 'string', minLength: 1, maxLength: 64 },
      query: { type: 'string', maxLength: 200 },
      language: { type: 'string', enum: languages },
      limit: { type: 'integer', minimum: 1, maximum: 50 },
    }, required: ['section'], additionalProperties: false },
    annotations: { readOnlyHint: true },
    execute: async (args, options) => {
      rejectUnknownArgs(args, ['section', 'query', 'language', 'limit']);
      if (typeof args.section !== 'string' || !/^[a-z0-9][a-z0-9_-]{0,63}$/i.test(args.section)) throw new Error('Provide a valid section id.');
      const query = args.query === undefined ? '' : args.query;
      const language = args.language === undefined ? 'en' : args.language;
      const limit = args.limit === undefined ? 20 : args.limit;
      if (typeof query !== 'string' || query.length > 200) throw new Error('Query must be 200 characters or fewer.');
      if (typeof language !== 'string' || !languages.includes(language as DoenetsLanguage)) throw new Error('Language must be en, si, or ta.');
      if (typeof limit !== 'number' || !Number.isInteger(limit) || limit < 1 || limit > 50) throw new Error('Limit must be an integer from 1 to 50.');
      const content = await readDoenetsContent(args.section, query, language as DoenetsLanguage, limit, callSignal(signal, options?.signal));
      if (!signal.aborted && !options?.signal?.aborted) onContent?.(content);
      return content;
    },
  }, { signal });
  await context.registerTool({
    name: 'show_exam_lookup_form',
    description: 'Show the protected examination lookup form in chat for the user to complete. May accept public exam and year context. Does not accept index numbers or passwords.',
    inputSchema: { type: 'object', properties: {
      exam: { type: 'string', enum: exams }, year: { type: 'string', pattern: '^(19|20)[0-9]{2}$' },
    }, additionalProperties: false },
    annotations: { readOnlyHint: false },
    execute: async (args, options) => {
      rejectUnknownArgs(args, ['exam', 'year']);
      if (args.exam !== undefined && (typeof args.exam !== 'string' || !exams.includes(args.exam))) throw new Error('Choose al, ol, or scholarship.');
      if (args.year !== undefined && (typeof args.year !== 'string' || !/^(19|20)\d{2}$/.test(args.year))) throw new Error('Provide a valid four digit year.');
      const publicContext = {
        ...(args.exam === undefined ? {} : { exam: args.exam as Exam['id'] }),
        ...(args.year === undefined ? {} : { year: args.year as string }),
      };
      const response = await requestExamLookupForm(callSignal(signal, options?.signal), Object.keys(publicContext).length ? publicContext : undefined);
      if (!Array.isArray(response.a2ui)) throw new Error('The examination form is unavailable.');
      if (!signal.aborted && !options?.signal?.aborted) onForm?.(response.a2ui as A2UIMessage[]);
      return { message: 'The secure examination lookup form is ready in chat. The user must enter their details there.' };
    },
  }, { signal });
  await context.registerTool({
    name: 'show_doenets_services',
    description: 'Show the Department of Examinations public services browser form. It only reads official information; protected and external workflows are not submitted.',
    inputSchema: { type: 'object', properties: {}, additionalProperties: false },
    annotations: { readOnlyHint: true },
    execute: async (args, options) => {
      rejectUnknownArgs(args, []);
      const response = await requestDoenetsForm(callSignal(signal, options?.signal));
      if (!Array.isArray(response.a2ui)) throw new Error('The Department services form is unavailable.');
      if (!signal.aborted && !options?.signal?.aborted) onForm?.(response.a2ui as A2UIMessage[]);
      return { message: 'The Department of Examinations services form is ready. It can be used to read public official information.' };
    },
  }, { signal });
  return true;
}
