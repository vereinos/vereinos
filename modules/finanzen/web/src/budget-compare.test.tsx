import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { createI18n } from './i18n';
import { diffText } from './pages/overview';
import { FakeServer } from './test/fake-server';
import { eventually, plain, renderApp, until } from './test/helpers';
import { setWide } from './test/setup';
import type { BudgetComparison, BudgetFigures, Overview } from './types';

const de = createI18n('de').t;
const en = createI18n('en').t;

function figures(pIn: number, pOut: number, aIn: number, aOut: number): BudgetFigures {
  return {
    planned_in_cents: pIn,
    planned_out_cents: pOut,
    planned_surplus_cents: pIn - pOut,
    in_cents: aIn,
    out_cents: aOut,
    surplus_cents: aIn - aOut,
    diff_in_cents: aIn - pIn,
    diff_out_cents: aOut - pOut,
    diff_surplus_cents: aIn - aOut - (pIn - pOut),
  };
}

/** Version 2 of 2026: fees above plan, rent as planned, the bar not planned, VV only planned (made up). */
const BUDGET: BudgetComparison = {
  budget_id: 'b-2',
  version: 2,
  adopted_on: '2026-03-12',
  adopted_body: 'MEMBERS_MEETING',
  lines: [
    { area: 'IDEELL', category_id: 'cat-fee', key: 'fees', name_de: 'Mitgliedsbeiträge', name_en: 'Membership fees', planned_in_cents: 100000, planned_out_cents: 0, in_cents: 120000, out_cents: 0, diff_in_cents: 20000, diff_out_cents: 0, planned_in: true, planned_out: false },
    { area: 'VV', category_id: 'cat-int', key: 'interest', name_de: 'Zinsen', name_en: 'Interest', planned_in_cents: 5000, planned_out_cents: 0, in_cents: 0, out_cents: 0, diff_in_cents: -5000, diff_out_cents: 0, planned_in: true, planned_out: false },
    { area: 'ZB', category_id: 'cat-rent', key: 'rent', name_de: 'Hallenmiete', name_en: null, planned_in_cents: 0, planned_out_cents: 30000, in_cents: 0, out_cents: 30000, diff_in_cents: 0, diff_out_cents: 0, planned_in: false, planned_out: true },
    { area: 'WGB', category_id: 'cat-bar', key: 'bar', name_de: 'Theke', name_en: 'Bar', planned_in_cents: 0, planned_out_cents: 0, in_cents: 70000, out_cents: 0, diff_in_cents: 70000, diff_out_cents: 0, planned_in: false, planned_out: false },
  ],
  areas: [
    { area: 'IDEELL', ...figures(100000, 0, 120000, 0) },
    { area: 'VV', ...figures(5000, 0, 0, 0) },
    { area: 'ZB', ...figures(0, 30000, 0, 30000) },
    { area: 'WGB', ...figures(0, 0, 70000, 0) },
  ],
  totals: figures(105000, 30000, 190000, 30000),
};

let server: FakeServer;

function setUp(overview: Partial<Overview>) {
  server = new FakeServer();
  server.overview = structuredClone({ as_of: '2026-06-01', ...overview });
}

const section = (root: HTMLElement) => root.querySelector<HTMLElement>('section[aria-labelledby="overview-budget"]');

