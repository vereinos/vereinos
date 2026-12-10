import { detectLanguage, isOffered, type Language } from '@/i18n';

export const COLOR_SCHEMES = ['system', 'light', 'dark'] as const;
export type ColorScheme = (typeof COLOR_SCHEMES)[number];

/** The navigation rail from 600px: icons with labels, or icons only. */
export const RAILS = ['labels', 'icons'] as const;
export type Rail = (typeof RAILS)[number];

export interface Settings {
  scheme: ColorScheme;
  language: Language;
  rail: Rail;
}

/** Only colour scheme, language and rail live here – no personal data. */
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
  const fallback: Settings = { scheme: 'system', language: detectLanguage(languages), rail: 'labels' };
  try {
    const raw = storage()?.getItem(STORAGE_KEY);
    if (!raw) return fallback;
    const parsed: unknown = JSON.parse(raw);
    if (typeof parsed !== 'object' || parsed === null) return fallback;
    const { scheme, language, rail } = parsed as Record<string, unknown>;
    return {
      scheme: COLOR_SCHEMES.includes(scheme as ColorScheme)
        ? (scheme as ColorScheme)
        : fallback.scheme,
      // A language no longer offered is detected anew.
      language: isOffered(language) ? language : fallback.language,
      rail: RAILS.includes(rail as Rail) ? (rail as Rail) : fallback.rail,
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
