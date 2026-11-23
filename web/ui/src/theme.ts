import {
  argbFromHex,
  type DynamicScheme,
  Hct,
  hexFromArgb,
  SchemeTonalSpot,
  TonalPalette,
} from '@material/material-color-utilities';

export type ThemeMode = 'light' | 'dark';

/** Colour of a club that has not chosen one (the core stores null). */
export const DEFAULT_SEED = '#1e6b52';

/**
 * Suggested club colours for the setup wizard, the default first. Each id
 * has a name in the app's locales. All give readable M3 schemes in light
 * and dark mode.
 */
export const SEED_SUGGESTIONS = [
  { id: 'green', hex: DEFAULT_SEED },
  { id: 'blue', hex: '#1f5fa8' },
  { id: 'red', hex: '#a8322d' },
  { id: 'orange', hex: '#b25e00' },
  { id: 'violet', hex: '#6750a4' },
  { id: 'petrol', hex: '#00687a' },
] as const;

/**
 * Amber for warnings: M3 has no such role, and a warning must look the same
 * whatever the club colour, like error. Tone 40 in light, 80 in dark mode.
 */
const WARNING_PALETTE = TonalPalette.fromHueAndChroma(70, 60);

/** M3 colour roles, exposed as --md-sys-color-<role>; warning is our own. */
export const COLOR_ROLES = {
  primary: (s) => s.primary,
  'on-primary': (s) => s.onPrimary,
  'primary-container': (s) => s.primaryContainer,
  'on-primary-container': (s) => s.onPrimaryContainer,
  secondary: (s) => s.secondary,
  'on-secondary': (s) => s.onSecondary,
  'secondary-container': (s) => s.secondaryContainer,
  'on-secondary-container': (s) => s.onSecondaryContainer,
  tertiary: (s) => s.tertiary,
  'on-tertiary': (s) => s.onTertiary,
  'tertiary-container': (s) => s.tertiaryContainer,
  'on-tertiary-container': (s) => s.onTertiaryContainer,
  error: (s) => s.error,
  'on-error': (s) => s.onError,
  'error-container': (s) => s.errorContainer,
  'on-error-container': (s) => s.onErrorContainer,
  warning: (s) => WARNING_PALETTE.tone(s.isDark ? 80 : 40),
  background: (s) => s.background,
  'on-background': (s) => s.onBackground,
  surface: (s) => s.surface,
  'surface-dim': (s) => s.surfaceDim,
  'surface-bright': (s) => s.surfaceBright,
  'surface-container-lowest': (s) => s.surfaceContainerLowest,
  'surface-container-low': (s) => s.surfaceContainerLow,
  'surface-container': (s) => s.surfaceContainer,
  'surface-container-high': (s) => s.surfaceContainerHigh,
  'surface-container-highest': (s) => s.surfaceContainerHighest,
  'surface-variant': (s) => s.surfaceVariant,
  'on-surface': (s) => s.onSurface,
  'on-surface-variant': (s) => s.onSurfaceVariant,
  outline: (s) => s.outline,
  'outline-variant': (s) => s.outlineVariant,
  'inverse-surface': (s) => s.inverseSurface,
  'inverse-on-surface': (s) => s.inverseOnSurface,
  'inverse-primary': (s) => s.inversePrimary,
  shadow: (s) => s.shadow,
  scrim: (s) => s.scrim,
} satisfies Record<string, (scheme: DynamicScheme) => number>;

export type ColorRole = keyof typeof COLOR_ROLES;
export type Theme = Record<ColorRole, string>;

const HEX = /^#?[0-9a-f]{6}$/i;

/** Derives all M3 colour roles (as #rrggbb) from one seed colour. */
export function buildTheme(seedHex: string, mode: ThemeMode): Theme {
  if (!HEX.test(seedHex)) {
    throw new RangeError(`invalid seed colour: ${seedHex}`);
  }
  const seed = seedHex.startsWith('#') ? seedHex : `#${seedHex}`;
  const scheme = new SchemeTonalSpot(
    Hct.fromInt(argbFromHex(seed)),
    mode === 'dark',
    0,
  );
  const theme = {} as Theme;
  for (const [role, pick] of Object.entries(COLOR_ROLES)) {
    theme[role as ColorRole] = hexFromArgb(pick(scheme));
  }
  return theme;
}

/**
 * Colours of QR codes: dark modules on a light ground from the light
 * scheme, whatever the mode, because not every authenticator app reads an
 * inverted code.
 */
export function qrColors(seedHex: string): { fg: string; bg: string } {
  const light = buildTheme(seedHex, 'light');
  return { fg: light['on-surface'], bg: light['surface-container-lowest'] };
}

/**
 * Sets --md-sys-color-* (and --vos-qr-fg/--vos-qr-bg) on <html> via CSSOM
 * (allowed by the CSP, unlike inline <style>) and toggles the `dark` class
 * used by Tailwind.
 */
export function applyTheme(
  seedHex: string,
  mode: ThemeMode,
  root: HTMLElement = document.documentElement,
): void {
  const theme = buildTheme(seedHex, mode);
  for (const [role, value] of Object.entries(theme)) {
    root.style.setProperty(`--md-sys-color-${role}`, value);
  }
  const qr = qrColors(seedHex);
  root.style.setProperty('--vos-qr-fg', qr.fg);
  root.style.setProperty('--vos-qr-bg', qr.bg);
  root.style.setProperty('color-scheme', mode);
  root.classList.toggle('dark', mode === 'dark');
}
