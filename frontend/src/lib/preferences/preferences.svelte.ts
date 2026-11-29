import { loadLanguage, translate, type AppLanguage } from '../i18n/index.ts';

/** Theme and language for this device. index.html applies the theme before first paint. */
class Preferences {
  theme = $state('system');
  dark = $state(false);
  language = $state<AppLanguage>('en');
  #scheme: MediaQueryList | undefined;
  #languageRequest = 0;

  /** Reads saved values and follows the system theme until the returned cleanup runs. */
  start() {
    this.theme = document.documentElement.dataset.themePreference ?? 'system';
    let saved: string | null = null;
    try { saved = localStorage.getItem('govai-language'); } catch {}
    if (saved === 'si' || saved === 'ta') void this.#applyLanguage(saved);
    const scheme = this.#scheme = window.matchMedia('(prefers-color-scheme: dark)');
    const update = () => this.#applyTheme();
    scheme.addEventListener('change', update);
    update();
    return () => scheme.removeEventListener('change', update);
  }

  setLanguage(value: string) {
    void this.#applyLanguage(value as AppLanguage);
    try { localStorage.setItem('govai-language', value); } catch {}
  }

  toggleTheme() {
    this.theme = this.dark ? 'light' : 'dark';
    this.#applyTheme();
    try { localStorage.setItem('govai-theme', this.theme); } catch {}
  }

  async #applyLanguage(value: AppLanguage) {
    const request = ++this.#languageRequest;
    try { await loadLanguage(value); } catch { return; } // offline: keep the current language
    if (request !== this.#languageRequest) return; // a newer choice won
    this.language = value;
    document.documentElement.lang = value === 'si' ? 'si-LK' : value === 'ta' ? 'ta-LK' : 'en';
  }

  #applyTheme() {
    this.dark = this.theme === 'dark' || (this.theme === 'system' && !!this.#scheme?.matches);
    document.documentElement.dataset.theme = this.dark ? 'dark' : 'light';
    document.documentElement.dataset.themePreference = this.theme;
    document.querySelector('meta[name="theme-color"]')?.setAttribute('content', this.dark ? '#101010' : '#faf9fa');
  }
}

export const preferences = new Preferences();
export const t = (key: string) => translate(key, preferences.language);
