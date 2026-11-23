// @vitest-environment jsdom
import { describe, expect, it } from 'vitest';
import {
  applyTheme,
  buildTheme,
  COLOR_ROLES,
  DEFAULT_SEED,
  qrColors,
  SEED_SUGGESTIONS,
  type ThemeMode,
} from './theme';

function luminance(hex: string): number {
  const channels = [1, 3, 5].map((i) => {
    const c = parseInt(hex.slice(i, i + 2), 16) / 255;
    return c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
  });
  return 0.2126 * channels[0]! + 0.7152 * channels[1]! + 0.0722 * channels[2]!;
}

function contrast(a: string, b: string): number {
  const [hi, lo] = [luminance(a), luminance(b)].sort((x, y) => y - x);
  return (hi! + 0.05) / (lo! + 0.05);
}

const seeds = [...new Set([DEFAULT_SEED, '#b3261e', '#f5c400', ...SEED_SUGGESTIONS.map((s) => s.hex)])];
const modes: ThemeMode[] = ['light', 'dark'];

describe('buildTheme', () => {
  for (const seed of seeds) {
    for (const mode of modes) {
      it(`sets every role for ${seed} (${mode}) with readable contrast`, () => {
        const theme = buildTheme(seed, mode);
        for (const role of Object.keys(COLOR_ROLES)) {
          expect(theme[role as keyof typeof theme], role).toMatch(
            /^#[0-9a-f]{6}$/,
          );
        }
        expect(contrast(theme.primary, theme['on-primary'])).toBeGreaterThanOrEqual(4.5);
        expect(contrast(theme.surface, theme['on-surface'])).toBeGreaterThanOrEqual(4.5);
        expect(contrast(theme.error, theme['on-error'])).toBeGreaterThanOrEqual(4.5);
        // Symbols and text of a warning on the page and on cards.
        expect(contrast(theme.warning, theme.surface)).toBeGreaterThanOrEqual(3);
        expect(contrast(theme.warning, theme['surface-container-low'])).toBeGreaterThanOrEqual(3);
        // As text on check rows (admin-system: bg-surface-container).
        expect(contrast(theme.warning, theme['surface-container'])).toBeGreaterThanOrEqual(4.5);
        // Primary text on tiles (desk), also on their hover colour.
        expect(contrast(theme.primary, theme['surface-container'])).toBeGreaterThanOrEqual(4.5);
        expect(contrast(theme.primary, theme['surface-container-high'])).toBeGreaterThanOrEqual(4.5);
      });
    }

    it(`differs between light and dark for ${seed}`, () => {
      const light = buildTheme(seed, 'light');
      const dark = buildTheme(seed, 'dark');
      expect(light).not.toEqual(dark);
      expect(light.surface).not.toBe(dark.surface);
      expect(light.primary).not.toBe(dark.primary);
    });
  }

  it('has the same amber warning for every seed', () => {
    for (const mode of modes) {
      const warnings = new Set(seeds.map((seed) => buildTheme(seed, mode).warning));
      expect(warnings.size, mode).toBe(1);
    }
    expect(buildTheme(DEFAULT_SEED, 'light').warning).not.toBe(buildTheme(DEFAULT_SEED, 'dark').warning);
  });

  it('accepts a seed without leading #', () => {
    expect(buildTheme('1e6b52', 'light')).toEqual(buildTheme('#1e6b52', 'light'));
  });

  it('rejects invalid seeds', () => {
    for (const bad of ['', 'red', '#fff', '#12345g', 'rgb(0,0,0)']) {
      expect(() => buildTheme(bad, 'light'), bad).toThrow(RangeError);
    }
  });
});

describe('applyTheme', () => {
  it('sets CSS variables on <html> and toggles the dark class', () => {
    const root = document.documentElement;
    applyTheme(DEFAULT_SEED, 'dark');
    const dark = buildTheme(DEFAULT_SEED, 'dark');
    expect(root.classList.contains('dark')).toBe(true);
    expect(root.style.getPropertyValue('--md-sys-color-primary')).toBe(dark.primary);
    expect(root.style.getPropertyValue('--md-sys-color-surface-container-highest')).toBe(
      dark['surface-container-highest'],
    );

    applyTheme(DEFAULT_SEED, 'light');
    expect(root.classList.contains('dark')).toBe(false);
    expect(root.style.getPropertyValue('--md-sys-color-surface')).toBe(
      buildTheme(DEFAULT_SEED, 'light').surface,
    );
  });

  it('keeps QR codes dark on light in both modes', () => {
    const root = document.documentElement;
    for (const seed of seeds) {
      applyTheme(seed, 'dark');
      const fg = root.style.getPropertyValue('--vos-qr-fg');
      const bg = root.style.getPropertyValue('--vos-qr-bg');
      expect({ fg, bg }).toEqual(qrColors(seed));
      expect(luminance(bg)).toBeGreaterThan(luminance(fg));
      expect(contrast(fg, bg), seed).toBeGreaterThanOrEqual(12);
      applyTheme(seed, 'light');
      expect(root.style.getPropertyValue('--vos-qr-bg')).toBe(bg);
    }
  });

  it('uses the seed it is given', () => {
    applyTheme('#b3261e', 'light');
    expect(document.documentElement.style.getPropertyValue('--md-sys-color-primary')).toBe(
      buildTheme('#b3261e', 'light').primary,
    );
  });
});

describe('SEED_SUGGESTIONS', () => {
  it('starts with the default and has six distinct lower-case colours', () => {
    expect(SEED_SUGGESTIONS[0].hex).toBe(DEFAULT_SEED);
    const hexes = SEED_SUGGESTIONS.map((s) => s.hex);
    expect(new Set(hexes).size).toBe(6);
    for (const hex of hexes) expect(hex).toMatch(/^#[0-9a-f]{6}$/);
  });
});
