import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { createI18n } from './i18n';
import { lightNotes } from './pages/overview';
import { FakeServer, quietLights } from './test/fake-server';
import { button, click, controls, eventually, field, plain, queryButton, renderApp, type, unmountAll, until } from './test/helpers';
import { type Printing, stubPrinting } from './test/print';
import { setWide } from './test/setup';
import { type Light, type Overview, RIGHT_READ } from './types';

const de = createI18n('de').t;
const en = createI18n('en').t;

/** A year with sums in every section (made up). */
const FILLED: Partial<Overview> = {
  areas: [
    { area: 'IDEELL', in_cents: 120000, out_cents: 20000, surplus_cents: 100000 },
    { area: 'VV', in_cents: 0, out_cents: 0, surplus_cents: 0 },
    { area: 'ZB', in_cents: 5000, out_cents: 30000, surplus_cents: -25000 },
    { area: 'WGB', in_cents: 70000, out_cents: 10000, surplus_cents: 60000 },
  ],
  categories: [
    { area: 'IDEELL', category_id: 'cat-fee', key: 'fees', name_de: 'Mitgliedsbeiträge', name_en: 'Membership fees', in_cents: 120000, out_cents: 0 },
    { area: 'ZB', category_id: 'cat-rent', key: 'rent', name_de: 'Hallenmiete', name_en: null, in_cents: 0, out_cents: 30000 },
  ],
  // The lines without a cost centre first: the page still puts them last.
  cost_centers: [
    { cost_center_id: null, name: null, in_cents: 190000, out_cents: 50000 },
    { cost_center_id: 'cc-fest', name: 'Sommerfest', in_cents: 5000, out_cents: 10000 },
  ],
  totals: { in_cents: 195000, out_cents: 60000, surplus_cents: 135000 },
  transfers_cents: 2500,
};

let server: FakeServer;
let printing: Printing;

function setUp(overview: Partial<Overview> = FILLED) {
  server = new FakeServer();
  server.overview = structuredClone(overview);
  printing = stubPrinting(() => server);
}

/** The card of a light by its German name. */
function lightCard(root: HTMLElement, name: string): HTMLElement {
  const h = [...root.querySelectorAll('li h3')].find((e) => e.textContent === name);
  if (!h) throw new Error(`no light ${name}`);
  return h.closest('li')!;
}

/** The texts of the h2 headings in order. */
const headings = (root: HTMLElement) => [...root.querySelectorAll('h2')].map((h) => h.textContent);

