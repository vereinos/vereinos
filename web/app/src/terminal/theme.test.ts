import { describe, expect, it } from 'vitest';
import { applyTheme, DEFAULT_SEED } from '@vereinos/ui/theme';
import { themeFromTokens, watchTheme } from './theme';

describe('themeFromTokens', () => {
  it('takes the colours from the tokens of the app, light and dark', () => {
    applyTheme(DEFAULT_SEED, 'light');
    const root = getComputedStyle(document.documentElement);
    const token = (n: string) => root.getPropertyValue(`--md-sys-color-${n}`).trim();
    const light = themeFromTokens();
    expect(light.background).toBe(token('surface-container'));
    expect(light.foreground).toBe(token('on-surface'));
    expect(light.cursor).toBe(token('primary'));
    expect(light.selectionBackground).toBe(token('primary-container'));
    expect(light.background).toBeTruthy();

    applyTheme(DEFAULT_SEED, 'dark');
    const dark = themeFromTokens();
    expect(dark.background).not.toBe(light.background);
    expect(dark.foreground).not.toBe(light.foreground);
  });

  it('leaves a colour to xterm when its token is missing', () => {
    expect(themeFromTokens().background).toBeUndefined();
  });

  it('notices a change of the theme', async () => {
    let changes = 0;
    const stop = watchTheme(() => changes++);
    applyTheme(DEFAULT_SEED, 'dark');
    await Promise.resolve();
    expect(changes).toBeGreaterThan(0);
    stop();
    const before = changes;
    applyTheme(DEFAULT_SEED, 'light');
    await Promise.resolve();
    expect(changes).toBe(before);
  });
});
