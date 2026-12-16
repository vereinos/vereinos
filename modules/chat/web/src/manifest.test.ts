import { describe, expect, it } from 'vitest';
import raw from '../public/manifest.webmanifest?raw';

describe('web app manifest', () => {
  it('has the colours of the icon and a white background, like web/app', () => {
    const m = JSON.parse(raw) as Record<string, unknown>;
    expect(m.theme_color).toBe('#1e6b52');
    expect(m.background_color).toBe('#ffffff');
  });
});
