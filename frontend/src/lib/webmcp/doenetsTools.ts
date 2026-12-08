import type { A2UIMessage } from '../a2ui/parser.ts';
import { listDoenetsSections, readDoenetsContent, requestDoenetsForm } from '../api/doenets.ts';
import type { DoenetsLanguage } from '../api/types.ts';
import type { Tool, ToolContext } from './types.ts';
import { callSignal, languages, rejectUnknownArgs } from './validation.ts';

export function doenetsReadTools(context: ToolContext): Tool[] {
  return [{
    name: 'list_doenets_sections',
    description: 'List the Department of Examinations information sections available on doenets.lk.',
    inputSchema: { type: 'object', properties: {}, additionalProperties: false },
    annotations: { readOnlyHint: true },
    execute: async (args, options) => {
      rejectUnknownArgs(args, []);
      return listDoenetsSections(callSignal(context.signal, options?.signal));
    },
  }, {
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
      const content = await readDoenetsContent(args.section, query, language as DoenetsLanguage, limit, callSignal(context.signal, options?.signal));
      if (!context.signal.aborted && !options?.signal?.aborted) context.onContent?.(content);
      return content;
    },
  }];
}

export function doenetsFormTools(context: ToolContext): Tool[] {
  return [{
    name: 'show_doenets_services',
    description: 'Show the Department of Examinations public services browser form. It only reads official information; protected and external workflows are not submitted.',
    inputSchema: { type: 'object', properties: {}, additionalProperties: false },
    annotations: { readOnlyHint: true },
    execute: async (args, options) => {
      rejectUnknownArgs(args, []);
      const response = await requestDoenetsForm(callSignal(context.signal, options?.signal));
      if (!Array.isArray(response.a2ui)) throw new Error('The Department services form is unavailable.');
      if (!context.signal.aborted && !options?.signal?.aborted) context.onForm?.(response.a2ui as A2UIMessage[]);
      return { message: 'The Department of Examinations services form is ready. It can be used to read public official information.' };
    },
  }];
}