describe('overview', () => {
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
    it(`shows all six sections with amounts in ${lang} (${wide ? 'wide' : '360 px'})`, async () => {
      setWide(wide);
      setUp();
      const app = await renderApp({ path: '/overview?year=2026', language: lang });
      await until(() => app.text().includes(t('overview.lights.title')));
      expect(server.callsTo('GET', '/api/years/2026/overview')).toHaveLength(1);
      expect(headings(app.container)).toEqual([
        t('overview.stateTitle'),
        t('overview.lights.title'),
        t('overview.areas.title'),
        t('overview.costCenters.title'),
        t('overview.accounts.title'),
        t('overview.notes.title'),
      ]);
      const text = plain(app.text());
      const money = (c: number) => plain(new Intl.NumberFormat(lang, { style: 'currency', currency: 'EUR' }).format(c / 100));
      expect(text).toContain(t('overview.stateLine', { year: 2026, state: t('overview.yearState.OPEN'), day: lang === 'de' ? '25.11.2026' : 'Nov 25, 2026' }));
      expect(text).toContain(plain(t('overview.chainIntact', { count: 0 })));
      // Each action with one line in plain words, no warning while the chain is intact.
      for (const k of ['report', 'print', 'csv']) {
        const b = button(app.container, t(`overview.${k}`));
        expect(document.getElementById(b.getAttribute('aria-describedby')!)?.textContent).toBe(t(`overview.${k}Hint`));
      }
      expect(text).not.toContain(t('overview.reportBroken'));
      // The four areas in their fixed order, then the total and the transfers.
      const areas = [...app.container.querySelectorAll('section[aria-labelledby="overview-areas"] h3')].map((h) => h.textContent);
      expect(areas).toEqual([...['IDEELL', 'VV', 'ZB', 'WGB'].map((a) => t(`area.name.${a}`)), t('overview.areas.total')]);
      expect(text).toContain(money(-25000));
      expect(text).toContain(money(135000));
      expect(text).toContain(plain(t('overview.areas.transfers', { amount: money(2500) })));
      // Categories: name_en in English where there is one, else name_de.
      const details = [...app.container.querySelectorAll('details')];
      expect(details).toHaveLength(2);
      expect(details[0]!.textContent).toContain(lang === 'en' ? 'Membership fees' : 'Mitgliedsbeiträge');
      expect(details[1]!.textContent).toContain('Hallenmiete');
      expect(details[0]!.querySelector('summary')?.textContent).toBe(t('overview.areas.categories', { count: 1 }));
      // Cost centres: the lines without one last.
      const ccs = [...app.container.querySelectorAll('section[aria-labelledby="overview-cost-centers"] h3')].map((h) => h.textContent);
      expect(ccs).toEqual(['Sommerfest', t('overview.costCenters.none')]);
      // Accounts with opening and closing balance.
      expect(text).toContain('K1 · Girokonto');
      expect(text).toContain(money(100000));
      // The notes.
      for (const n of ['no_tax_advice', 'no_depreciation', 'vat_not_in_module']) expect(text).toContain(t(`overview.notes.${n}`));
      // Only reading.
      expect(server.calls.filter((c) => c.method !== 'GET')).toEqual([]);
      expect(controls(app.container).filter((c) => /buchen|storn|speichern|anlegen/i.test(c))).toEqual([]);
    });
  }

  it('a broken chain is an alert with the number, a missing opening balance a note at the account', async () => {
    setUp({ ...FILLED, chain: { head: 'x', count: 7, broken_at: 4 } });
    server.accounts[1]!.opening_cents = null;
    const app = await renderApp({ path: '/overview?year=2026' });
    const alert = await eventually(() => {
      const a = app.container.querySelector('[role="alert"]');
      if (!a) throw new Error('no alert');
      return a;
    });
    expect(alert.textContent).toBe(de('overview.chainBroken', { n: 4 }) + de('overview.chainBrokenAction'));
    expect(app.text()).not.toContain('Kette intakt');
    expect(button(app.container, de('overview.chainHelp')).getAttribute('href')).toBe('https://verein.example/hilfe/finanzen-auswertung#uebersicht');
    // The cash report stays open, with a warning at its button.
    const report = button(app.container, de('overview.report'));
    expect(report.hasAttribute('disabled')).toBe(false);
    const hint = document.getElementById(report.getAttribute('aria-describedby')!);
    expect(hint?.textContent).toContain(de('overview.reportHint'));
    expect(hint?.textContent).toContain(de('overview.reportBroken'));
    const cash = [...app.container.querySelectorAll('section[aria-labelledby="overview-accounts"] li')];
    expect(cash.map((li) => li.textContent?.includes(de('overview.accounts.openingMissing', { year: 2026 })))).toEqual([false, true]);
  });

  it('the year comes from ?year= and the select, as in the cash book', async () => {
    setUp();
    const app = await renderApp({ path: '/overview?year=2025' });
    await until(() => server.callsTo('GET', '/api/years/2025/overview').length === 1);
    await type(field<HTMLSelectElement>(app.container, 'Jahr'), '2026');
    await until(() => server.callsTo('GET', '/api/years/2026/overview').length === 1);
    expect(app.path()).toBe('/overview?year=2026');
    const other = await renderApp({ path: '/overview?year=1999' });
    await until(() => other.text().includes(de('overview.lights.title')));
    expect(field<HTMLSelectElement>(other.container, 'Jahr').value).toBe('2026');
  });

  it('without a fiscal year points to the setup as the cash book does', async () => {
    setUp();
    server.years = [];
    server.rights = [RIGHT_READ, 'finanzen.einrichten'];
    const app = await renderApp({ path: '/overview' });
    await until(() => app.text().includes(de('ledger.emptyTitle')));
    expect(app.container.querySelector('a[href="/setup"]')?.textContent).toBe(de('ledger.setUp'));
    expect(server.callsTo('GET', /overview/)).toEqual([]);
  });

  it('shows loading, then an error with "Erneut versuchen" that loads again', async () => {
    setUp();
    let release!: () => void;
    server.hold = new Promise((r) => (release = r));
    const app = await renderApp({ path: '/overview?year=2026' });
    expect(app.container.querySelector('[role="status"]')?.textContent).toBe(de('state.loading'));
    server.failNext('GET', /\/overview$/, 500);
    server.hold = null;
    release();
    await until(() => app.text().includes(de('error.title')));
    await click(button(app.container, de('action.retry')));
    await until(() => app.text().includes(de('overview.lights.title')));
    expect(server.callsTo('GET', '/api/years/2026/overview')).toHaveLength(2);
  });

  for (const [name, key, path] of [
    ['Kassenbericht (Entwurf)', 'report', '/api/years/2026/report'],
    ['Arbeitsstand drucken', 'print', '/api/years/2026/overview.html'],
  ] as const) {
    it(`"${name}" opens ${path} in a window opened before the call`, async () => {
      setUp();
      const app = await renderApp({ path: '/overview?year=2026' });
      await until(() => app.text().includes(de('overview.lights.title')));
      expect(button(app.container, de(`overview.${key}`))).toBeTruthy();
      const before = server.calls.length;
      await click(button(app.container, name));
      await until(() => printing.urls.length === 1);
      expect(printing.callsAtOpen).toEqual([before]);
      expect(printing.window.opener).toBeNull();
      expect(server.callsTo('GET', path)).toHaveLength(1);
      expect(await printing.blobs[0]!.text()).toContain('2026');
      expect(printing.window.location.href).toBe(printing.urls[0]);
      await until(() => app.text().includes(de('overview.printed')));
      vi.advanceTimersByTime(300);
      expect(printing.revoked).toEqual(printing.urls);
    });
  }

  it('a blocked pop-up says so and calls nothing; a server error closes the window again', async () => {
    setUp();
    const app = await renderApp({ path: '/overview?year=2026' });
    await until(() => app.text().includes(de('overview.lights.title')));
    printing.blocked = true;
    await click(button(app.container, 'Kassenbericht (Entwurf)'));
    await until(() => app.text().includes(de('overview.popupBlocked')));
    expect(app.container.querySelector('[role="alert"]')?.textContent).toBe(de('overview.popupBlocked'));
    expect(server.callsTo('GET', /report/)).toEqual([]);

    printing.blocked = false;
    server.failNext('GET', /overview\.html$/, 404, 'year_not_found');
    await click(button(app.container, 'Arbeitsstand drucken'));
    await until(() => app.text().includes(de('error.code.year_not_found')));
    expect(printing.window.close).toHaveBeenCalledTimes(1);
    expect(printing.urls).toEqual([]);
    expect(app.text()).not.toContain(de('overview.popupBlocked'));
  });

  it('"CSV herunterladen" saves overview.csv as finanzen-<year>.csv and revokes the URL', async () => {
    setUp();
    const clicked: { download: string; href: string }[] = [];
    const spy = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(function (this: HTMLAnchorElement) {
      clicked.push({ download: this.download, href: this.href });
    });
    const app = await renderApp({ path: '/overview?year=2026' });
    await until(() => app.text().includes(de('overview.lights.title')));
    await click(button(app.container, 'CSV herunterladen'));
    await until(() => app.text().includes(de('overview.csvDone', { name: 'finanzen-2026.csv' })));
    expect(server.callsTo('GET', '/api/years/2026/overview.csv')).toHaveLength(1);
    expect(clicked).toEqual([{ download: 'finanzen-2026.csv', href: printing.urls[0] }]);
    expect(await printing.blobs[0]!.text()).toContain('Summe;2026');
    await until(() => printing.revoked.length === 1);
    expect(printing.revoked).toEqual(printing.urls);
    expect(window.open).not.toHaveBeenCalled();
    expect(document.querySelector('a[download]')).toBeNull();
    spy.mockRestore();
  });

  it('with the audit note the cash report is no longer called a draft, in de and en', async () => {
    setUp({ ...FILLED, audit: { audited_on: '2027-02-10', result: 'CLEAN' } });
    let app = await renderApp({ path: '/overview?year=2026' });
    await until(() => app.text().includes(de('overview.lights.title')));
    expect(queryButton(app.container, de('overview.report'))).toBeUndefined();
    const report = button(app.container, de('overview.reportAudited'));
    expect(document.getElementById(report.getAttribute('aria-describedby')!)?.textContent).toContain(de('overview.reportAuditedHint'));
    expect(app.text()).not.toContain(de('overview.reportHint'));
    await click(report);
    await until(() => printing.urls.length === 1);
    expect(server.callsTo('GET', '/api/years/2026/report')).toHaveLength(1);
    unmountAll();

    app = await renderApp({ path: '/overview?year=2026', language: 'en' });
    await until(() => app.text().includes(en('overview.lights.title')));
    expect(button(app.container, en('overview.reportAudited'))).toBeTruthy();
    expect(app.text()).toContain(en('overview.reportAuditedHint'));
    expect(app.text()).not.toContain(en('overview.report'));
  });

  it('"Soll und Ist als CSV" is there only with an adopted budget and saves soll-ist.csv as finanzen-soll-ist-<year>.csv', async () => {
    setUp();
    let app = await renderApp({ path: '/overview?year=2026' });
    await until(() => app.text().includes(de('overview.lights.title')));
    expect(app.text()).not.toContain(de('overview.budgetCsv'));
    unmountAll();

    const zero = { planned_in_cents: 0, planned_out_cents: 0, planned_surplus_cents: 0, in_cents: 0, out_cents: 0, surplus_cents: 0, diff_in_cents: 0, diff_out_cents: 0, diff_surplus_cents: 0 };
    setUp({
      ...FILLED,
      budget: {
        budget_id: 'b-1',
        version: 1,
        adopted_on: '2026-03-12',
        adopted_body: 'BOARD',
        lines: [],
        areas: (['IDEELL', 'VV', 'ZB', 'WGB'] as const).map((area) => ({ area, ...zero })),
        totals: zero,
      },
    });
    const clicked: { download: string; href: string }[] = [];
    const spy = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(function (this: HTMLAnchorElement) {
      clicked.push({ download: this.download, href: this.href });
    });
    app = await renderApp({ path: '/overview?year=2026' });
    await until(() => app.text().includes(de('overview.budgetCsv')));
    expect(app.text()).toContain(de('overview.budgetCsvHint'));
    await click(button(app.container, de('overview.budgetCsv')));
    await until(() => app.text().includes(de('overview.csvDone', { name: 'finanzen-soll-ist-2026.csv' })));
    expect(server.callsTo('GET', '/api/years/2026/soll-ist.csv')).toHaveLength(1);
    expect(server.callsTo('GET', '/api/years/2026/overview.csv')).toHaveLength(0);
    expect(clicked).toEqual([{ download: 'finanzen-soll-ist-2026.csv', href: printing.urls[0] }]);
    expect(await printing.blobs[0]!.text()).toContain('Haushaltsplan;2026');
    spy.mockRestore();
    unmountAll();

    app = await renderApp({ path: '/overview?year=2026', language: 'en' });
    await until(() => app.text().includes(en('overview.budgetCsv')));
    expect(en('overview.budgetCsv')).not.toBe(de('overview.budgetCsv'));
    expect(app.text()).toContain(en('overview.budgetCsvHint'));
  });

  it('is in the menu between Buchen and Eingangskorb, active on /overview, and locked without finanzen.lesen', async () => {
    setUp();
    server.rights = [RIGHT_READ];
    const app = await renderApp({ path: '/overview?year=2026' });
    await until(() => app.text().includes(de('overview.lights.title')));
    const links = [...app.container.querySelectorAll('vos-nav a')];
    expect(links.map((a) => a.textContent)).toEqual(['Kassenbuch', 'Übersicht', 'Eingangskorb']);
    expect(links[1]!.getAttribute('aria-current')).toBe('page');
    expect(links[1]!.getAttribute('icon')).toBe('chart');
    server.rights = [RIGHT_READ, 'finanzen.buchen', 'finanzen.einrichten'];
    const all = await renderApp({ path: '/overview?year=2026' });
    await until(() => !!all.container.querySelector('vos-nav a'));
    expect([...all.container.querySelectorAll('vos-nav a')].map((a) => a.textContent)).toEqual(['Kassenbuch', 'Buchen', 'Übersicht', 'Eingangskorb', 'Einrichten']);
    server.rights = [];
    const none = await renderApp({ path: '/overview?year=2026' });
    await until(() => none.text().includes('Kein Zugriff'));
    expect(server.callsTo('GET', /overview/)).toHaveLength(2);
  });
});

