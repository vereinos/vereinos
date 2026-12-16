// axe cannot measure the contrast of SVG text, so this test does it for
// the axis labels of the line chart: the role they are filled with against
// surface and against the ground the charts stand on (bg-background of
// components/layout.tsx), for two club colours in light and dark mode.
import { act } from 'react';
import { createRoot } from 'react-dom/client';
import { I18nextProvider } from 'react-i18next';
import { describe, expect, it } from 'vitest';
import { buildTheme, type ColorRole, DEFAULT_SEED, type ThemeMode } from '@vereinos/ui/theme';
import { LineChart } from './components/line-chart';
import { createI18n } from './i18n';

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

/** The colour roles of the axis labels, read from the fill-* class of each <text>. */
async function axisRoles(): Promise<string[]> {
  const container = document.createElement('div');
  document.body.append(container);
  const root = createRoot(container);
  await act(async () =>
    root.render(
      <I18nextProvider i18n={createI18n('de')}>
        <LineChart
          series={[{ key: 'strength', points: [{ date: new Date(2026, 4, 1), value: 2 }, { date: new Date(2026, 5, 1), value: 4 }] }]}
          names={['Stärke']}
          max={5}
          ticks={[0, 5]}
          title="Verlauf"
          description="2 Durchsichten."
        />
      </I18nextProvider>,
    ),
  );
  const roles = [...container.querySelectorAll('text')].map((el) => {
    const fill = [...el.classList].find((c) => c.startsWith('fill-'));
    if (!fill) throw new Error(`axis label "${el.textContent}" without fill-* class`);
    return fill.slice('fill-'.length);
  });
  act(() => root.unmount());
  container.remove();
  return [...new Set(roles)];
}

const seeds = [DEFAULT_SEED, '#b25e00'];
const modes: ThemeMode[] = ['light', 'dark'];
const grounds: ColorRole[] = ['surface', 'background'];

describe('axis labels of the line chart', () => {
  it('reach 4.5:1 against surface and the page ground for two colours, light and dark', async () => {
    const roles = await axisRoles();
    expect(roles.length).toBeGreaterThan(0);
    for (const seed of seeds) {
      for (const mode of modes) {
        const theme = buildTheme(seed, mode);
        for (const role of roles) {
          expect(Object.keys(theme), role).toContain(role);
          for (const ground of grounds) {
            expect(contrast(theme[role as ColorRole], theme[ground]), `${role} on ${ground}, ${seed} ${mode}`).toBeGreaterThanOrEqual(4.5);
          }
        }
      }
    }
  });
});
