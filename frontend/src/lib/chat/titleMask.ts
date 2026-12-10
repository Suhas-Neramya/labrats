// Display-only mask for sidebar titles; mirrors backend/internal/masking/rules.go and masks more, never less.

export const LABELS: Record<string, string> = { nic: 'NIC', phone: 'PHONE', passport: 'PASSPORT', exam_index: 'EXAM INDEX', vehicle: 'VEHICLE', tin: 'TIN', bank_account: 'BANK ACCOUNT' };

const indexWords = String.raw`index(?:\s*(?:number|no\.?|#))?|exam(?:ination)?\s*(?:number|no\.?)|දර්ශක\s*අංකය|ඉන්ඩෙක්ස්(?:\s*අංකය)?|சுட்டெண்|சுட்டி\s*எண்`;
const tinWords = String.raw`tin(?:\s*(?:number|no\.?))?|tax\s+identification(?:\s+(?:number|no\.?))?|බදු\s*(?:ගෙවන්නාගේ\s*)?හඳුනාගැනීමේ\s*අංකය|வரி\s*அடையாள\s*எண்`;
const bankWords = String.raw`account\s*(?:number|no\.?|#)|a/c(?:\s*(?:number|no\.?))?|acc\.?\s*no\.?|ගිණුම(?:්|ේ)\s*අංකය|கணக்கு\s*(?:எண்|இலக்கம்)`;
const joiner = String.raw`\s*(?:is|:|=|-|–|යි|ය)?\s*[:=-]?\s*`;
const context = (words: string, digits: string) => new RegExp(String.raw`((?:^|[^A-Za-z0-9])(?:${words})${joiner})(${digits})`, 'giu');

// Most specific context rules first, then bare formats.
const groups = String.raw`\d+(?:[ -]\d+)*`;
const bare = (re: RegExp) => new RegExp(`()(?:${re.source})`, re.flags);
const rules: [RegExp, string][] = [
  [context(indexWords, groups), 'EXAM INDEX'],
  [context(tinWords, groups), 'TIN'],
  [context(bankWords, String.raw`\d{3,}(?:[ -]\d{3,})*`), 'BANK ACCOUNT'],
  [bare(/\b\d{9}[VvXx]\b/g), 'NIC'],
  [bare(/\b\d{12}\b/g), 'NIC'],
  [bare(/(?:\+\s?94|\b0094|\b0)[\s-]?\(?\d{2}\)?[\s-]?\d{3}[\s-]?\d{4}\b/g), 'PHONE'],
  [bare(/\b[A-Za-z]\d{7}\b/g), 'PASSPORT'],
];
// Plates keep the backend's rules: uppercase letters, and exam terms like GCE-2025 are not plates.
const notPlate = new Set(['GCE', 'NIC', 'TIN', 'SMS', 'PDF', 'ISO', 'RFC', 'OL', 'AL']);
const plate = /\b(?:[A-Z]{2}\s)?([A-Z]{2,3})-\d{4}\b|\b\d{1,3}\s?(?:[sS][rR][iI])\s?\d{4}\b/g;

// The input is capped first so a huge pasted message cannot stall the sidebar; the cap is far past the title length.
const MAX_INPUT = 1000;

export function maskForTitle(text: string): string {
  let out = text.slice(0, MAX_INPUT).replace(/⟦pii:([a-z_]+):[0-9a-f]{32}⟧/g, (_m, kind: string) => `[${LABELS[kind] ?? 'PRIVATE'}]`);
  for (const [re, label] of rules) out = out.replace(re, (_m, prefix: string) => `${prefix}[${label}]`);
  return out.replace(plate, (m, letters?: string) => (letters && notPlate.has(letters) ? m : '[VEHICLE]'));
}
