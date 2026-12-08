import type { A2UIMessage } from '../a2ui/parser.ts';
import type { DoenetsContent } from '../api/types.ts';

export type Tool = {
  name: string;
  description: string;
  inputSchema: Record<string, unknown>;
  annotations: { readOnlyHint: boolean };
  execute: (args: Record<string, unknown>, options?: { signal?: AbortSignal }) => Promise<unknown>;
};

export type ModelContext = { registerTool: (tool: Tool, options: { signal: AbortSignal }) => void | Promise<void> };
export type ContentCallback = (content: DoenetsContent) => void;
export type FormCallback = (messages: A2UIMessage[]) => void;

export type ToolContext = { signal: AbortSignal; onContent?: ContentCallback; onForm?: FormCallback };
