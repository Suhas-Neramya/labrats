// Chat titles are shown in the sidebar, so they must never carry a raw private value.
// This is display-only: the text is masked when a title is drawn and is never stored or sent.
// It mirrors the formats in backend/internal/masking/rules.go and errs on the side of masking more.

const LABELS: Record<string, string> = { nic: 'NIC', phone: 'PHONE', passport: 'PASSPORT', exam_index: 'EXAM INDEX', vehicle: 'VEHICLE', tin: 'TIN', bank_account: 'BANK ACCOUNT' };

const indexWords = String.raw`index(?:\s*(?:number|no\.?|#))?|exam(?:ination)?\s*(?:number|no\.?)|දර්ශක\s*අංකය|ඉන්ඩෙක්ස්(?:\s*අංකය)?|சுட்டெண்|சுட்டி\s*எண்`;
const tinWords = String.raw`tin(?:\s*(?:number|no\.?))?|tax\s+identification(?:\s+(?:number|no\.?))?|බදු\s*(?:ගෙවන්නාගේ\s*)?හඳුනාගැනීමේ\s*අංකය|வரி\s*அடையாள\s*எண்`;
const bankWords = String.raw`account\s*(?:number|no\.?|#)|a/c(?:\s*(?:number|no\.?))?|acc\.?\s*no\.?|ගිණුම(?:්|ේ)\s*අංකය|கணக்கு\s*(?:எண்|இலக்கம்)`;
const joiner = String.raw`\s*(?:is|:|=|-|–|යි|ය)?\s*[:=-]?\s*`;
const context = (words: string, digits: string) => new RegExp(String.raw`((?:^|[^A-Za-z0-9])(?:${words})${joiner})(${digits})`, 'giu');

// Most specific context rules first, then bare formats.
const rules: [RegExp, string, boolean][] = [
  [context(indexWords, String.raw`\d+`), 'EXAM INDEX', true],
  [context(tinWords, String.raw`\d+`), 'TIN', true],
  [context(bankWords, String.raw`\d{3,}(?:[ -]\d{3,})*`), 'BANK ACCOUNT', true],
  [/\b\d{9}[VvXx]\b/g, 'NIC', false],
  [/\b\d{12}\b/g, 'NIC', false],
  [/(?:\+\s?94|\b0094|\b0)[\s-]?\(?\d{2}\)?[\s-]?\d{3}[\s-]?\d{4}\b/g, 'PHONE', false],
  [/\b[A-Za-z]\d{7}\b/g, 'PASSPORT', false],
  [/\b(?:[A-Z]{2}\s)?[A-Z]{2,3}-\d{4}\b|\b\d{1,3}\s?sri\s?\d{4}\b/gi, 'VEHICLE', false],
];

export function maskForTitle(text: string): string {
  let out = text.replace(/⟦pii:([a-z_]+):[0-9a-f]{32}⟧/g, (_m, kind: string) => `[${LABELS[kind] ?? 'PRIVATE'}]`);
  for (const [re, label, keepPrefix] of rules) {
    out = keepPrefix ? out.replace(re, (_m, prefix: string) => `${prefix}[${label}]`) : out.replace(re, `[${label}]`);
  }
  return out;
}
