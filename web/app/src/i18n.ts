import i18next, { type i18n, type InitOptions } from 'i18next';
import { initReactI18next } from 'react-i18next';
import { detectLanguage as detect, isOffered as offeredIn, LANGUAGES, type Language } from '@vereinos/ui/lib/languages';
import de from './locales/de.json';
import en from './locales/en.json';

export { isLanguage, LANGUAGES, type Language } from '@vereinos/ui/lib/languages';

/**
 * The languages users can choose. Maintained by hand: a language joins once
 * scripts/i18ncheck reports at least 90 % coverage (CONTRIBUTING.md).
 */
export const OFFERED: readonly Language[] = ['de', 'en'];

/** The languages texts are written in; the core has its own texts (help, mail) only in these. */
export const SOURCE_LANGUAGES = ['de', 'en'] as const;
export type SourceLanguage = (typeof SOURCE_LANGUAGES)[number];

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

export function isOffered(value: unknown, offered: readonly Language[] = OFFERED): value is Language {
  return offeredIn(value, offered);
}

/** The language for texts of the core: German stays German, all others get English. */
export function sourceLanguage(lng: string): SourceLanguage {
  return lng === 'de' ? 'de' : 'en';
}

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
