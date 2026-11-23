import i18next, { type i18n, type InitOptions } from 'i18next';
import { initReactI18next } from 'react-i18next';
import { detectLanguage as detect, type Language, onTopbarLanguage } from '@vereinos/ui/lib/languages';
import de from './locales/de.json';
import en from './locales/en.json';

export type { Language } from '@vereinos/ui/lib/languages';

/** The languages of this surface: German and English (more come later, as in the Imkerei). */
export const OFFERED: readonly Language[] = ['de', 'en'];

export const resources = {
  de: { translation: de },
  en: { translation: en },
} as const;

/** First offered browser language, otherwise English. */
export function detectLanguage(preferred: readonly string[]): Language {
  return detect(preferred, OFFERED);
}

export function createI18n(lng: Language, options: InitOptions = {}): i18n {
  const instance = i18next.createInstance();
  void instance.use(initReactI18next).init({
    resources,
    lng,
    fallbackLng: ['en', 'de'],
    returnEmptyString: false,
    supportedLngs: [...OFFERED],
    initAsync: false,
    interpolation: { escapeValue: false }, // React escapes
    ...options,
  });
  return instance;
}

/**
 * Follows the language the account chose in the core, which the top bar
 * announces (sdk/topbar.md), if this surface offers it. Returns the
 * function that stops following.
 */
export function followTopbarLanguage(instance: i18n, target: EventTarget = document): () => void {
  return onTopbarLanguage(
    OFFERED,
    (lng) => {
      void instance.changeLanguage(lng);
      document.documentElement.lang = lng;
    },
    target,
  );
}
