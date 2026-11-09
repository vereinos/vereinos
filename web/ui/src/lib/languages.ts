/**
 * The languages of all surfaces (web/app, web/chat, web/imkerei, web/topbar):
 * the EU languages and Simplified Chinese. Each surface has a locale file per
 * code and its own list of offered languages. scripts/i18ncheck keeps a copy.
 */
export const LANGUAGES = [
  'bg', 'cs', 'da', 'de', 'el', 'en', 'es', 'et', 'fi', 'fr', 'ga', 'hr', 'hu',
  'it', 'lt', 'lv', 'mt', 'nl', 'pl', 'pt', 'ro', 'sk', 'sl', 'sv', 'zh-Hans',
] as const;
export type Language = (typeof LANGUAGES)[number];

export function isLanguage(value: unknown): value is Language {
  return LANGUAGES.includes(value as Language);
}

export function isOffered(value: unknown, offered: readonly Language[]): value is Language {
  return offered.includes(value as Language);
}

function candidate(tag: string): string {
  const lower = tag.toLowerCase();
  // Simplified Chinese; zh-TW and zh-HK write traditional characters.
  if (['zh', 'zh-cn', 'zh-sg', 'zh-hans'].includes(lower) || lower.startsWith('zh-hans-')) return 'zh-Hans';
  if (lower.startsWith('zh-')) return '';
  return lower.split('-')[0] ?? '';
}

/** First offered browser language, otherwise English. */
export function detectLanguage(preferred: readonly string[], offered: readonly Language[]): Language {
  for (const tag of preferred) {
    const lng = candidate(tag);
    if (isOffered(lng, offered)) return lng;
  }
  return 'en';
}
