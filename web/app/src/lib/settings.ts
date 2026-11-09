import { detectLanguage, isOffered, type Language } from '@/i18n';

export const COLOR_SCHEMES = ['system', 'light', 'dark'] as const;
export type ColorScheme = (typeof COLOR_SCHEMES)[number];

export interface Settings {
  scheme: ColorScheme;
  language: Language;
}

/** Only the colour scheme and language live here – no personal data. */
export const STORAGE_KEY = 'vereinos.settings';

function storage(): Storage | undefined {
  try {
    return window.localStorage;
  } catch {
    return undefined; // blocked, e.g. by privacy settings
  }
}

export function loadSettings(
  languages: readonly string[] = navigator.languages,
): Settings {
  const fallback: Settings = { scheme: 'system', language: detectLanguage(languages) };
  try {
    const raw = storage()?.getItem(STORAGE_KEY);
    if (!raw) return fallback;
    const parsed: unknown = JSON.parse(raw);
    if (typeof parsed !== 'object' || parsed === null) return fallback;
    const { scheme, language } = parsed as Record<string, unknown>;
    return {
      scheme: COLOR_SCHEMES.includes(scheme as ColorScheme)
        ? (scheme as ColorScheme)
        : fallback.scheme,
      // A language no longer offered is detected anew.
      language: isOffered(language) ? language : fallback.language,
    };
  } catch {
    return fallback;
  }
}

export function saveSettings(settings: Settings): void {
  try {
    storage()?.setItem(STORAGE_KEY, JSON.stringify(settings));
  } catch {
    // Quota or privacy mode: the choice still applies for this visit.
  }
}

export function prefersDark(): boolean {
  return window.matchMedia?.('(prefers-color-scheme: dark)').matches ?? false;
}

export function resolveMode(scheme: ColorScheme, dark: boolean): 'light' | 'dark' {
  if (scheme === 'system') return dark ? 'dark' : 'light';
  return scheme;
}
