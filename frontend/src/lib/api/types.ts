import type { A2UIMessage } from '../a2ui/parser.ts';

export type Message = { role: 'user' | 'assistant'; content: string };
export type Exam = { id: 'al' | 'ol' | 'scholarship'; name: string };
export type ExamOptions = { source: string; fetchedAt: string; exams: (Exam & { years: { label: string; value: string }[] })[] };
export type Guide = { status: string; exam: string; url: string; steps: string[]; notice: string };
export type LookupStatus = 'loading' | 'awaiting_verification' | 'complete' | 'failed';
export type LookupResult = { exam: string; year: string; subjects: { subject: string; grade: string }[]; candidateName?: string; details?: string };
export type Lookup = { id: string; status: LookupStatus; message: string; result?: LookupResult; a2ui?: A2UIMessage[]; verification?: { type: 'hcaptcha'; siteKey: string }; /** A step the person answers in the card: a texted PIN or a confirmation. */ step?: { kind: 'otp' | 'confirm' | 'payment_handoff' | 'upload' | 'other'; prompt: string; /** payment_handoff: the official payment page. */ url?: string }; /** Messages that precede the card in the chat; kept client-side only. */ anchor?: number; /** Finished lookups that came before this one in the same chat; kept client-side only. */ earlier?: Lookup[] };
export type VerificationImage = { image: string; width: number; height: number; viewportId: string };
export type LookupInput = { type: 'click'; x: number; y: number; viewportId: string } | { type: 'key'; key: string } | { type: 'text'; text: string } | { type: 'otp'; text: string } | { type: 'confirm'; confirm: boolean };
export type Document = { id: string; name: string; mime: string; size: number; text?: string; createdAt: number };
export type Service = { id: string; name: string; connected: boolean; description?: string };
export type Credential = { id: string; serviceId: string; label: string; createdAt: number };
export type DoenetsSection = { id: string; name: string; description: string; mode: 'read' | 'lookup' | 'external' };
export type DoenetsContent = {
  section: string;
  source: string;
  fetchedAt: string;
  items: { title: string; summary?: string; url?: string; publishedAt?: string }[];
  notice?: string;
};
export type DoenetsLanguage = 'en' | 'si' | 'ta';
