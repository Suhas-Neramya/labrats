import { doenetsFormTools, doenetsReadTools } from './doenetsTools.ts';
import { examFormTools, examReadTools } from './examTools.ts';
import type { ContentCallback, FormCallback, ModelContext } from './types.ts';

export type { ModelContext } from './types.ts';

/** Registers every GOVAI browser tool. Returns false where WebMCP is unsupported. */
export async function registerExamTools(
  context: ModelContext | undefined,
  signal: AbortSignal,
  onContent?: ContentCallback,
  onForm?: FormCallback,
): Promise<boolean> {
  if (!context || signal.aborted) return false;
  const shared = { signal, onContent, onForm };
  for (const tool of [...examReadTools(shared), ...doenetsReadTools(shared), ...examFormTools(shared), ...doenetsFormTools(shared)]) {
    await context.registerTool(tool, { signal });
  }
  return true;
}
