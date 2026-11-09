import i18next, { type i18n, type InitOptions } from 'i18next';
import { initReactI18next } from 'react-i18next';
import { detectLanguage as detect, LANGUAGES, type Language, onTopbarLanguage } from '@vereinos/ui/lib/languages';
import de from './locales/de.json';
import en from './locales/en.json';

export { LANGUAGES, type Language } from '@vereinos/ui/lib/languages';

/**
 * The languages this surface offers. Maintained by hand: a language joins once
 * scripts/i18ncheck reports at least 90 % coverage (CONTRIBUTING.md).
 */
export const OFFERED: readonly Language[] = ['de', 'en'];

type Translation = Record<string, unknown>;
type Loader = () => Promise<Translation>;

export const resources = {
  de: { translation: de },
  en: { translation: en },
} as const;

// Lazy, so every other language is its own chunk and the bundle does not grow.
const files = import.meta.glob<Translation>(['./locales/*.json', '!./locales/de.json', '!./locales/en.json'], {
  import: 'default',
});
const LOADERS: Partial<Record<Language, Loader>> = Object.fromEntries(
  Object.entries(files).map(([path, load]) => [path.slice('./locales/'.length, -'.json'.length), load]),
);

/** First offered browser language, otherwise English. */
export function detectLanguage(preferred: readonly string[], offered: readonly Language[] = OFFERED): Language {
  return detect(preferred, offered);
}

/**
 * Loads the texts of lng into instance unless they are there already. The
 * caller switches the language afterwards, so the old texts stay until the
 * new ones arrived.
 */
export async function loadLanguage(instance: i18n, lng: Language, loaders = LOADERS): Promise<void> {
  if (instance.hasResourceBundle(lng, 'translation')) return;
  const load = loaders[lng];
  if (!load) return;
  instance.addResourceBundle(lng, 'translation', await load(), true, true);
}

export function createI18n(lng: Language, options: InitOptions = {}): i18n {
  const instance = i18next.createInstance();
  void instance.use(initReactI18next).init({
    resources,
    lng,
    // Missing or empty texts show English, never the key.
    fallbackLng: ['en', 'de'],
    returnEmptyString: false,
    supportedLngs: [...LANGUAGES],
    initAsync: false,
    interpolation: { escapeValue: false }, // React escapes
    ...options,
  });
  return instance;
}

/**
 * Follows the language the account chose in the core, which the top bar
 * announces (sdk/topbar.md), if this surface offers it: loads its texts,
 * switches and sets <html lang>. Nothing is stored here; the bar announces
 * it again at the next visit. Returns the function that stops following.
 */
export function followTopbarLanguage(instance: i18n, target: EventTarget = document, loaders = LOADERS): () => void {
  return onTopbarLanguage(OFFERED, (lng) => {
    const show = () => {
      void instance.changeLanguage(lng);
      document.documentElement.lang = lng;
    };
    loadLanguage(instance, lng, loaders).then(show, show);
  }, target);
}
