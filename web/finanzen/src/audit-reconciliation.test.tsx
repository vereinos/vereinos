import { beforeEach, describe, expect, it } from 'vitest';
import helpDe from '../../../docs/hilfe/de/finanzen-abstimmung.md?raw';
import de from './locales/de.json';
import { createI18n } from './i18n';
import { shownGroups } from './pages/audit-reconciliation';
import { FakeServer } from './test/fake-server';
import { button, click, plain, queryButton, renderApp, until, type Rendered } from './test/helpers';
import {
  type AuditReconciliation,
  RECONCILE_CASH_GROUPS,
  RECONCILE_SOURCE_GROUPS,
  RECONCILE_STATES,
  RECONCILE_VERDICTS,
  type ReconcileGroups,
  type ReconcileSource,
  type ReconcileVerdict,
  RIGHT_AUDIT,
  RIGHT_READ,
} from './types';

const t = createI18n('de').t;
const ALL_CLEAR = 'Kasse und Quellen passen zusammen';

let server: FakeServer;
beforeEach(() => {
  server = new FakeServer();
  server.rights = [RIGHT_READ, RIGHT_AUDIT];
  server.today = '2027-02-10';
  server.closeYear(2025);
});

function groups(extra: Partial<Record<keyof ReconcileGroups, number>> = {}): ReconcileGroups {
  const g = {} as Record<string, unknown>;
  for (const k of RECONCILE_CASH_GROUPS) g[k] = { count: extra[k] ?? 0, in_cents: (extra[k] ?? 0) * 1000, out_cents: 0 };
  for (const k of RECONCILE_SOURCE_GROUPS) g[k] = { count: extra[k] ?? 0 };
  return g as ReconcileGroups;
}

function src(extra: Partial<ReconcileSource> = {}): ReconcileSource {
  return {
    module: 'spenden',
    name: { de: 'Spenden', en: 'Donations' },
    kinds: [{ kind: 'donations.free', name: { de: 'Geldspenden', en: 'Donations' }, personal: true }],
    cutoff_on: '2025-01-01',
    state: 'complete',
    groups: groups({ booked: 3 }),
    gone_items: { items: [], count: 0, truncated: false },
    missing_items: { items: [], count: 0, truncated: false },
    ...extra,
  };
}

function answer(verdict: ReconcileVerdict, sources: ReconcileSource[]): AuditReconciliation {
  return { year: 2025, checked_at: '2027-02-10T09:30:00Z', verdict, sources };
}

const section = (app: Rendered) => app.container.querySelector<HTMLElement>('#abstimmung')!;
const card = (app: Rendered, module: string) => app.container.querySelector<HTMLElement>(`[data-reconcile-source="${module}"]`)!;
const group = (root: HTMLElement, key: string) => root.querySelector<HTMLElement>(`[data-group="${key}"]`);

async function open(): Promise<Rendered> {
  const app = await renderApp({ path: '/audit?year=2025' });
  await until(() => !!app.container.querySelector('#abstimmung') && !!app.container.querySelector('[data-reconcile-verdict], [role="alert"], [data-reconcile-need-read]'));
  return app;
}

