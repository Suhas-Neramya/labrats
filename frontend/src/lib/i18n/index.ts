export type AppLanguage = 'en' | 'si' | 'ta';

// English strings are the keys, so only other languages need a dictionary.
const loaders: Record<Exclude<AppLanguage, 'en'>, () => Promise<{ default: Record<string, string> }>> = {
  si: () => import('./si.ts'),
  ta: () => import('./ta.ts'),
};
const dictionaries: Partial<Record<AppLanguage, Record<string, string>>> = {};

/** Loads a language before it is selected; translate() stays synchronous. */
export async function loadLanguage(language: AppLanguage): Promise<void> {
  if (language !== 'en') dictionaries[language] ??= (await loaders[language]()).default;
}

export function translate(key: string, language: AppLanguage): string {
  return dictionaries[language]?.[key] ?? key;
}