/** A light with the given fields (made up). */
const light = (l: Partial<Light>): Light => ({ ...quietLights(2026)[0]!, ...l });

describe('lights', () => {
  const cases: { name: string; l: Light; word: string; limit: boolean; share?: string; basis?: string; notes: string[] }[] = [
    { name: 'green', l: light({ basis_cents: 1_000_000 }), word: 'Grün', limit: true, share: '20 %', notes: [] },
    // a negative basis has no share: a rounded "-1 %" would be wrong.
    { name: 'green with a negative basis', l: light({ basis_cents: -30 }), word: 'Grün', limit: true, basis: '-0,30 €', notes: [] },
    { name: 'yellow at 80 %', l: light({ state: 'yellow', basis_cents: 4_000_000 }), word: 'Gelb', limit: true, share: '80 %', notes: [de('overview.light.yellow')] },
    { name: 'red of the WGB', l: light({ state: 'red', basis_cents: 5_000_001 }), word: 'Rot', limit: true, share: '100 %', notes: ['Steuerberatung hinzuziehen'] },
    {
      name: 'red of the sports events',
      l: light({ key: 'sport_events', state: 'red', basis_cents: 7_000_000 }),
      word: 'Rot',
      limit: true,
      share: '140 %',
      notes: ['wird wirtschaftlicher Geschäftsbetrieb, Option nach § 67a Abs. 2 AO prüfen'],
    },
    {
      name: 'red of the timely use',
      l: light({ key: 'timely_use', state: 'red', basis_cents: 9_000_000, limit_cents: 4_500_000 }),
      word: 'Rot',
      limit: true,
      share: '200 %',
      notes: ['Mittel bis Ende des zweiten Folgejahres verwenden'],
    },
    {
      name: 'yellow with a reason',
      l: light({ key: 'small_business_current', state: 'yellow', reason: 'next_year_no_small_business', basis_cents: 3_000_000, limit_cents: 10_000_000 }),
      word: 'Gelb',
      limit: true,
      share: '30 %',
      notes: ['Ab dem Folgejahr kein Kleinunternehmer.'],
    },
    {
      name: 'grey without limits',
      l: light({ state: 'grey', reason: 'no_limits', limit_cents: null, limits_year: null }),
      word: 'Grau',
      limit: false,
      notes: ['Für 2026 sind keine Grenzwerte hinterlegt.'],
    },
    {
      name: 'grey without the year before',
      l: light({ key: 'small_business_prior', state: 'grey', reason: 'prior_year_missing', limit_cents: null, limits_year: null }),
      word: 'Grau',
      limit: false,
      notes: ['Vorjahr fehlt in der Kasse.'],
    },
    // off keeps a limit in the data of a test: the page leaves it out all the same.
    { name: 'off', l: light({ key: 'sport_events', state: 'off', limit_cents: 5_000_000 }), word: 'greift nicht', limit: false, notes: [] },
    {
      name: 'a basis near MAX_SAFE_INTEGER',
      l: light({ state: 'red', basis_cents: Number.MAX_SAFE_INTEGER - 1 }),
      word: 'Rot',
      limit: true,
      share: `${new Intl.NumberFormat('de').format(180143985094)} %`,
      notes: ['Steuerberatung hinzuziehen'],
    },
  ];

  for (const c of cases) {
    it(`${c.name}: the word, limit and share as printed, its notes`, async () => {
      setUp({ ...FILLED, lights: [c.l] });
      const app = await renderApp({ path: '/overview?year=2026' });
      await until(() => app.text().includes(de('overview.lights.title')));
      const card = lightCard(app.container, de(`overview.light.name.${c.l.key}`));
      const text = plain(card.textContent ?? '');
      expect(text).toContain(c.word);
      expect(card.className).toMatch(c.l.state === 'red' ? /border-s-error/ : c.l.state === 'yellow' ? /border-s-warning/ : c.l.state === 'green' ? /border-s-primary/ : /border-s-outline/);
      expect(text).toContain(de(`overview.lights.basisOf.${c.l.key}`));
      if (c.basis) expect(text).toContain(`${de(`overview.lights.basisOf.${c.l.key}`)}${plain(c.basis)}`);
      expect(text).toContain(c.l.law);
      expect(text.includes(de('overview.lights.limit'))).toBe(c.limit);
      if (c.share) expect(text).toContain(`${de('overview.lights.share')}${plain(c.share)}`);
      else expect(text).not.toContain(de('overview.lights.share'));
      expect(text.includes(de('overview.lights.limitsYear'))).toBe(c.l.limits_year !== null);
      expect(lightNotes(c.l, 2026, de)).toEqual(c.notes);
      for (const n of c.notes) expect(text).toContain(n);
    });
  }
});