describe('texts', () => {
  it('names every verdict, state and group in German and English, and only ok says all clear', () => {
    for (const lng of ['de', 'en'] as const) {
      const i18n = createI18n(lng, { fallbackLng: false });
      const keys = [
        ...RECONCILE_VERDICTS.map((v) => `reconciliation.verdict.${v}`),
        ...RECONCILE_STATES.map((s) => `reconciliation.state.${s}`),
        ...RECONCILE_STATES.filter((s) => s !== 'complete').map((s) => `reconciliation.todo.${s}`),
        ...[...RECONCILE_CASH_GROUPS, ...RECONCILE_SOURCE_GROUPS].map((g) => `reconciliation.group.${g}`),
      ];
      for (const key of keys) expect(i18n.exists(key), `${lng} ${key}`).toBe(true);
    }
    const all = JSON.stringify(de.reconciliation);
    expect(all.split('passen zusammen').length - 1).toBe(1);
    expect(de.reconciliation.verdict.ok).toContain(ALL_CLEAR);
  });

  it('speaks without "Kern", "Fassung", "Cursor", "Vertrag", "Versuch", "Epoch" and "Feed", also in the help', () => {
    for (const text of [JSON.stringify(de.reconciliation), helpDe]) expect(text).not.toMatch(/Kern|Fassung|Cursor|Vertrag|Versuch|Epoch|Feed/);
  });

  it('every state that is not complete says what to do', () => {
    for (const s of RECONCILE_STATES.filter((x) => x !== 'complete')) expect(t(`reconciliation.todo.${s}`)).toMatch(/abgleichen|Administration/);
    expect(t('reconciliation.todo.unavailable')).toMatch(/Später erneut abgleichen.*Administration/);
  });

  it('shows the groups with entries and the two deviations always', () => {
    expect(shownGroups(groups())).toEqual(['gone', 'missing_in_cash']);
    expect(shownGroups(groups({ booked: 1, open: 2, not_fetched: 1 }))).toEqual(['booked', 'open', 'gone', 'not_fetched', 'missing_in_cash']);
  });
});

