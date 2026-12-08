import type { DoenetsLanguage, Exam } from '../api/types.ts';

export const exams = ['al', 'ol', 'scholarship'];
export const yearPattern = /^[0-9]{4}(?:\([0-9]{4}\))?$/;
export const languages: DoenetsLanguage[] = ['en', 'si', 'ta'];

export function rejectUnknownArgs(args: Record<string, unknown>, allowed: string[]) {
  if (!args || typeof args !== 'object' || Array.isArray(args) || Object.keys(args).some((key) => !allowed.includes(key))) {
    throw new Error('Unexpected tool arguments.');
  }
}

export function callSignal(lifecycle: AbortSignal, invocation?: AbortSignal) {
  if (!invocation) return lifecycle;
  return AbortSignal.any([lifecycle, invocation]);
}

/** Validates the only context an agent may supply to a lookup form. */
export function publicExamContext(args: Record<string, unknown>): { exam?: Exam['id']; year?: string } | undefined {
  rejectUnknownArgs(args, ['exam', 'year']);
  if (args.exam !== undefined && (typeof args.exam !== 'string' || !exams.includes(args.exam))) throw new Error('Choose al, ol, or scholarship.');
  if (args.year !== undefined && (typeof args.year !== 'string' || !yearPattern.test(args.year))) throw new Error('Provide a valid official year.');
  const context = {
    ...(args.exam === undefined ? {} : { exam: args.exam as Exam['id'] }),
    ...(args.year === undefined ? {} : { year: args.year }),
  };
  return Object.keys(context).length ? context : undefined;
}
