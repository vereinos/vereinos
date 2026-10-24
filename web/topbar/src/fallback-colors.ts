/**
 * Built-in fallbacks for the M3 colour roles the bar uses, for module pages
 * that do not set --md-sys-color-*. They are the default club colour
 * (DEFAULT_SEED of @vereinos/ui/theme) in light and dark mode;
 * fallback-colors.test.ts keeps them equal to buildTheme(). This is the only
 * source file of the bar with colour values.
 */
export const FALLBACK_ROLES = [
  'surface-container',
  'surface-container-high',
  'on-surface',
  'on-surface-variant',
  'primary',
  'on-primary',
  'primary-container',
  'on-primary-container',
  'secondary-container',
  'on-secondary-container',
  'error',
  'on-error',
  'outline-variant',
  'scrim',
  'shadow',
] as const;

export type FallbackRole = (typeof FALLBACK_ROLES)[number];

export const FALLBACK_COLORS: Record<'light' | 'dark', Record<FallbackRole, string>> = {
  light: {
    'surface-container': '#e9efea',
    'surface-container-high': '#e4eae4',
    'on-surface': '#171d1a',
    'on-surface-variant': '#404944',
    primary: '#1a6b51',
    'on-primary': '#ffffff',
    'primary-container': '#a6f2d2',
    'on-primary-container': '#00513b',
    'secondary-container': '#cee9db',
    'on-secondary-container': '#354b41',
    error: '#ba1a1a',
    'on-error': '#ffffff',
    'outline-variant': '#bfc9c2',
    scrim: '#000000',
    shadow: '#000000',
  },
  dark: {
    'surface-container': '#1b211e',
    'surface-container-high': '#252b28',
    'on-surface': '#dee4df',
    'on-surface-variant': '#bfc9c2',
    primary: '#8ad6b6',
    'on-primary': '#003828',
    'primary-container': '#00513b',
    'on-primary-container': '#a6f2d2',
    'secondary-container': '#354b41',
    'on-secondary-container': '#cee9db',
    error: '#ffb4ab',
    'on-error': '#690005',
    'outline-variant': '#404944',
    scrim: '#000000',
    shadow: '#000000',
  },
};
