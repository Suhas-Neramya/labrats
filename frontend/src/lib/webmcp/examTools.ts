import type { A2UIMessage } from '../a2ui/parser.ts';
import { api } from '../api/client.ts';
import { getExamOptions, requestExamLookupForm } from '../api/exams.ts';
import type { Exam, Guide } from '../api/types.ts';
import type { Tool, ToolContext } from './types.ts';
import { callSignal, exams, publicExamContext, rejectUnknownArgs, yearPattern } from './validation.ts';

async function openLookupForm(args: Record<string, unknown>, { signal, onForm }: ToolContext, invocation?: AbortSignal) {
  const response = await requestExamLookupForm(callSignal(signal, invocation), publicExamContext(args));
  if (!Array.isArray(response.a2ui)) throw new Error('The examination form is unavailable.');
  if (!signal.aborted && !invocation?.aborted) onForm?.(response.a2ui as A2UIMessage[]);
  return { message: 'The secure examination lookup form is ready in chat. The user must enter their details there.' };
}

export function examReadTools(context: ToolContext): Tool[] {
  return [{
    name: 'get_exam_options',
    description: 'Get the exam sessions and years currently offered by the official examination service.',
    inputSchema: { type: 'object', properties: {}, additionalProperties: false },
    annotations: { readOnlyHint: true },
    execute: async (args, options) => {
      rejectUnknownArgs(args, []);
      return getExamOptions(callSignal(context.signal, options?.signal));
    },
  }, {
    name: 'list_exam_services',
    description: 'List supported Sri Lankan examination result services.',
    inputSchema: { type: 'object', properties: {}, additionalProperties: false },
    annotations: { readOnlyHint: true },
    execute: async (args, options) => {
      rejectUnknownArgs(args, []);
      return api<Exam[]>('/api/services/exams', { signal: callSignal(context.signal, options?.signal) });
    },
  }, {
    name: 'get_exam_service',
    description: 'Get instructions and the official results portal for an exam. Does not retrieve candidate results.',
    inputSchema: { type: 'object', properties: { exam: { type: 'string', enum: exams } }, required: ['exam'], additionalProperties: false },
    annotations: { readOnlyHint: true },
    execute: async (args, options) => {
      rejectUnknownArgs(args, ['exam']);
      if (typeof args.exam !== 'string' || !exams.includes(args.exam)) throw new Error('Choose al, ol, or scholarship.');
      return api<Guide>(`/api/services/exams/${args.exam}`, { signal: callSignal(context.signal, options?.signal) });
    },
  }, {
    name: 'start_exam_lookup',
    description: 'Prepare the official results lookup form in chat. The user enters their private index number and completes any CAPTCHA there.',
    inputSchema: { type: 'object', properties: {
      exam: { type: 'string', enum: exams }, year: { type: 'string', pattern: yearPattern.source },
    }, additionalProperties: false },
    annotations: { readOnlyHint: false },
    execute: (args, options) => openLookupForm(args, context, options?.signal),
  }];
}

export function examFormTools(context: ToolContext): Tool[] {
  return [{
    name: 'show_exam_lookup_form',
    description: 'Show the protected examination lookup form in chat for the user to complete. May accept public exam and year context. Does not accept index numbers or passwords.',
    inputSchema: { type: 'object', properties: {
      exam: { type: 'string', enum: exams }, year: { type: 'string', pattern: yearPattern.source },
    }, additionalProperties: false },
    annotations: { readOnlyHint: false },
    execute: (args, options) => openLookupForm(args, context, options?.signal),
  }];
}
