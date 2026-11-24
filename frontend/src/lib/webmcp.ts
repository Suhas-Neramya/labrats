import { api, startLookup } from './api.ts';
import type { Exam, Guide, Lookup } from './api.ts';

type Tool = {
  name: string;
  description: string;
  inputSchema: Record<string, unknown>;
  annotations: { readOnlyHint: boolean };
  execute: (args: Record<string, unknown>, options?: { signal: AbortSignal }) => Promise<unknown>;
};

export type ModelContext = { registerTool: (tool: Tool, options: { signal: AbortSignal }) => void | Promise<void> };
const exams = ['al', 'ol', 'scholarship'];

export async function registerExamTools(context: ModelContext | undefined, signal: AbortSignal, select: (lookup: Lookup) => void): Promise<boolean> {
  if (!context) return false;
  await context.registerTool({
    name: 'list_exam_services',
    description: 'List supported Sri Lankan examination result services.',
    inputSchema: { type: 'object', properties: {}, additionalProperties: false },
    annotations: { readOnlyHint: true },
    execute: async (_, options) => api<Exam[]>('/api/services/exams', { signal: options?.signal }),
  }, { signal });
  await context.registerTool({
    name: 'get_exam_service',
    description: 'Get instructions and the official results portal for an exam. Does not retrieve candidate results.',
    inputSchema: { type: 'object', properties: { exam: { type: 'string', enum: exams } }, required: ['exam'], additionalProperties: false },
    annotations: { readOnlyHint: true },
    execute: async (args, options) => {
      if (typeof args.exam !== 'string' || !exams.includes(args.exam)) throw new Error('Choose al, ol, or scholarship.');
      return api<Guide>(`/api/services/exams/${args.exam}`, { signal: options?.signal });
    },
  }, { signal });
  await context.registerTool({
    name: 'start_exam_lookup',
    description: 'Start an official results lookup. The user must complete any CAPTCHA in the chat. Never solve or bypass verification.',
    inputSchema: { type: 'object', properties: {
      exam: { type: 'string', enum: exams }, year: { type: 'string', minLength: 4, maxLength: 4 }, indexNumber: { type: 'string', minLength: 1, maxLength: 32 },
    }, required: ['exam', 'year', 'indexNumber'], additionalProperties: false },
    annotations: { readOnlyHint: false },
    execute: async (args, options) => {
      if (typeof args.exam !== 'string' || !exams.includes(args.exam) || typeof args.year !== 'string' || !/^\d{4}$/.test(args.year) || typeof args.indexNumber !== 'string' || !new RegExp(args.exam === 'ol' ? '^\\d{8}$' : '^\\d{7}$').test(args.indexNumber)) {
        throw new Error('Provide an exam, four digit year, and valid index number.');
      }
      const lookup = await startLookup(args.exam as Exam['id'], args.year, args.indexNumber, options?.signal);
      if (!signal.aborted) select(lookup);
      return lookup;
    },
  }, { signal });
  return true;
}