describe('Soll und Ist in the overview', () => {
  beforeEach(() => {
    vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] });
  });
  afterEach(() => {
    vi.useRealTimers();
  });

  for (const [lang, t, wide] of [
    ['de', de, false],
    ['en', en, true],
  ] as const) {
    it(`shows head, every category with planned, actual and actual − planned, and the sums in ${lang} (${wide ? 'wide' : '360 px'})`, async () => {
      setWide(wide);
      setUp({ budget: BUDGET });
      const app = await renderApp({ path: '/overview?year=2026', language: lang });
      await until(() => section(app.container) !== null);
      const s = section(app.container)!;
      const money = (c: number) => plain(new Intl.NumberFormat(lang, { style: 'currency', currency: 'EUR' }).format(c / 100));
      const text = plain(s.textContent ?? '');

      // Below "nach Bereichen", the other sections as they were.
      const headings = [...app.container.querySelectorAll('h2')].map((h) => h.textContent);
      expect(headings.indexOf(t('overview.plan.title', { year: 2026 }))).toBe(headings.indexOf(t('overview.areas.title')) + 1);
      expect(app.container.querySelector('[data-budget-none]')).toBeNull();

      const day = lang === 'de' ? '12.03.2026' : 'Mar 12, 2026';
      // First that planned is the whole year, then which version is compared.
      const paras = [...s.querySelectorAll(':scope > p')].map((p) => plain(p.textContent ?? ''));
      expect(paras[0]).toBe(plain(t('overview.plan.yearly', { day: lang === 'de' ? '01.06.2026' : 'Jun 1, 2026' })));
      expect(paras[1]).toBe(plain(`${t('overview.plan.head', { version: 2, day, body: t('budget.body.MEMBERS_MEETING') })} ${t('overview.plan.latest')}`));
      expect(s.querySelector('a[href="/budget?year=2026"]')?.textContent).toBe(t('overview.plan.show', { year: 2026 }));
      expect(s.querySelector('a[href$="/hilfe/finanzen-haushalt#soll-ist"]')).not.toBeNull();

      // A card per area with its categories, no table.
      expect(s.querySelector('table')).toBeNull();
      const cards = [...s.querySelectorAll(':scope > ul > li')];
      expect(cards.map((c) => c.querySelector('h3')?.textContent)).toEqual(['IDEELL', 'VV', 'ZB', 'WGB'].map((a) => t(`area.name.${a}`)));
      const category = (name: string) => {
        const h = [...s.querySelectorAll('h4')].find((e) => e.textContent === name);
        if (!h) throw new Error(`no category ${name}`);
        return h.closest('li')!;
      };
      const rows = (el: Element) => [...el.querySelectorAll('[data-budget-compare] dl > div')].map((d) => plain(d.textContent ?? ''));

      const fees = category(lang === 'en' ? 'Membership fees' : 'Mitgliedsbeiträge');
      expect(fees.querySelectorAll('[data-budget-compare]')).toHaveLength(1);
      expect(rows(fees)).toEqual([
        `${t('overview.plan.planned')}${money(100000)}`,
        `${t('overview.plan.actual')}${money(120000)}`,
        `${t('overview.plan.diff')}+${money(20000)} ${t('overview.plan.more.in')}`,
      ]);
      expect(rows(category(lang === 'en' ? 'Interest' : 'Zinsen'))[2]).toBe(`${t('overview.plan.diff')}−${money(5000)} ${t('overview.plan.less.in')}`);
      const rent = category('Hallenmiete');
      expect(plain(rent.querySelector('[data-budget-compare] p')?.textContent ?? '')).toBe(t('overview.sums.out'));
      expect(rows(rent)[2]).toBe(`${t('overview.plan.diff')}${money(0)} ${t('overview.plan.equal')}`);
      // Not planned: planned 0 with the word.
      expect(rows(category(lang === 'en' ? 'Bar' : 'Theke'))[0]).toBe(`${t('overview.plan.planned')}${plain(t('overview.plan.notPlanned', { amount: money(0) }))}`);
      expect(text).toContain(plain(t('overview.plan.notPlanned', { amount: money(0) })));

      // Sums of every area and of the year: income, expense and surplus.
      const ideell = s.querySelector('[data-budget-sums="IDEELL"]')!;
      expect(ideell.querySelector('h4')?.textContent).toBe(t('overview.plan.areaSum', { area: t('area.name.IDEELL') }));
      expect(rows(ideell)).toHaveLength(9);
      const total = s.querySelector('[data-budget-sums="total"]')!;
      expect(total.querySelector('h3')?.textContent).toBe(t('overview.plan.total'));
      const totalRows = rows(total);
      expect(totalRows[0]).toBe(`${t('overview.plan.planned')}${money(105000)}`);
      expect(totalRows[1]).toBe(`${t('overview.plan.actual')}${money(190000)}`);
      expect(totalRows[5]).toBe(`${t('overview.plan.diff')}${money(0)} ${t('overview.plan.equal')}`);
      expect(totalRows[8]).toBe(`${t('overview.plan.diff')}+${money(85000)} ${t('overview.plan.more.surplus')}`);
      // The screen reader hears the direction with every list.
      const lists = [...total.querySelectorAll('[data-budget-compare] dl')];
      expect(lists.map((dl) => document.getElementById(dl.getAttribute('aria-labelledby') ?? '')?.textContent)).toEqual(
        ['in', 'out', 'surplus'].map((k) => t(`overview.sums.${k}`)),
      );
      // No colour as a judgement.
      expect(s.querySelector('[class*="text-error"], [class*="text-warning"], [class*="bg-error"]')).toBeNull();
      expect(server.calls.filter((c) => c.method !== 'GET')).toEqual([]);
    });
  }

  it('without an adopted budget says so with the link to the budget page and compares nothing', async () => {
    setUp({ budget: null });
    const app = await renderApp({ path: '/overview?year=2026' });
    const none = await eventually(() => {
      const el = app.container.querySelector<HTMLElement>('[data-budget-none]');
      if (!el) throw new Error('no sentence');
      return el;
    });
    // The reason and the next step, set apart from the transfers, with help.
    expect(plain(none.querySelector('p')?.textContent ?? '')).toBe(`${de('overview.plan.none', { year: 2026 })} ${de('overview.plan.noneWhy')}`);
    expect(none.querySelector('a[href="/budget?year=2026"]')?.textContent).toBe(de('overview.plan.noneLink', { year: 2026 }));
    expect(none.querySelector('a[href$="/hilfe/finanzen-haushalt#soll-ist"]')).not.toBeNull();
    expect(none.closest('section')?.getAttribute('aria-labelledby')).toBe('overview-areas');
    expect(section(app.container)).toBeNull();
    expect(app.container.querySelector('[data-budget-compare]')).toBeNull();
    expect(app.text()).not.toContain(de('overview.plan.diff'));
  });

  it('shows a deficit smaller than planned as a higher surplus and an area without lines by its sentence only', async () => {
    // Planned −100 €, actual −50 €: half the planned expense, nothing planned in.
    setUp({
      budget: {
        ...BUDGET,
        lines: [{ area: 'IDEELL', category_id: 'cat-rent', key: 'rent', name_de: 'Hallenmiete', name_en: null, planned_in_cents: 0, planned_out_cents: 10000, in_cents: 0, out_cents: 5000, diff_in_cents: 0, diff_out_cents: -5000, planned_in: false, planned_out: true }],
        areas: [
          { area: 'IDEELL', ...figures(0, 10000, 0, 5000) },
          { area: 'VV', ...figures(0, 0, 0, 0) },
          { area: 'ZB', ...figures(0, 0, 0, 0) },
          { area: 'WGB', ...figures(0, 0, 0, 0) },
        ],
        totals: figures(0, 10000, 0, 5000),
      },
    });
    const app = await renderApp({ path: '/overview?year=2026' });
    await until(() => section(app.container) !== null);
    const s = section(app.container)!;
    const rows = (el: Element) => [...el.querySelectorAll('[data-budget-compare] dl > div')].map((d) => plain(d.textContent ?? ''));
    for (const sums of [s.querySelector('[data-budget-sums="IDEELL"]')!, s.querySelector('[data-budget-sums="total"]')!]) {
      const r = rows(sums);
      expect(r[6]).toBe(`${de('overview.plan.planned')}-100,00 €`);
      expect(r[7]).toBe(`${de('overview.plan.actual')}-50,00 €`);
      expect(r[8]).toBe(`${de('overview.plan.diff')}+50,00 € ${de('overview.plan.more.surplus')}`);
      expect(r[8]).toBe(`${de('overview.plan.diff')}+50,00 € Überschuss höher als geplant`);
    }
    const cards = [...s.querySelectorAll(':scope > ul > li')];
    for (const area of ['VV', 'ZB', 'WGB']) {
      const card = cards.find((c) => c.querySelector('h3')?.textContent === de(`area.name.${area}`))!;
      expect(plain(card.textContent ?? '')).toBe(`${de(`area.name.${area}`)}${de('overview.plan.empty')}`);
      expect(s.querySelector(`[data-budget-sums="${area}"]`)).toBeNull();
    }
    expect(s.querySelectorAll('[data-budget-sums]')).toHaveLength(2);
  });

  it('keeps a large negative amount and a long category name inside 360 px', async () => {
    const long = 'Zuschüsse für Übungsleiterinnen und Übungsleiter im Kinder- und Jugendbereich einschließlich Fahrtkosten';
    const cents = -123456789;
    setUp({
      budget: {
        ...BUDGET,
        lines: [{ area: 'IDEELL', category_id: 'cat-long', key: 'long', name_de: long, name_en: null, planned_in_cents: 0, planned_out_cents: 0, in_cents: 0, out_cents: cents, diff_in_cents: 0, diff_out_cents: cents, planned_in: false, planned_out: false }],
      },
    });
    const app = await renderApp({ path: '/overview?year=2026' });
    await until(() => section(app.container) !== null);
    const s = section(app.container)!;
    const h = [...s.querySelectorAll('h4')].find((e) => e.textContent === long)!;
    expect(h.className).toContain('break-words');
    expect(h.closest('ul')!.closest('li')!.className).toContain('min-w-0');
    const amount = plain(new Intl.NumberFormat('de', { style: 'currency', currency: 'EUR' }).format(cents / 100));
    expect(amount).toBe('-1.234.567,89 €');
    const dds = [...h.closest('li')!.querySelectorAll('dd')];
    // Planned: "0,00 €, nicht geplant" without a gap before the comma, the amount whole.
    expect(plain(dds[0]!.textContent ?? '')).toBe(plain(de('overview.plan.notPlanned', { amount: '0,00\u00a0€' })));
    expect(plain(dds[0]!.textContent ?? '')).toBe('0,00 €, nicht geplant');
    expect(dds[0]!.querySelector('span.whitespace-nowrap')?.textContent).toBe('0,00\u00a0€');
    // Actual and difference never break inside the amount.
    expect(dds[1]!.className).toContain('whitespace-nowrap');
    expect(plain(dds[1]!.textContent ?? '')).toBe(amount);
    const diff = dds[2]!.querySelector('span.whitespace-nowrap')!;
    expect(plain(diff.textContent ?? '')).toBe('−1.234.567,89 €');
    expect(plain(dds[2]!.textContent ?? '')).toBe(`−1.234.567,89 € ${de('overview.plan.less.out')}`);
  });

  it('words every difference with sign and a word for its direction', () => {
    for (const [lang, t] of [
      ['de', de],
      ['en', en],
    ] as const) {
      for (const kind of ['in', 'out', 'surplus'] as const) {
        expect(diffText(1234, kind, lang, t)).toEqual({ amount: `+${new Intl.NumberFormat(lang, { style: 'currency', currency: 'EUR' }).format(12.34)}`, word: t(`overview.plan.more.${kind}`) });
        expect(diffText(-1, kind, lang, t).amount.startsWith('−')).toBe(true);
        expect(diffText(-1, kind, lang, t).word).toBe(t(`overview.plan.less.${kind}`));
        expect(diffText(0, kind, lang, t).word).toBe(t('overview.plan.equal'));
      }
      // Every word is its own: income, expense and surplus never sound alike.
      const words = ['more', 'less'].flatMap((m) => ['in', 'out', 'surplus'].map((k) => t(`overview.plan.${m}.${k}`)));
      expect(new Set([...words, t('overview.plan.equal')]).size).toBe(7);
    }
    for (const k of ['title', 'head', 'latest', 'yearly', 'none', 'noneWhy', 'noneLink', 'planned', 'actual', 'diff', 'notPlanned', 'more.in', 'more.out', 'more.surplus', 'less.in', 'less.out', 'less.surplus', 'equal']) {
      expect(de(`overview.plan.${k}`)).not.toBe(en(`overview.plan.${k}`));
    }
  });
});
