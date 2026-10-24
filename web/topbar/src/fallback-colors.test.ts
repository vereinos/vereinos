import { describe, expect, it } from 'vitest';
import { buildTheme, DEFAULT_SEED } from '@vereinos/ui/theme';
import { FALLBACK_COLORS, FALLBACK_ROLES } from './fallback-colors';

describe('fallback colours', () => {
  it.each(['light', 'dark'] as const)('equal the %s theme of the default club colour', (mode) => {
    const theme = buildTheme(DEFAULT_SEED, mode);
    for (const role of FALLBACK_ROLES) {
      expect(FALLBACK_COLORS[mode][role], role).toBe(theme[role]);
    }
  });
});