describe('the section on the audit page', () => {
  it('says the sentence of every verdict; "passen zusammen" only for ok', async () => {
    const cases: [ReconcileVerdict, ReconcileSource[]][] = [
      ['no_sources', []],
      ['deviations', [src({ groups: groups({ booked: 1, missing_in_cash: 1 }), missing_items: { items: [{ id: '7e57c0de-0000-4000-8000-000000000999', rev: 1 }], count: 1, truncated: false } })]],
      ['incomplete', [src({ state: 'unavailable', groups: null })]],
      ['pending', [src({ groups: groups({ booked: 1, open: 1 }) })]],
      ['ok', [src()]],
    ];
    for (const [verdict, sources] of cases) {
      server.reconciliation[2025] = answer(verdict, sources);
      const app = await open();
      const text = plain(section(app).textContent ?? '');
      expect(text, verdict).toContain(t(`reconciliation.verdict.${verdict}`));
      expect(text.includes(ALL_CLEAR), verdict).toBe(verdict === 'ok');
      app.container.remove();
    }
  });

  it('shows per source its name, state in words, groups with count and amount, and the cutoff', async () => {
    server.reconciliation[2025] = answer('deviations', [
      src({
        groups: groups({ booked: 3, open: 1, gone: 1, not_fetched: 2, missing_in_cash: 1 }),
        gone_items: { items: [{ n: 41, date: '2025-03-02', kind: 'donations.free', direction: 'OUT', amount_cents: 1234, state: 'BOOKED' }], count: 1, truncated: false },
        missing_items: { items: [{ id: '7e57c0de-0000-4000-8000-000000000999', rev: 2 }], count: 1, truncated: false },
      }),
      src({ module: 'beitraege', name: { de: 'Beiträge', en: 'Fees' }, state: 'unavailable', groups: null }),
    ]);
    const app = await open();
    const spenden = card(app, 'spenden');
    expect(spenden.querySelector('h3')!.textContent).toBe('Spenden');
    expect(spenden.textContent).toContain(t('reconciliation.state.complete'));
    expect(spenden.textContent).toContain('Stichtag: 01.01.2025');
    expect(plain(group(spenden, 'booked')!.textContent ?? '')).toBe(`${t('reconciliation.group.booked')}3 · +30,00 €`);
    expect(plain(group(spenden, 'missing_in_cash')!.textContent ?? '')).toBe(`${t('reconciliation.group.missing_in_cash')}1`);
    expect(plain(group(spenden, 'not_fetched')!.textContent ?? '')).toBe(`${t('reconciliation.group.not_fetched')}2`);
    expect(group(spenden, 'matched')).toBeNull();
    const gone = spenden.querySelector<HTMLAnchorElement>('[data-reconcile-hint="gone"] a')!;
    expect(gone.getAttribute('href')).toBe('/inbox/41');
    expect(plain(gone.textContent ?? '')).toBe('02.03.2025 · Geldspenden · −12,34 € · Gebucht');
    expect(spenden.querySelector('[data-reconcile-hint="missing_in_cash"]')!.textContent).toContain('ID 7e57c0de-0000-4000-8000-000000000999, Stand 2');
    expect(spenden.querySelector('[data-reconcile-hint="not_fetched"] a')!.getAttribute('href')).toBe('/inbox#quelle-spenden');
    expect(spenden.querySelector('[data-reconcile-hint="open"] a')!.getAttribute('href')).toBe('/inbox?source=spenden&year=2025');
    const fees = card(app, 'beitraege');
    expect(fees.textContent).toContain(t('reconciliation.state.unavailable'));
    expect(fees.textContent).toContain(t('reconciliation.todo.unavailable'));
    expect(fees.querySelector('[data-group]')).toBeNull();
    // The help as a word, never only a symbol.
    const help = [...section(app).querySelectorAll('a')].find((a) => a.getAttribute('href')?.endsWith('/hilfe/finanzen-abstimmung#abstimmung'));
    expect(help?.textContent).toBe(t('reconciliation.help'));
    expect(section(app).textContent).toContain('Stand: ');
  });

  it('shows the loading state while the sources are asked, and the audit page before that', async () => {
    let release = () => {};
    server.reconciliationHold = new Promise((r) => (release = r));
    server.reconciliation[2025] = answer('ok', [src()]);
    const app = await renderApp({ path: '/audit?year=2025' });
    await until(() => app.text().includes(t('reconciliation.loading')));
    expect(app.text()).toContain(t('audit.facts.title', { year: 2025 }));
    expect(section(app).querySelector('[role="status"]')!.textContent).toContain('20 Sekunden');
    release();
    server.reconciliationHold = null;
    await until(() => app.text().includes(ALL_CLEAR));
  });

  it('a failure and 429 say so with "Erneut abgleichen", which asks again', async () => {
    for (const [status, code, key] of [
      [500, 'internal', 'reconciliation.failed'],
      [429, 'reconciliation_busy', 'reconciliation.busy'],
    ] as const) {
      server.failNext('GET', /\/audit\/reconciliation$/, status, code);
      server.reconciliation[2025] = answer('pending', [src({ groups: groups({ open: 1 }) })]);
      const app = await open();
      expect(section(app).querySelector('[role="alert"]')!.textContent).toBe(t(key));
      expect(app.text()).not.toContain(t('reconciliation.verdict.pending'));
      const calls = server.callsTo('GET', '/api/years/2025/audit/reconciliation').length;
      await click(button(section(app), t('reconciliation.again')));
      await until(() => app.text().includes(t('reconciliation.verdict.pending')));
      expect(server.callsTo('GET', '/api/years/2025/audit/reconciliation').length).toBe(calls + 1);
      app.container.remove();
    }
  });

  it('403 says that the right to read is needed as well', async () => {
    server.failNext('GET', /\/audit\/reconciliation$/, 403, 'forbidden');
    const app = await open();
    expect(section(app).textContent).toContain('Für die Abstimmung braucht es zusätzlich das Recht Lesen');
    expect(queryButton(section(app), t('reconciliation.again'))).toBeUndefined();
  });

  it('asks only with both rights: without finanzen.lesen there is no call', async () => {
    server.rights = [RIGHT_AUDIT];
    const app = await renderApp({ path: '/audit?year=2025' });
    await until(() => !!app.container.querySelector('h1'));
    expect(server.callsTo('GET', /\/audit\/reconciliation$/)).toEqual([]);
  });
});
