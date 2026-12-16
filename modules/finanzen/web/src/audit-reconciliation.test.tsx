import { beforeEach, describe, expect, it } from 'vitest';
import helpDe from '../../../../docs/hilfe/de/finanzen-abstimmung.md?raw';
import de from './locales/de.json';
import { createI18n } from './i18n';
import en from './locales/en.json';
import helpRecordDe from '../../../../docs/hilfe/de/finanzen-abstimmung-festhalten.md?raw';
import { inboxListHref, RECORD_ERRORS, recordedState, shownGroups, sourceFinding, type SourceFinding } from './pages/audit-reconciliation';
import { FakeServer } from './test/fake-server';
import { button, click, field, openDialog, plain, queryButton, renderApp, type, until, type Rendered } from './test/helpers';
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
const tEn = createI18n('en').t;
const ALL_CLEAR = 'Kasse und Quellen passen zusammen';
/** The sentence of the decision of F8-iv-b, word for word. */
const KEPT =
  'Kommt ihr innerhalb einer Minute auf diese Seite zurück, seht ihr dieses Ergebnis wieder; danach gleicht die Seite neu ab. Festhalten lässt es sich bis 15 Minuten nach der Abstimmung. In Prüfentwurf und Prüfbericht kommt es nur, wenn ihr es mit „Ergebnis festhalten“ festhaltet, bevor ihr den Prüfentwurf anlegt.';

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
    disconnected_at: null,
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
  await until(() => !!app.container.querySelector('#abstimmung') && !!app.container.querySelector('[data-reconcile-verdict], [data-reconcile-error], [data-reconcile-need-read]'));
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
    // No source is no all clear: what is not connected stays unchecked.
    expect(de.reconciliation.verdict.no_sources).toContain('nicht geprüft');
    // One word for the thing: "Abstimmung"; "abgleichen" only as a verb.
    expect(JSON.stringify(de.reconciliation)).not.toMatch(/Abgleich\b|Abgleichs/);
  });

  it('speaks without "Kern", "Fassung", "Cursor", "Vertrag", "Versuch", "Epoch" and "Feed", also in the help', () => {
    for (const text of [JSON.stringify(de.reconciliation), helpDe, helpRecordDe]) expect(text).not.toMatch(/Kern|Fassung|Cursor|Vertrag|Versuch|Epoch|Feed/);
  });

  it('says on the page and in the help exactly what is kept and what goes into the report (F8-iv-b)', () => {
    expect(de.reconciliation.kept).toBe(KEPT);
    // A minute on the page, 15 minutes to record: both said, in page and help.
    expect(helpDe).toContain('Kommt ihr innerhalb einer Minute zurück');
    expect(helpDe).toContain('Festhalten lässt sich ein Ergebnis bis 15 Minuten nach der Abstimmung.');
    expect(helpRecordDe).toContain('Kommt ihr innerhalb einer Minute auf die Seite zurück');
    expect(helpRecordDe).toContain('nur bis 15 Minuten nach der Abstimmung');
    expect(helpDe).toContain('/hilfe/finanzen-abstimmung-festhalten');
    expect(helpDe).not.toMatch(/wird nicht gespeichert|Notiert das Ergebnis/);
    expect(JSON.stringify(de)).not.toMatch(/Abstimmung wird nicht gespeichert/);
  });

  it('names every text of recording in German and English, the 409 as the spec says it', () => {
    const keysOf = (o: object, prefix = ''): string[] =>
      Object.entries(o).flatMap(([k, v]) => (typeof v === 'object' && v !== null ? keysOf(v, `${prefix}${k}.`) : [`${prefix}${k}`]));
    expect(keysOf(en.reconciliation.record).sort()).toEqual(keysOf(de.reconciliation.record).sort());
    for (const code of RECORD_ERRORS) expect(t(`reconciliation.record.error.${code}`)).not.toBe(`reconciliation.record.error.${code}`);
    for (const v of RECONCILE_VERDICTS) expect(t(`reconciliation.record.verdict.${v}`)).not.toBe(`reconciliation.record.verdict.${v}`);
    expect(t('reconciliation.record.error.reconciliation_expired')).toBe('Dieses Ergebnis ist zu alt zum Festhalten. Gleicht erneut ab und haltet dann fest.');
    // Every refusal says what to do next.
    for (const code of RECORD_ERRORS) expect(t(`reconciliation.record.error.${code}`)).toMatch(/Gleicht|verwirft|neu geladen|Person|Fragt/);
    expect(t('reconciliation.record.button')).toBe('Ergebnis festhalten');
    expect(t('reconciliation.record.confirm')).toBe('Festhalten');
    expect(t('reconciliation.record.replaceButton')).toBe('Festgehaltenen Stand ersetzen');
    // "Ergebnis" is what the page shows, "Stand" only the recorded one.
    for (const key of ['button', 'what', 'title', 'text', 'current', 'error.reconciliation_expired']) expect(t(`reconciliation.record.${key}`)).not.toMatch(/Stand/);
    expect(t('reconciliation.checkedAt')).not.toMatch(/Stand/);
    // Who can do what a lock asks for.
    expect(t('reconciliation.record.locked.open')).toContain('„Abschließen“');
    expect(t('reconciliation.record.locked.draft')).toContain('„Kasse prüfen“');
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

describe('the sign of a source', () => {
  // The check only where nothing stands out, as the verdict: never beside
  // something open, not fetched, gone or missing.
  const cases: [string, ReconcileSource['state'], Partial<Record<keyof ReconcileGroups, number>> | null, SourceFinding][] = [
    ['all booked', 'complete', { booked: 3 }, 'clean'],
    ['nothing in the year', 'complete', {}, 'clean'],
    ['ignored and matched', 'complete', { matched: 1, ignored: 2, ignored_cutoff: 1, superseded: 1 }, 'clean'],
    ['open', 'complete', { booked: 1, open: 12 }, 'pending'],
    ['not fetched', 'complete', { not_fetched: 1 }, 'pending'],
    ['gone', 'complete', { booked: 1, gone: 1 }, 'deviation'],
    ['missing', 'complete', { booked: 1, missing_in_cash: 1 }, 'deviation'],
    ['missing and open', 'complete', { open: 3, missing_in_cash: 1 }, 'deviation'],
    ['gone and not fetched', 'complete', { gone: 1, not_fetched: 2 }, 'deviation'],
    ['complete without groups', 'complete', null, 'incomplete'],
    ['unavailable', 'unavailable', null, 'incomplete'],
    ['timeout', 'timeout', null, 'incomplete'],
  ];
  const icon: Record<SourceFinding, string> = { clean: 'check', deviation: 'alert', pending: 'clock', incomplete: 'warn' };

  it.each(cases)('%s', async (_, state, g, want) => {
    const s = src({ state, groups: g === null ? null : groups(g) });
    expect(sourceFinding(s)).toBe(want);
    server.reconciliation[2025] = answer(want === 'clean' ? 'ok' : want === 'deviation' ? 'deviations' : want === 'pending' ? 'pending' : 'incomplete', [s]);
    const app = await open();
    const c = card(app, 'spenden');
    const icons = [...c.querySelectorAll('svg[data-icon]')].map((x) => x.getAttribute('data-icon'));
    expect(icons).toEqual([icon[want]]);
    expect(c.textContent!.includes(t('reconciliation.finding.clean'))).toBe(want === 'clean');
    expect(c.querySelector('[data-reconcile-state]')!.textContent).toBe(t(`reconciliation.state.${state}`));
    // The sign of the card never says more than the verdict.
    expect(section(app).querySelector('[data-reconcile-verdict]')!.getAttribute('data-reconcile-verdict') === 'ok').toBe(want === 'clean');
    app.container.remove();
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

  it('a disconnected source says since when, why the verdict is incomplete and what helps (F8-ii-d)', async () => {
    server.reconciliation[2025] = answer('incomplete', [src(), src({ module: 'beitraege', name: { de: 'Beiträge', en: 'Fees' }, state: 'disconnected', disconnected_at: '2026-11-25T10:00:00Z', groups: null })]);
    const app = await open();
    const text = plain(section(app).textContent ?? '');
    // Only a disconnected source: its own sentence, not "did not answer".
    expect(section(app).querySelector('[data-reconcile-verdict]')!.textContent).toBe(t('reconciliation.onlyDisconnected'));
    expect(text).not.toContain(t('reconciliation.verdict.incomplete'));
    expect(text).not.toContain(t('reconciliation.disconnected'));
    expect(text.includes(ALL_CLEAR)).toBe(false);
    const beitraege = card(app, 'beitraege');
    expect(beitraege.querySelector('[data-reconcile-state]')!.textContent).toBe('getrennt seit 25.11.2026');
    expect(beitraege.querySelector('[data-reconcile-todo]')!.textContent).toContain(t('reconciliation.todo.disconnected'));
    expect(beitraege.querySelector('[data-group]')).toBeNull();
    // Disconnected and not answered: both said.
    app.container.remove();
    const failed = src({ module: 'imkerei', name: { de: 'Imkerei', en: 'Beekeeping' }, state: 'unavailable', groups: null });
    const disc = src({ module: 'beitraege', name: { de: 'Beiträge', en: 'Fees' }, state: 'disconnected', disconnected_at: '2026-11-25T10:00:00Z', groups: null });
    server.reconciliation[2025] = answer('incomplete', [src(), disc, failed]);
    const mixed = await open();
    expect(section(mixed).querySelector('[data-reconcile-verdict]')!.textContent).toBe(`${t('reconciliation.verdict.incomplete')} ${t('reconciliation.disconnected')}`);
    mixed.container.remove();
    // Beside a deviation: the deviation, and why the disconnected one is not asked.
    server.reconciliation[2025] = answer('deviations', [src({ groups: groups({ gone: 1 }) }), disc]);
    const deviating = await open();
    expect(section(deviating).querySelector('[data-reconcile-verdict]')!.textContent).toBe(`${t('reconciliation.verdict.deviations')} ${t('reconciliation.disconnected')}`);
    deviating.container.remove();
    // Without a disconnected source the verdict says nothing of it.
    server.reconciliation[2025] = answer('incomplete', [src({ state: 'unavailable', groups: null })]);
    const other = await open();
    expect(plain(section(other).textContent ?? '')).not.toContain(t('reconciliation.disconnected'));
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
    expect(spenden.querySelector('[data-reconcile-state]')!.textContent).toBe(t('reconciliation.state.complete'));
    expect(spenden.querySelector('[data-reconcile-finding]')!.getAttribute('data-reconcile-finding')).toBe('deviation');
    expect(spenden.textContent).toContain('Stichtag: 01.01.2025 – ab diesem Tag verfolgt die Kasse die Quelle.');
    const row = (k: string) => plain(`${group(spenden, k)!.querySelector('dt')!.textContent}|${group(spenden, k)!.querySelector('[data-count]')!.textContent}`);
    expect(row('booked')).toBe(`${t('reconciliation.group.booked')}|3 · +30,00 €`);
    expect(row('missing_in_cash')).toBe(`${t('reconciliation.group.missing_in_cash')}|1`);
    expect(row('not_fetched')).toBe(`${t('reconciliation.group.not_fetched')}|2`);
    expect(group(spenden, 'matched')).toBeNull();
    // Each group with entries says what it means.
    for (const k of ['booked', 'open', 'gone', 'not_fetched', 'missing_in_cash']) {
      expect(group(spenden, k)!.querySelector('[data-explain]')!.textContent, k).toBe(t(`reconciliation.explain.${k}`));
    }
    const gone = spenden.querySelector<HTMLAnchorElement>('[data-reconcile-hint="gone"] a')!;
    expect(gone.getAttribute('href')).toBe('/inbox/41');
    expect(plain(gone.textContent ?? '')).toBe('02.03.2025 · Geldspenden · −12,34 € · Gebucht');
    expect(spenden.querySelector('[data-reconcile-hint="missing_in_cash"]')!.textContent).toContain('Kennung des Eintrags: 7e57c0de-0000-4000-8000-000000000999 (Version 2)');
    expect(group(spenden, 'not_fetched')!.querySelector('a')!.getAttribute('href')).toBe('/inbox#quelle-spenden');
    expect(group(spenden, 'open')!.querySelector('a')!.getAttribute('href')).toBe('/inbox?source=spenden&year=2025');
    expect(group(spenden, 'booked')!.querySelector('a')!.getAttribute('href')).toBe('/inbox?source=spenden&year=2025&state=BOOKED');
    // The hint of open no longer repeats the row.
    expect(spenden.querySelector('[data-reconcile-hint="open"]')).toBeNull();
    const fees = card(app, 'beitraege');
    expect(fees.querySelector('[data-reconcile-state]')!.textContent).toBe(t('reconciliation.state.unavailable'));
    expect(fees.querySelector('[data-reconcile-finding]')).toBeNull();
    expect(fees.querySelector('.text-error')).toBeNull();
    expect(fees.textContent).toContain(t('reconciliation.todo.unavailable'));
    expect(fees.querySelector('[data-reconcile-todo]')!.textContent).toBe(`Die Einträge dieser Quelle sind nicht geprüft. ${t('reconciliation.todo.unavailable')}`);
    expect(fees.querySelector('[data-group]')).toBeNull();
    // The help as a word, never only a symbol.
    const help = [...section(app).querySelectorAll('a')].find((a) => a.getAttribute('href')?.endsWith('/hilfe/finanzen-abstimmung#abstimmung'));
    expect(help?.textContent).toBe(t('reconciliation.help'));
    // Kept briefly, in the report only when recorded: on the page, with the time.
    const note = section(app).querySelector('[data-reconcile-note]')!;
    expect(note.textContent).toContain('Ergebnis der Abstimmung von ');
    expect(note.textContent).toContain(KEPT);
    // Deviation and a source without answer: the verdict says both.
    expect(section(app).querySelector('[data-reconcile-verdict]')!.textContent).toBe(`${t('reconciliation.verdict.deviations')} ${t('reconciliation.alsoIncomplete')}`);
  });

  it('links every group with a list in the ledger inbox to it, matched to the matched ones', async () => {
    server.reconciliation[2025] = answer('pending', [src({ groups: groups({ matched: 2, ignored_cutoff: 1, ignored: 1, superseded: 1, open: 1 }) })]);
    const app = await open();
    const spenden = card(app, 'spenden');
    const href = (k: string) => group(spenden, k)!.querySelector('a')?.getAttribute('href');
    expect(href('matched')).toBe('/inbox?source=spenden&year=2025&state=MATCHED');
    expect(href('ignored_cutoff')).toBe('/inbox?source=spenden&year=2025&state=IGNORED');
    expect(href('ignored')).toBe('/inbox?source=spenden&year=2025&state=IGNORED');
    // Both lead to all ignored ones; the texts say so and differ.
    const text = (k: string) => group(spenden, k)!.querySelector('a')!.textContent;
    expect(text('ignored_cutoff')).not.toBe(text('ignored'));
    for (const k of ['ignored_cutoff', 'ignored']) expect(group(spenden, k)!.querySelector('[data-explain]')!.textContent).toContain('Die Liste zeigt alle ignorierten Vorschläge, mit Grund.');
    expect(href('superseded')).toBe('/inbox?source=spenden&year=2025&state=SUPERSEDED');
    expect(href('open')).toBe('/inbox?source=spenden&year=2025');
    expect(group(spenden, 'matched')!.textContent).toContain('Seht euch Stichproben an');
    expect(t('reconciliation.explain.matched')).not.toMatch(/in Ordnung/);
    expect(inboxListHref('a-b', 2025, null)).toBe('/inbox?source=a-b&year=2025');
  });

  it('the status is there all along: it says the loading and then the result, the result is busy meanwhile', async () => {
    let release = () => {};
    server.reconciliationHold = new Promise((r) => (release = r));
    server.reconciliation[2025] = answer('ok', [src()]);
    const app = await renderApp({ path: '/audit?year=2025' });
    await until(() => app.text().includes(t('reconciliation.loading')));
    const status = section(app).querySelector<HTMLElement>('[data-reconcile-status]')!;
    expect(status.getAttribute('role')).toBe('status');
    expect(status.getAttribute('aria-live')).toBe('polite');
    expect(section(app).querySelector('[data-reconcile-result]')!.getAttribute('aria-busy')).toBe('true');
    release();
    server.reconciliationHold = null;
    await until(() => app.text().includes(ALL_CLEAR));
    expect(section(app).querySelector('[data-reconcile-status]')).toBe(status);
    expect(status.textContent).toBe(t('reconciliation.verdict.ok'));
    expect(section(app).querySelector('[data-reconcile-result]')!.getAttribute('aria-busy')).toBe('false');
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

  it('a failure says so with "Erneut abgleichen", which asks again', async () => {
    server.failNext('GET', /\/audit\/reconciliation$/, 500, 'internal');
    server.reconciliation[2025] = answer('pending', [src({ groups: groups({ open: 1 }) })]);
    const app = await open();
    expect(section(app).querySelector('[role="alert"]')!.textContent).toBe(t('reconciliation.failed'));
    expect(app.text()).not.toContain(t('reconciliation.verdict.pending'));
    const calls = server.callsTo('GET', '/api/years/2025/audit/reconciliation').length;
    await click(button(section(app), t('reconciliation.again')));
    await until(() => app.text().includes(t('reconciliation.verdict.pending')));
    expect(server.callsTo('GET', '/api/years/2025/audit/reconciliation').length).toBe(calls + 1);
  });

  const RECONCILE = '/api/years/2025/audit/reconciliation';
  const busy = () => server.failNext('GET', /\/audit\/reconciliation$/, 429, 'reconciliation_busy', {}, { 'Retry-After': '1' });

  it('a 429 with Retry-After waits it out once on its own, as loading, without an error', async () => {
    busy();
    server.reconciliation[2025] = answer('ok', [src()]);
    const app = await renderApp({ path: '/audit?year=2025' });
    await until(() => app.text().includes(t('reconciliation.waiting')));
    const status = section(app).querySelector('[data-reconcile-status]')!;
    expect(status.textContent).toBe(t('reconciliation.waiting'));
    expect(section(app).querySelector('[data-reconcile-error], [role="alert"]')).toBeNull();
    expect(section(app).querySelector('[data-reconcile-result]')!.getAttribute('aria-busy')).toBe('true');
    await until(() => app.text().includes(ALL_CLEAR));
    expect(server.callsTo('GET', RECONCILE)).toHaveLength(2);
    expect(app.text()).not.toContain(t('reconciliation.busy'));
  });

  it('a second 429 says the rest neutrally as a status, and "Erneut abgleichen" asks again', async () => {
    busy();
    busy();
    server.reconciliation[2025] = answer('pending', [src({ groups: groups({ open: 1 }) })]);
    const app = await renderApp({ path: '/audit?year=2025' });
    await until(() => !!section(app).querySelector('[data-reconcile-error]'), { timeout: 8000 });
    const note = section(app).querySelector<HTMLElement>('[data-reconcile-error]')!;
    expect(note.getAttribute('data-reconcile-error')).toBe('busy');
    expect(note.getAttribute('role')).toBe('status');
    expect(note.textContent).toBe('Es läuft gerade eine Abstimmung. In ein paar Sekunden könnt ihr erneut abgleichen.');
    expect(note.querySelector('.text-error')).toBeNull();
    expect(section(app).querySelector('[role="alert"]')).toBeNull();
    expect(server.callsTo('GET', RECONCILE)).toHaveLength(2);
    await click(button(section(app), t('reconciliation.again')));
    await until(() => app.text().includes(t('reconciliation.verdict.pending')));
    expect(server.callsTo('GET', RECONCILE)).toHaveLength(3);
  });

  it('a 429 without Retry-After is not waited for', async () => {
    server.failNext('GET', /\/audit\/reconciliation$/, 429, 'reconciliation_busy');
    const app = await open();
    expect(section(app).querySelector('[data-reconcile-error]')!.getAttribute('data-reconcile-error')).toBe('busy');
    expect(server.callsTo('GET', RECONCILE)).toHaveLength(1);
  });

  it('keeps the result of a year: another year and back shows it with its time and asks nobody; "Erneut abgleichen" asks', async () => {
    server.reconciliation[2025] = answer('ok', [src()]);
    const app = await open();
    expect(app.text()).toContain(ALL_CLEAR);
    await type(field<HTMLSelectElement>(app.container, t('audit.year')), '2026');
    await until(() => server.callsTo('GET', '/api/years/2026/audit/reconciliation').length === 1 && !!section(app).querySelector('[data-reconcile-verdict]'));
    await type(field<HTMLSelectElement>(app.container, t('audit.year')), '2025');
    await until(() => app.text().includes(ALL_CLEAR));
    expect(server.callsTo('GET', RECONCILE)).toHaveLength(1);
    expect(section(app).querySelector('[data-reconcile-note]')!.textContent).toContain('Ergebnis der Abstimmung von ');
    await click(button(section(app), t('reconciliation.again')));
    await until(() => server.callsTo('GET', RECONCILE).length === 2 && app.text().includes(ALL_CLEAR));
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

const RECORD = '/api/years/2025/audit/reconciliation/record';
const record = (app: Rendered) => app.container.querySelector<HTMLElement>('[data-reconcile-record]')!;

describe('recording the state (F8-iv-b)', () => {
  it('records the result after a question: the page sends only its time, then shows what is recorded and until when it can be replaced', async () => {
    server.reconciliation[2025] = answer('ok', [src()]);
    const app = await open();
    await until(() => !!record(app).querySelector('[data-recorded]'));
    expect(record(app).querySelector('[data-recorded]')!.textContent).toBe(t('reconciliation.record.none'));
    await click(button(record(app), t('reconciliation.record.button')));
    const ask = openDialog();
    expect(ask.textContent).toContain(t('reconciliation.record.title', { year: 2025 }));
    expect(ask.textContent).toContain(t('reconciliation.record.until'));
    expect(ask.textContent).toContain(t('reconciliation.record.first'));
    await click(button(ask, t('reconciliation.record.confirm')));
    await until(() => record(app).querySelector('[data-recorded-current]') !== null);
    expect(server.callsTo('POST', RECORD).map((c) => c.body)).toEqual([{ checked_at: '2027-02-10T09:30:00Z' }]);
    // The result on the page is the recorded one: one sentence, no box, no button, no second "festgehalten".
    const current = record(app).querySelector('[data-recorded-current]')!;
    expect(current.textContent).toBe(t('reconciliation.record.current', { time: '10.02.2027, 10:30' }));
    expect(record(app).querySelector('[data-recorded]')).toBeNull();
    expect(record(app).querySelector('[data-record-what]')).toBeNull();
    expect(queryButton(record(app), t('reconciliation.record.button'))).toBeUndefined();
    expect(record(app).textContent!.split('festgehalten').length - 1).toBe(1);
    expect(current.contains(document.activeElement)).toBe(true);
    const help = [...record(app).querySelectorAll('a')].find((a) => a.getAttribute('href')?.endsWith('/hilfe/finanzen-abstimmung-festhalten#festhalten'));
    expect(help?.textContent).toBe(t('reconciliation.record.help'));
    // A newer result: the report keeps the recorded one until it is replaced.
    server.reconciliation[2025] = { ...answer('deviations', [src({ groups: groups({ missing_in_cash: 1 }) })]), checked_at: '2027-02-10T09:45:00Z' };
    await click(button(section(app), t('reconciliation.again')));
    await until(() => record(app).querySelector('[data-record-what="replace"]') !== null);
    expect(record(app).querySelector('[data-recorded-current]')).toBeNull();
    const shown = record(app).querySelector('[data-recorded="open"]')!.textContent!;
    expect(shown).toContain(`Ergebnis von 10.02.2027, 10:30 – ${t('reconciliation.record.verdict.ok')}`);
    expect(shown).toContain('Festgehalten am 10.02.2027, 11:00.');
    expect(shown).not.toContain(t('reconciliation.record.state.open'));
    expect(record(app).querySelector('[data-record-what]')!.textContent).toBe(
      t('reconciliation.record.newer', { recorded: '10.02.2027, 10:30', time: '10.02.2027, 10:45' }),
    );
    expect(queryButton(record(app), t('reconciliation.record.button'))).toBeUndefined();
    const replace = button(record(app), t('reconciliation.record.replaceButton'));
    // The button is not red.
    expect(replace.className).not.toMatch(/destructive|error/);
    await click(replace);
    const again = openDialog();
    expect(again.textContent).toContain(t('reconciliation.record.replaceTitle', { year: 2025 }));
    expect(again.textContent).toContain(t('reconciliation.record.replace', { recorded: '10.02.2027, 10:30' }));
    await click(button(again, t('reconciliation.record.replaceConfirm')));
    await until(() => record(app).querySelector('[data-recorded-current]') !== null);
    expect(server.callsTo('POST', RECORD).map((c) => c.body)).toEqual([{ checked_at: '2027-02-10T09:30:00Z' }, { checked_at: '2027-02-10T09:45:00Z' }]);
    expect(record(app).querySelector('[data-recorded-current]')!.textContent).toBe(t('reconciliation.record.current', { time: '10.02.2027, 10:45' }));
    // A newer result of the same minute: both times with seconds, never twice the same.
    server.reconciliation[2025] = { ...answer('ok', [src()]), checked_at: '2027-02-10T09:45:20Z' };
    await click(button(section(app), t('reconciliation.again')));
    await until(() => record(app).querySelector('[data-record-what="replace"]') !== null);
    expect(record(app).querySelector('[data-record-what]')!.textContent).toBe(
      t('reconciliation.record.newer', { recorded: '10.02.2027, 10:45:00', time: '10.02.2027, 10:45:20' }),
    );
  });

  it('a state the server no longer holds says it is too old and what to do', async () => {
    const app = await open();
    server.failNext('POST', /\/reconciliation\/record$/, 409, 'reconciliation_expired');
    await click(button(record(app), t('reconciliation.record.button')));
    await click(button(openDialog(), t('reconciliation.record.confirm')));
    await until(() => !!record(app).querySelector('[data-record-error]'));
    const error = record(app).querySelector('[data-record-error]')!;
    expect(error.getAttribute('role')).toBe('alert');
    expect(error.textContent).toBe('Dieses Ergebnis ist zu alt zum Festhalten. Gleicht erneut ab und haltet dann fest.');
    expect(record(app).querySelector('[data-recorded]')!.getAttribute('data-recorded')).toBe('none');
    // "Erneut abgleichen" right below the message: a new result, the message gone.
    const asked = server.callsTo('GET', /\/audit\/reconciliation$/).length;
    await click(button(error.parentElement!, t('reconciliation.again')));
    await until(() => !record(app).querySelector('[data-record-error]') && !!record(app).querySelector('[data-record-what="record"]'));
    expect(server.callsTo('GET', /\/audit\/reconciliation$/).length).toBe(asked + 1);
  });

  it('draft_open loads the audit page anew; then the button is gone and the page says why', async () => {
    const app = await open();
    const pages = server.callsTo('GET', '/api/years/2025/audit').length;
    server.addAuditDraft({ year: 2025 });
    await click(button(record(app), t('reconciliation.record.button')));
    await click(button(openDialog(), t('reconciliation.record.confirm')));
    await until(() => !!record(app).querySelector('[data-record-locked="draft"]'));
    expect(server.callsTo('GET', '/api/years/2025/audit').length).toBeGreaterThan(pages);
    expect(record(app).querySelector('[data-record-error]')!.textContent).toBe(t('reconciliation.record.error.draft_open'));
    expect(queryButton(record(app), t('reconciliation.record.button'))).toBeUndefined();
  });

  it.each([
    [
      'draft',
      (): void => {
        server.addAuditDraft({ year: 2025 });
      },
    ],
    [
      'conflict',
      (): void => {
        server.auditConflict = true;
      },
    ],
    [
      'audited',
      (): void => {
        server.audits.push({
          id: 'au-1', year: 2025, audit_draft_id: 'ad-x', audited_on: '2027-02-01', auditors: [], result: 'CLEAN', findings: null,
          discharge: 'YES', snapshot_sha256: 'x', chain_head: 'ef'.repeat(32), closing_id: 'cl', created_at: '2027-02-02T09:00:00Z',
        });
      },
    ],
  ] as const)('with %s there is no button but a sentence why', async (lock, given) => {
    given();
    const app = await open();
    await until(() => !!record(app).querySelector('[data-record-locked]'));
    expect(record(app).querySelector('[data-record-locked]')!.getAttribute('data-record-locked')).toBe(lock);
    expect(record(app).querySelector('[data-record-locked]')!.textContent).toBe(t(`reconciliation.record.locked.${lock}`));
    expect(queryButton(record(app), t('reconciliation.record.button'))).toBeUndefined();
  });

  it('a recorded state with only a disconnected source says so, not that a source did not answer (F8-ii-d)', async () => {
    server.reconciliation[2025] = answer('incomplete', [src(), src({ module: 'beitraege', state: 'disconnected', disconnected_at: '2026-11-25T10:00:00Z', groups: null })]);
    const app = await open();
    await click(button(record(app), t('reconciliation.record.button')));
    await click(button(openDialog(), t('reconciliation.record.confirm')));
    await until(() => record(app).querySelector('[data-recorded-current]') !== null);
    server.addAuditDraft({ year: 2025 });
    const again = await open();
    await until(() => again.container.querySelector('[data-recorded="draft"]') !== null);
    const frozen = again.container.querySelector('[data-recorded]')!.textContent!;
    expect(frozen).toContain(t('reconciliation.record.verdict.disconnected'));
    expect(frozen).not.toContain(t('reconciliation.record.verdict.incomplete'));
    expect(tEn('reconciliation.record.verdict.disconnected')).not.toBe('reconciliation.record.verdict.disconnected');
  });

  it('an open year says recording comes with the closing', async () => {
    const app = await renderApp({ path: '/audit?year=2026' });
    await until(() => !!app.container.querySelector('[data-record-locked]'));
    expect(app.container.querySelector('[data-record-locked]')!.getAttribute('data-record-locked')).toBe('open');
  });

  it('a recorded state frozen by the draft says so; one of an earlier closing says it does not count', async () => {
    server.reconciliation[2025] = answer('incomplete', [src({ state: 'timeout', groups: null })]);
    const app = await open();
    await click(button(record(app), t('reconciliation.record.button')));
    await click(button(openDialog(), t('reconciliation.record.confirm')));
    await until(() => record(app).querySelector('[data-recorded-current]') !== null);
    server.addAuditDraft({ year: 2025 });
    const again = await open();
    await until(() => again.container.querySelector('[data-recorded="draft"]') !== null);
    const frozen = again.container.querySelector('[data-recorded]')!.textContent!;
    expect(frozen).toContain(t('reconciliation.record.state.draft'));
    expect(frozen).toContain(t('reconciliation.record.verdict.incomplete'));
    expect(frozen).not.toContain(t('reconciliation.record.verdict.ok'));
    // Frozen, even though it is the result on the page: no "ersetzen", the lock says why.
    expect(again.container.querySelector('[data-recorded-current]')).toBeNull();
    expect(recordedState({ closing_id: 'other' }, 'draft', 'mine')).toBe('oldClosing');
    expect(recordedState({ closing_id: 'mine' }, null, 'mine')).toBe('open');
    expect(recordedState({ closing_id: 'mine' }, 'audited', 'mine')).toBe('audited');
  });
});
