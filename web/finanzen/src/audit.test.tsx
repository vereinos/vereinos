import { act } from 'react';
import { createRoot } from 'react-dom/client';
import { MemoryRouter } from 'react-router';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import de from './locales/de.json';
import en from './locales/en.json';
import { createI18n, type Language } from './i18n';
import { ApiError } from './lib/api';
import { errorKey } from './lib/errors';
import { formatDay } from './lib/format';
import { permissionsOf } from './lib/rights';
import { auditYear, berlinDay, DocNo, type DraftForm, draftErrors, nameError } from './pages/audit';
import { FakeServer } from './test/fake-server';
import { button, click, controls, field, openDialog, plain, queryButton, renderApp, submit, type, until } from './test/helpers';
import { type Printing, stubPrinting } from './test/print';
import { type AuditHint, type AuditList, type AuditSignature, RIGHT_AUDIT, RIGHT_BOOK, RIGHT_CLOSE, RIGHT_READ, RIGHT_SUB_CASH } from './types';

const t = createI18n('de').t;

let server: FakeServer;
let printing: Printing;
beforeEach(() => {
  server = new FakeServer();
  server.rights = [RIGHT_READ, RIGHT_AUDIT];
  server.today = '2027-02-10';
  server.closeYear(2025);
  printing = stubPrinting(() => server);
});
afterEach(() => {
  vi.restoreAllMocks();
});

const audits = (year = 2025) => server.callsTo('GET', `/api/years/${year}/audit`);
const posts = () => server.callsTo('POST', '/api/years/2025/audit/drafts');

async function open(path = '/audit?year=2025') {
  const app = await renderApp({ path });
  await until(() => app.text().includes(t('audit.facts.title', { year: 2025 })) || app.text().includes(t('audit.facts.title', { year: 2026 })));
  return app;
}

/** The radio of an option by its label. */
async function choose(root: ParentNode, label: string) {
  const l = [...root.querySelectorAll('label')].find((e) => e.querySelector('input[type="radio"]') && e.textContent?.startsWith(label));
  if (!l) throw new Error(`no option "${label}"`);
  await click(l.querySelector('input'));
}

const section = (root: HTMLElement, id: string) => root.querySelector<HTMLElement>(`[data-section="${id}"]`)!;

describe('pure rules', () => {
  it('picks the asked year, else the youngest closed one, else the youngest', () => {
    const years = [
      { year: 2024, state: 'CLOSED' },
      { year: 2025, state: 'CLOSED' },
      { year: 2026, state: 'OPEN' },
    ];
    const cases: [readonly { year: number; state: string }[], number | null, number | null][] = [
      [years, 2024, 2024],
      [years, 2026, 2026],
      [years, 1999, 2025],
      [years, null, 2025],
      [[{ year: 2026, state: 'OPEN' }, { year: 2027, state: 'OPEN' }], null, 2027],
      [[], null, null],
    ];
    for (const [list, asked, want] of cases) expect(auditYear(list, asked)).toBe(want);
  });

  it('takes the day of a closing in Europe/Berlin', () => {
    expect(berlinDay('2026-12-31T23:30:00Z')).toBe('2027-01-01');
    expect(berlinDay('2027-01-05T10:00:00Z')).toBe('2027-01-05');
  });

  const good: DraftForm = { auditedOn: '2027-02-01', result: 'CLEAN', findings: '', discharge: 'YES', auditors: '2' };
  it.each<[string, Partial<DraftForm>, Record<string, string>]>([
    ['a clean draft', {}, {}],
    ['the day of the closing', { auditedOn: '2027-01-05' }, {}],
    ['today', { auditedOn: '2027-02-10' }, {}],
    ['before the closing', { auditedOn: '2027-01-04' }, { auditedOn: 'audit.form.dayEarly' }],
    ['in the future', { auditedOn: '2027-02-11' }, { auditedOn: 'audit.form.dayFuture' }],
    ['no day', { auditedOn: '' }, { auditedOn: 'audit.form.dayMissing' }],
    ['no result', { result: '' }, { result: 'audit.form.resultMissing' }],
    ['findings without text', { result: 'FINDINGS', findings: '   ' }, { findings: 'audit.form.findingsMissing' }],
    ['findings of 2000', { result: 'FINDINGS', findings: ` ${'ä'.repeat(2000)} ` }, {}],
    ['findings of 2001', { result: 'FINDINGS', findings: 'x'.repeat(2001) }, { findings: 'audit.form.findingsLong' }],
    ['a clean draft ignores old findings', { findings: 'x'.repeat(3000) }, {}],
    ['no discharge', { discharge: '' }, { discharge: 'audit.form.dischargeMissing' }],
    ['0 auditors', { auditors: '0' }, { auditors: 'audit.form.auditorsRange' }],
    ['4 auditors', { auditors: '4' }, { auditors: 'audit.form.auditorsRange' }],
    ['1.5 auditors', { auditors: '1.5' }, { auditors: 'audit.form.auditorsRange' }],
    ['3 auditors', { auditors: '3' }, {}],
  ])('%s', (_, patch, want) => {
    expect(draftErrors({ ...good, ...patch }, '2027-02-10', '2027-01-05')).toEqual(want);
  });

  it('checks the name as the server counts it', () => {
    expect(nameError('  ')).toBe('audit.sign.nameMissing');
    expect(nameError(` ${'ä'.repeat(80)} `)).toBeNull();
    expect(nameError('x'.repeat(81))).toBe('audit.sign.nameLong');
  });

  it('audit needs finanzen.pruefen and finanzen.lesen', () => {
    expect(permissionsOf([RIGHT_READ, RIGHT_AUDIT]).audit).toBe(true);
    expect(permissionsOf([RIGHT_AUDIT]).audit).toBe(false);
    expect(permissionsOf([RIGHT_READ]).audit).toBe(false);
  });
});

describe('links and access (AK 1, 2)', () => {
  it('without finanzen.pruefen: no link on the overview or the closing, /audit says why and loads nothing', async () => {
    server.rights = [RIGHT_READ, RIGHT_BOOK, RIGHT_CLOSE];
    const overview = await renderApp({ path: '/overview?year=2025' });
    await until(() => overview.container.querySelector('a[href="/closing?year=2025"]') !== null);
    expect(overview.container.querySelector('a[href^="/audit"]')).toBeNull();
    const closing = await renderApp({ path: '/closing?year=2025' });
    await until(() => closing.text().includes(t('closing.proof.title', { year: 2025 })));
    expect(closing.container.querySelector('a[href^="/audit"]')).toBeNull();
    expect(closing.container.querySelector('#closing-audit')).toBeNull();
    const page = await renderApp({ path: '/audit?year=2025' });
    await until(() => page.text().includes(de.audit.noRight));
    expect(page.container.querySelector('main a[href="/overview"]')).not.toBeNull();
    expect(server.calls.filter((c) => c.path.includes('/audit'))).toEqual([]);
  });

  it('a sub cash box sees NotForSubCash and no call of the audit', async () => {
    server.rights = [RIGHT_SUB_CASH, RIGHT_AUDIT];
    server.subCash = ['acc-cash'];
    const app = await renderApp({ path: '/audit?year=2025' });
    await until(() => app.text().includes(de.subCash.noAccess));
    expect(server.calls.filter((c) => c.path.includes('/audit'))).toEqual([]);
  });

  it('the overview leads to /audit?year=; the menu keeps "Übersicht"', async () => {
    const app = await renderApp({ path: '/overview?year=2025' });
    await until(() => app.container.querySelector('a[href="/audit?year=2025"]') !== null);
    expect(app.container.querySelector('a[href="/audit?year=2025"]')!.textContent).toBe('Kassenprüfung 2025');
    await click(app.container.querySelector('a[href="/audit?year=2025"]'));
    await until(() => app.text().includes(t('audit.facts.title', { year: 2025 })));
    expect(app.path()).toBe('/audit?year=2025');
    const current = [...app.container.querySelectorAll('vos-nav a')].find((a) => a.getAttribute('aria-current') === 'page');
    expect(current?.textContent).toBe('Übersicht');
    expect(app.container.querySelector('h1')!.textContent).toBe('Kassenprüfung 2025');
  });

  it('the closing of a closed year has the section "Kassenprüfung"; an open one has none', async () => {
    const app = await renderApp({ path: '/closing?year=2025' });
    await until(() => app.text().includes(de.closing.audit.title));
    expect(button(app.container, de.closing.audit.link).getAttribute('href')).toBe('/audit?year=2025');
    const open2026 = await renderApp({ path: '/closing?year=2026' });
    await until(() => open2026.text().includes(de.closing.checks.title));
    expect(queryButton(open2026.container, de.closing.audit.link)).toBeUndefined();
  });

  it('the closing of an audited year says where the note is, an unaudited one asks for it; without the right no section', async () => {
    const text = (root: HTMLElement) => root.querySelector('#closing-audit')!.closest('section')!.textContent!;
    const before = await renderApp({ path: '/closing?year=2025' });
    await until(() => before.text().includes(de.closing.audit.title));
    expect(text(before.container)).toContain(t('closing.audit.text', { year: 2025 }));
    expect(text(before.container)).not.toContain(t('closing.audit.textAudited', { year: 2025 }));
    server.audits.push({
      id: 'au-1', year: 2025, audit_draft_id: 'ad-x', audited_on: '2027-02-01', auditors: [], result: 'CLEAN', findings: null,
      discharge: 'YES', snapshot_sha256: 'x', chain_head: 'ef'.repeat(32), closing_id: 'cl', created_at: '2027-02-02T09:00:00Z',
    });
    const after = await renderApp({ path: '/closing?year=2025' });
    await until(() => after.text().includes(de.closing.reopen.blocked.audited));
    expect(text(after.container)).toContain(t('closing.audit.textAudited', { year: 2025 }));
    expect(text(after.container)).not.toContain('tragen dort ihren Prüfvermerk ein');
    expect(button(after.container, de.closing.audit.link).getAttribute('href')).toBe('/audit?year=2025');
    server.rights = [RIGHT_READ, RIGHT_CLOSE];
    const none = await renderApp({ path: '/closing?year=2025' });
    await until(() => none.text().includes(de.closing.reopen.blocked.audited));
    expect(none.container.querySelector('#closing-audit')).toBeNull();
  });

  it('the text of an audited year (human check point)', () => {
    expect(t('closing.audit.textAudited', { year: 2025 })).toBe('2025 ist geprüft: Der Prüfvermerk ist eingetragen. Ihn und den Prüfbericht zum Drucken findest du auf der Prüfseite.');
    expect(createI18n('en').t('closing.audit.textAudited', { year: 2025 })).toBe('2025 has been audited: the audit note is entered. You find it and the audit report to print on the audit page.');
  });

  it('without ?year the youngest closed year', async () => {
    const app = await open('/audit');
    expect(app.text()).toContain('Kassenprüfung 2025');
    expect(audits(2025)).toHaveLength(1);
    expect(audits(2026)).toHaveLength(0);
  });

  it('an open year: the hint with the link to its closing, no form', async () => {
    const app = await open('/audit?year=2026');
    expect(app.text()).toContain(t('audit.openYear', { year: 2026 }));
    expect(app.container.querySelector('a[href="/closing?year=2026"]')).not.toBeNull();
    expect(queryButton(app.container, de.audit.create.button)).toBeUndefined();
    expect(app.container.querySelector('form')).toBeNull();
    expect(app.container.querySelector('a[href$="/hilfe/finanzen-pruefung#pruefseite"]')).not.toBeNull();
  });
});

describe('the facts (AK 3)', () => {
  // One table over all eight sections: title with number, an item with "Code · Name", the hint of a cut list.
  const cases: [string, string, () => void, (s: HTMLElement) => void][] = [
    [
      'closing',
      'Abschluss (2)',
      () => (server.auditOverride[2025] = { reopenings: { count: 1, closed_at: ['2027-01-20T10:00:00Z'] } }),
      (s) => {
        expect(s.textContent).toContain('ab'.repeat(32));
        expect(s.textContent).toContain(de.audit.facts.headMatches);
        expect(s.textContent).toContain(de.audit.facts.chainHeadExplain);
      },
    ],
    [
      'chain',
      'Kette und Lücken (2)',
      () =>
        (server.auditOverride[2025] = {
          chain: {
            state: 'complete',
            broken_at: null,
            head: 'ab'.repeat(32),
            count: 3,
            counts_state: 'complete',
            counts_broken: [],
            gaps: [
              { account_id: 'acc-bank', from: 4, to: 6, after_restore: false },
              { account_id: 'acc-cash', from: 2, to: 2, after_restore: true },
            ],
          },
        }),
      (s) => {
        expect(s.textContent).toContain('K1 · Girokonto: Nummern 4 bis 6 fehlen');
        expect(s.textContent).toContain(de.audit.facts.gapWarning);
        expect(s.textContent).toContain('B1 · Barkasse: Nummer 2 fehlt');
        expect(s.textContent).toContain(de.audit.facts.afterRestore);
      },
    ],
    [
      'reversals',
      'Stornos (1001)',
      () =>
        (server.auditOverride[2025] = {
          reversals: { count: 1001, truncated: true, items: [{ doc_no: 'K1-2025-0009', account_id: 'acc-bank', booked_on: '2025-05-02', amount_cents: -1250, reverses_doc_no: 'K1-2025-0003', reason: 'Doppelt erfasst' }] },
        }),
      (s) => {
        expect(s.textContent).toContain('K1 · Girokonto');
        expect(s.textContent).toContain('Doppelt erfasst');
        expect(s.textContent).toContain('K1-2025-0003');
        expect(s.textContent).toContain(t('audit.facts.truncated', { max: 1000, count: 1001 }));
      },
    ],
    [
      'differences',
      'Kassendifferenzen (1)',
      () =>
        (server.auditOverride[2025] = {
          differences: { count: 1, truncated: false, items: [{ count_id: 'c1', account_id: 'acc-cash', counted_on: '2025-12-31', diff_cents: -300, reason: 'Wechselgeld', entry_doc_no: 'B1-2025-0007' }] },
        }),
      (s) => {
        expect(s.textContent).toContain('B1 · Barkasse');
        expect(plain(s.textContent!)).toContain('−3,00 €');
        expect(s.textContent).toContain('B1-2025-0007');
      },
    ],
    [
      'late',
      'Nachbuchungen (1)',
      () =>
        (server.auditOverride[2025] = {
          late: { count: 1, truncated: false, items: [{ doc_no: 'K1-2025-0005', account_id: 'acc-bank', booked_on: '2025-03-01', written_on: '2025-03-20', days: 19 }] },
        }),
      (s) => {
        expect(s.textContent).toContain('K1 · Girokonto');
        expect(s.textContent).toContain('19 Tage später');
      },
    ],
    [
      'reopenings',
      'Wiederabschlüsse (1)',
      () =>
        (server.auditOverride[2025] = {
          reopenings: { count: 1, closed_at: ['2027-01-20T10:00:00Z'], requests: [{ requested_at: '2027-01-10T10:00:00Z', reason: 'Beleg vergessen', confirmed_at: '2027-01-11T10:00:00Z' }] },
        }),
      (s) => {
        expect(s.textContent).toContain('Beleg vergessen');
        expect(s.textContent).toContain('Erneut abgeschlossen am');
      },
    ],
    [
      'changes',
      'Änderungen (3)',
      () =>
        (server.auditOverride[2025] = {
          changes: {
            count: 3,
            truncated: false,
            items: [
              { at: '2025-02-01T10:00:00Z', action: 'ACCOUNT_CHANGED', object_id: 'acc-old', detail: 'DEACTIVATED' },
              { at: '2025-02-02T10:00:00Z', action: 'OPENING_SET', object_id: 'acc-bank:2025', detail: 'CREATED' },
              { at: '2025-02-03T10:00:00Z', action: 'SETTINGS_CHANGED', object_id: 'settings', detail: 'UPDATED' },
            ],
          },
        }),
      (s) => {
        expect(s.textContent).toContain('Konto geändert');
        expect(s.textContent).toContain('B9 · Alte Kasse');
        expect(s.textContent).toContain('deaktiviert');
        expect(s.textContent).toContain('K1 · Girokonto, Jahr 2025');
        expect(s.textContent).toContain(de.audit.change.settings);
        expect(s.textContent).not.toContain('ACCOUNT_CHANGED');
      },
    ],
    [
      'imports',
      'Importe (1)',
      () => (server.auditOverride[2025] = { imports: { count: 1, truncated: false, items: [{ account_id: 'acc-bank', count: 12, sum_cents: 45000 }] } }),
      (s) => {
        expect(s.textContent).toContain('K1 · Girokonto');
        expect(plain(s.textContent!)).toContain('450,00 €');
      },
    ],
  ];
  it.each(cases)('%s: %s', async (id, heading, fill, check) => {
    server.accounts.push({ ...server.accounts[1]!, id: 'acc-old', code: 'B9', name: 'Alte Kasse', active: false });
    fill();
    const app = await open();
    const s = section(app.container, id);
    expect(s.tagName).toBe('DETAILS');
    expect(s.querySelector('summary h3')!.textContent).toBe(heading);
    // Foldable at a glance: a chevron only for the eye; closed without a warning.
    expect(s.querySelector('summary svg[aria-hidden="true"]')).not.toBeNull();
    expect(s.hasAttribute('open')).toBe(false);
    check(s);
    // Every other list is empty: its number is 0 and it says "Keine" ("Zur Durchsicht" its own sentence).
    for (const other of ['reversals', 'differences', 'hints', 'late', 'changes', 'imports'].filter((x) => x !== id)) {
      expect(section(app.container, other).querySelector('h3')!.textContent).toMatch(/\(0\)$/);
      expect(section(app.container, other).textContent).toContain(other === 'hints' ? de.audit.facts.hintsNone : de.audit.facts.none);
    }
  });

  it('a changed chain head and a broken chain are warnings in words', async () => {
    server.auditOverride[2025] = {
      closing: { id: 'cl', closed_at: '2027-01-05T10:00:00Z', chain_head: 'ab'.repeat(32), entry_count: 3, count_count: 0, head_matches: false },
      chain: { state: 'broken', broken_at: 2, head: 'cd'.repeat(32), count: 3, gaps: [], counts_state: 'broken', counts_broken: ['c1'] },
    };
    const app = await open();
    expect(section(app.container, 'closing').textContent).toContain(de.audit.facts.headDiffers);
    expect(de.audit.facts.headDiffers).toMatch(/^Achtung:/);
    expect(section(app.container, 'chain').textContent).toContain(t('audit.facts.chainBroken', { n: 2 }));
    expect(section(app.container, 'chain').textContent).toContain(de.audit.facts.countsBroken);
    expect(app.text()).toContain(de.audit.intro);
    // Already in the folded title, in words; no "(0)" that sounds like all clear; open from the start.
    expect(section(app.container, 'closing').querySelector('summary h3')!.textContent).toBe('Abschluss (1) – Achtung');
    expect(section(app.container, 'chain').querySelector('summary h3')!.textContent).toBe('Kette und Lücken – Achtung');
    expect(section(app.container, 'closing').hasAttribute('open')).toBe(true);
    expect(section(app.container, 'chain').hasAttribute('open')).toBe(true);
  });

  it.each<[string, Record<string, unknown>]>([
    ['only the counts changed', { chain: { state: 'complete', broken_at: null, head: 'cd'.repeat(32), count: 3, gaps: [], counts_state: 'broken', counts_broken: ['c1'] } }],
    ['only the chain broke', { chain: { state: 'broken', broken_at: 2, head: 'cd'.repeat(32), count: 3, gaps: [], counts_state: 'complete', counts_broken: [] } }],
  ])('%s: the chain section warns in its title', async (_, override) => {
    server.auditOverride[2025] = override;
    const app = await open();
    expect(section(app.container, 'chain').querySelector('summary h3')!.textContent).toBe('Kette und Lücken – Achtung');
    expect(section(app.container, 'chain').hasAttribute('open')).toBe(true);
    expect(section(app.container, 'closing').querySelector('summary h3')!.textContent).toBe('Abschluss (1)');
  });

  it('names the steps in the order they really run, the sample with the draft', async () => {
    const app = await open();
    const steps = [...app.container.querySelectorAll('section[aria-labelledby="audit-steps"] ol li')].map((li) => li.textContent);
    expect(steps).toEqual([de.audit.steps.one, de.audit.steps.two, de.audit.steps.three, de.audit.steps.four]);
    expect(de.audit.steps.two).toContain('Stichprobe');
    expect(de.audit.create.explain).toContain('erst beim Anlegen');
  });

  it('never shows a sub', async () => {
    const app = await open();
    expect(app.text()).not.toMatch(/\bsub\b/);
  });
});

describe('Zur Durchsicht (hints)', () => {
  const hints: AuditList<AuditHint> = {
    count: 2,
    truncated: false,
    items: [
      { rule: 'CASH_DIFFERENCE_CATEGORY', doc_no: 'K1-2025-0007', account_id: 'acc-bank', booked_on: '2025-05-09', amount_cents: -1250 },
      { rule: 'TRANSFER_BEFORE_COUNT', doc_no: 'B1-2025-0003', account_id: 'acc-cash', booked_on: '2025-05-10', amount_cents: -5000, to_account_id: 'acc-till', counted_on: '2025-05-12' },
    ],
  };

  it.each<Language>(['de', 'en'])('%s: after the differences, folded, with the number, both reasons and no colour of an error', async (language) => {
    server.addTill();
    server.auditOverride[2025] = { hints };
    const tl = createI18n(language).t;
    const app = await renderApp({ path: '/audit?year=2025', language });
    await until(() => app.text().includes(tl('audit.facts.title', { year: 2025 })));
    const s = section(app.container, 'hints');
    expect(s.tagName).toBe('DETAILS');
    expect(s.previousElementSibling?.getAttribute('data-section')).toBe('differences');
    expect(s.hasAttribute('open')).toBe(false);
    expect(s.querySelector('summary h3')!.textContent).toBe(`${tl('audit.facts.hints')} (2)`);
    expect(s.innerHTML).not.toMatch(/error|destructive/);
    const text = plain(s.textContent!);
    expect(text).toContain(tl('audit.facts.hintsExplain'));
    expect(text).toContain(tl('audit.facts.hintRule.CASH_DIFFERENCE_CATEGORY'));
    expect(text).toContain(tl('audit.facts.hintTransfer', { to: 'T1 · Theke', day: formatDay('2025-05-12', language) }));
    expect(text).toContain(formatDay('2025-05-10', language));
    expect(text).toContain('K1 · Girokonto');
    const help = s.querySelector<HTMLAnchorElement>('a[href$="/hilfe/finanzen-pruefhinweise"]')!;
    expect(help.textContent).toBe(tl('audit.facts.hintsHelp'));
  });

  it('with finanzen.lesen a document number leads into the cash book of its account', async () => {
    server.addTill();
    server.auditOverride[2025] = { hints };
    const app = await open();
    const s = section(app.container, 'hints');
    const link = s.querySelector<HTMLAnchorElement>('a[href="/?year=2025&account=acc-cash"]')!;
    expect(link.textContent).toBe('B1-2025-0003');
    expect(link.className).toContain('min-h-12');
    expect(s.querySelector('a[href="/?year=2025&account=acc-bank"]')!.textContent).toBe('K1-2025-0007');
  });

  it.each<Language>(['de', 'en'])('without a hit (%s): (0), what to do and that an empty list is no all-clear', async (language) => {
    const tl = createI18n(language).t;
    const app = await renderApp({ path: '/audit?year=2025', language });
    await until(() => app.text().includes(tl('audit.facts.title', { year: 2025 })));
    const s = section(app.container, 'hints');
    expect(s.querySelector('summary h3')!.textContent).toBe(`${tl('audit.facts.hints')} (0)`);
    const text = plain(s.textContent!);
    expect(text).toContain(tl('audit.facts.hintsExplain'));
    expect(text).toContain(tl('audit.facts.hintsNone'));
    expect(s.hasAttribute('open')).toBe(false);
  });
  it('the sentences say what to do and where the section is not', () => {
    expect(de.audit.facts.hintsExplain).toContain('nicht im gedruckten Prüfbericht');
    expect(de.audit.facts.hintsExplain).toContain(de.audit.findings);
    expect(en.audit.facts.hintsExplain).toContain('not in the printed audit report');
    expect(en.audit.facts.hintsExplain).toContain(en.audit.findings.toLowerCase());
    expect(de.audit.facts.hintsNone).toContain('Das heißt nicht, dass alles stimmt');
    expect(en.audit.facts.hintsNone).toContain('does not mean all is well');
  });

  it('a document number without finanzen.lesen is plain text', async () => {
    const container = document.createElement('div');
    document.body.append(container);
    const root = createRoot(container);
    for (const read of [true, false]) {
      await act(async () =>
        root.render(
          <MemoryRouter>
            <DocNo year={2025} accountId="acc-cash" docNo="B1-2025-0003" read={read} />
          </MemoryRouter>,
        ),
      );
      expect(container.textContent).toBe('B1-2025-0003');
      expect(container.querySelector('a') !== null).toBe(read);
    }
    act(() => root.unmount());
    container.remove();
  });

  it('says it is no reproach', () => {
    for (const text of [de.audit.facts.hintsExplain, de.audit.facts.hints]) expect(text).not.toMatch(/verdächtig|Achtung|Verstoß/i);
    expect(de.audit.facts.hintsExplain).toContain('harmlos');
    expect(en.audit.facts.hintsExplain).toContain('harmless');
  });
});

describe('a person who kept the books (AK 4)', () => {
  it('in an open year: one line with the reason and the help, after the steps', async () => {
    server.auditConflict = true;
    const app = await open('/audit?year=2026');
    const line = app.container.querySelector('[data-conflict]')!;
    expect(line.tagName).toBe('P');
    expect(line.textContent).toContain(t('audit.conflict.short', { year: 2026 }));
    expect(line.querySelector('a[href$="/hilfe/finanzen-pruefung#befangen"]')).not.toBeNull();
    expect(app.text()).not.toContain(t('audit.conflict.text', { year: 2026 }));
    const steps = app.container.querySelector('section[aria-labelledby="audit-steps"]')!;
    expect(steps.compareDocumentPosition(line) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
  });

  it('without a draft: the reason, what still works, who audits; no form', async () => {
    server.auditConflict = true;
    const app = await open();
    const alert = app.container.querySelector('[data-conflict]')!;
    expect(alert.textContent).toContain(t('audit.conflict.text', { year: 2025 }));
    const steps = app.container.querySelector('section[aria-labelledby="audit-steps"]')!;
    expect(steps.compareDocumentPosition(alert) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(de.audit.conflict.text).toContain('Lesen und drucken kannst du alles');
    expect(de.audit.conflict.text).toContain('„Kasse prüfen“');
    expect(alert.querySelector('a[href$="/hilfe/finanzen-pruefung#befangen"]')).not.toBeNull();
    expect(queryButton(app.container, de.audit.create.button)).toBeUndefined();
    expect(app.text()).toContain(de.audit.conflict.noDraft);
  });

  it('with a draft: no sign, no discard, but printing', async () => {
    server.auditConflict = true;
    server.addAuditDraft({ year: 2025 });
    const app = await open();
    await until(() => app.text().includes(t('audit.draft.title', { year: 2025 })));
    expect(queryButton(app.container, de.audit.sign.button)).toBeUndefined();
    expect(queryButton(app.container, de.audit.discard.button)).toBeUndefined();
    expect(queryButton(app.container, de.audit.draft.print)).toBeDefined();
    expect(app.text()).toContain(de.audit.conflict.noActions);
  });
});

describe('creating a draft (AK 5)', () => {
  const findings = (root: ParentNode) => field<HTMLTextAreaElement>(root, de.audit.findings);

  it('checks before sending, then one POST after the dialog; the page shows draft, sample and a message', async () => {
    const app = await open();
    const form = app.container.querySelector('form')!;
    expect(field(form, de.audit.auditedOn).value).toBe('2027-02-10');
    expect(field(form, de.audit.form.auditors).value).toBe('2');
    expect(form.textContent).toContain(de.audit.form.auditorsHint);
    expect(form.textContent).toContain(de.audit.dischargeName.YES);
    expect(form.textContent).toContain(de.audit.resultChoice.CLEAN);

    await choose(form, de.audit.resultChoice.FINDINGS);
    expect(form.textContent).toContain(t('audit.form.findingsHint', { keep: '31.12.2035' }));
    expect(de.audit.form.findingsHint).toContain('Nenne Personen nur, wenn es für die Feststellung nötig ist.');
    await type(findings(form), 'Beleg fehlt');
    expect(form.textContent).toContain('11 / 2000 Zeichen');
    await type(findings(form), '');
    await type(field(form, de.audit.auditedOn), '2027-01-04');
    await type(field(form, de.audit.form.auditors), '4');
    await submit(form, de.audit.create.button);
    expect(form.textContent).toContain(de.audit.form.findingsMissing);
    expect(form.textContent).toContain(t('audit.form.dayEarly', { from: '05.01.2027' }));
    expect(form.textContent).toContain(t('audit.form.auditorsRange', { max: 3 }));
    expect(form.textContent).toContain(de.audit.form.dischargeMissing);
    await type(field(form, de.audit.auditedOn), '2027-02-11');
    await submit(form, de.audit.create.button);
    expect(form.textContent).toContain(t('audit.form.dayFuture', { today: '10.02.2027' }));
    expect(document.querySelector('dialog[open]')).toBeNull();

    // CLEAN hides the findings and does not send them.
    await type(findings(form), 'Beleg fehlt');
    await choose(form, de.audit.resultChoice.CLEAN);
    expect(form.querySelector('textarea')).toBeNull();
    await type(field(form, de.audit.auditedOn), '2027-02-01');
    await type(field(form, de.audit.form.auditors), '2');
    await choose(form, de.audit.dischargeChoice.YES);
    await submit(form, de.audit.create.button);
    const dialog = openDialog();
    const text = plain(dialog.textContent!);
    expect(text).toContain('Prüfentwurf 2025 anlegen?');
    expect(text).toContain(de.audit.create.confirmText);
    expect(text).toContain(de.audit.create.fixed);
    expect(text).toContain(de.audit.create.kept);
    expect(posts()).toHaveLength(0);
    await click(button(dialog, de.audit.create.confirm));
    await until(() => app.text().includes(t('audit.draft.title', { year: 2025 })));
    expect(posts()).toHaveLength(1);
    expect(posts()[0]!.body).toEqual({ confirm: true, facts_sha256: 'facts-2025-0', audited_on: '2027-02-01', result: 'CLEAN', discharge: 'YES', auditors_expected: 2 });
    expect(app.text()).toContain('K1-2025-0001');
    expect(app.text()).toContain(t('audit.draft.signed', { n: 0, m: 2 }));
    expect(app.container.querySelector('[role="status"]')!.textContent).toContain(de.audit.create.done);
  });

  it('sends the findings trimmed with FINDINGS', async () => {
    const app = await open();
    const form = app.container.querySelector('form')!;
    await choose(form, de.audit.resultChoice.FINDINGS);
    await type(findings(form), '  Zwei Belege fehlen.\nKasse stimmt.  ');
    await choose(form, de.audit.dischargeChoice.NONE);
    await submit(form, de.audit.create.button);
    await click(button(openDialog(), de.audit.create.confirm));
    await until(() => posts().length === 1);
    expect(posts()[0]!.body).toMatchObject({ result: 'FINDINGS', findings: 'Zwei Belege fehlen.\nKasse stimmt.', discharge: 'NONE' });
    await until(() => app.text().includes('Zwei Belege fehlen.'));
    expect(JSON.stringify({ ...window.sessionStorage, ...window.localStorage })).not.toContain('Belege fehlen');
  });

  it('an error that is not stale stays in the dialog', async () => {
    const app = await open();
    const form = app.container.querySelector('form')!;
    await choose(form, de.audit.resultChoice.CLEAN);
    await choose(form, de.audit.dischargeChoice.YES);
    await submit(form, de.audit.create.button);
    server.failNext('POST', /\/audit\/drafts$/, 400, 'invalid');
    await click(button(openDialog(), de.audit.create.confirm));
    await until(() => openDialog().textContent!.includes(de.error.code.invalid_audit));
  });
});

describe('the draft (AK 6, 7, 8)', () => {
  it('shows "n von m unterschrieben" with name and time and the sample with links into the cash book', async () => {
    server.addAuditDraft({ year: 2025, signatures: [{ display_name: 'Erika Muster', held_rights: [], signed_at: '2027-02-02T09:00:00Z' }] });
    const app = await open();
    await until(() => app.text().includes('1 von 2 unterschrieben'));
    expect(app.text()).toContain('Erika Muster');
    expect(app.text()).toContain('unterschrieben am');
    const link = app.container.querySelector<HTMLAnchorElement>('a[href="/?year=2025&account=acc-bank"]')!;
    expect(link.textContent).toBe('K1-2025-0001');
    expect(link.closest('li')!.textContent).toContain('K1 · Girokonto');
    expect(app.container.querySelector('a[href="/?year=2025&account=acc-cash"]')).not.toBeNull();
    expect(app.container.querySelector('a[href$="/hilfe/finanzen-pruefung#stichprobe"]')).not.toBeNull();
    expect(app.container.querySelector('a[href$="/hilfe/finanzen-pruefung#unterschreiben"]')).not.toBeNull();
    expect(app.container.querySelector('a[href$="/hilfe/finanzen-pruefung#entwurf"]')).not.toBeNull();
    expect(app.container.querySelector('form')).toBeNull();
  });

  it('locks signing with the reason beside it when the facts changed', async () => {
    server.addAuditDraft({ year: 2025 });
    server.factsRevision = 1;
    const app = await open();
    await until(() => app.text().includes(de.audit.draft.stale));
    const b = button(app.container, de.audit.sign.button);
    expect(b).toHaveProperty('disabled', true);
    expect(document.getElementById(b.getAttribute('aria-describedby')!)!.textContent).toBe(de.audit.draft.stale);
    expect(button(app.container, de.audit.discard.button)).toHaveProperty('disabled', false);
  });

  it('refuses an empty or long name, names the consequences and held rights, sends {confirm, display_name}', async () => {
    server.rights = [RIGHT_READ, RIGHT_AUDIT, RIGHT_BOOK];
    server.addAuditDraft({ year: 2025 });
    const app = await open();
    await until(() => app.text().includes(t('audit.draft.title', { year: 2025 })));
    await click(button(app.container, de.audit.sign.button));
    const dialog = openDialog();
    const text = plain(dialog.textContent!);
    expect(text).toContain('Prüfentwurf 2025 unterschreiben?');
    expect(text).toContain(de.audit.sign.final);
    expect(text).toContain(t('audit.sign.more', { count: 1 }));
    expect(text).not.toContain(t('audit.sign.last', { year: 2025 }));
    expect(text).toContain(de.audit.sign.handwritten);
    expect(text).toContain(t('audit.sign.rights', { rights: 'Buchen' }));
    expect(text).toContain(t('audit.sign.nameHint', { keep: '31.12.2035' }));
    const name = field(dialog, de.audit.sign.name);
    expect(name.value).toBe('');
    expect(name.getAttribute('autocomplete')).toBe('off');
    await click(button(dialog, de.audit.sign.confirm));
    expect(dialog.textContent).toContain(de.audit.sign.nameMissing);
    await type(name, 'x'.repeat(81));
    await click(button(dialog, de.audit.sign.confirm));
    expect(dialog.textContent).toContain(t('audit.sign.nameLong', { max: 80 }));
    expect(server.callsTo('POST', /\/sign$/)).toHaveLength(0);
    await type(name, '  Erika Muster ');
    await click(button(dialog, de.audit.sign.confirm));
    await until(() => server.callsTo('POST', /\/sign$/).length === 1);
    expect(server.callsTo('POST', /\/sign$/)[0]!.body).toEqual({ confirm: true, display_name: 'Erika Muster' });
    await until(() => app.text().includes(de.audit.draft.youSigned));
    expect(queryButton(app.container, de.audit.sign.button)).toBeUndefined();
    expect(JSON.stringify({ ...window.sessionStorage, ...window.localStorage })).not.toContain('Erika');
  });

  it('the last signature names note and lock, then the page shows the note card and a message', async () => {
    server.addAuditDraft({ year: 2025, signatures: [{ display_name: 'Erika Muster', held_rights: [], signed_at: '2027-02-02T09:00:00Z' }] });
    const app = await open();
    await until(() => app.text().includes('1 von 2 unterschrieben'));
    await click(button(app.container, de.audit.sign.button));
    const dialog = openDialog();
    expect(plain(dialog.textContent!)).toContain(t('audit.sign.last', { year: 2025 }));
    expect(dialog.textContent).not.toContain(de.audit.sign.rights.split('{{')[0]);
    await type(field(dialog, de.audit.sign.name), 'Max Prüfer');
    await click(button(dialog, de.audit.sign.confirm));
    await until(() => app.text().includes(t('audit.note.title', { year: 2025 })));
    expect(app.container.querySelector('[role="status"]')!.textContent).toContain(t('audit.sign.doneLast', { year: 2025 }));
    expect(app.text()).toContain('Max Prüfer');
    expect(app.text()).toContain(de.audit.note.explain.split('{{')[0]);
  });

  it('discards after the dialog; the form is back and the message stays', async () => {
    const d = server.addAuditDraft({ year: 2025 });
    const app = await open();
    await until(() => app.text().includes(t('audit.draft.title', { year: 2025 })));
    await click(button(app.container, de.audit.discard.button));
    const dialog = openDialog();
    expect(dialog.textContent).toContain(de.audit.discard.signatures);
    expect(dialog.textContent).toContain(de.audit.discard.again);
    await click(button(dialog, de.audit.discard.confirm));
    await until(() => !!app.container.querySelector('form'));
    expect(server.callsTo('POST', `/api/audit-drafts/${d.id}/discard`)).toHaveLength(1);
    expect(server.callsTo('POST', `/api/audit-drafts/${d.id}/discard`)[0]!.body).toEqual({ confirm: true });
    expect(app.container.querySelector('[role="status"]')!.textContent).toContain(de.audit.discard.done);
  });

  it('a signed draft has no sign button but says so', async () => {
    const d = server.addAuditDraft({ year: 2025, signatures: [{ display_name: 'Ich', held_rights: [], signed_at: '2027-02-02T09:00:00Z' }] });
    server.auditDrafts.find((x) => x.id === d.id)!.signedByMe = true;
    const app = await open();
    await until(() => app.text().includes(de.audit.draft.youSigned));
    expect(queryButton(app.container, de.audit.sign.button)).toBeUndefined();
    expect(queryButton(app.container, de.audit.discard.button)).toBeDefined();
  });
});

describe('printing and the note (AK 9)', () => {
  it('"Entwurf drucken" opens the draft report', async () => {
    const d = server.addAuditDraft({ year: 2025 });
    const app = await open();
    await until(() => app.text().includes(t('audit.draft.title', { year: 2025 })));
    await click(button(app.container, de.audit.draft.print));
    await until(() => printing.urls.length === 1);
    expect(server.callsTo('GET', `/api/audit-drafts/${d.id}/report`)).toHaveLength(1);
    expect(await printing.blobs[0]!.text()).toContain('Entwurf');
    await until(() => app.text().includes(de.audit.printed));
  });

  it('the note card shows its facts and only "Prüfbericht drucken"', async () => {
    server.audits.push({
      id: 'au-1',
      year: 2025,
      audit_draft_id: 'ad-x',
      audited_on: '2027-02-01',
      auditors: [{ display_name: 'Erika Muster', held_rights: ['finanzen.einrichten'], signed_at: '2027-02-02T09:00:00Z' }],
      result: 'FINDINGS',
      findings: 'Ein Beleg fehlte.',
      discharge: 'NO',
      snapshot_sha256: 'x',
      chain_head: 'ef'.repeat(32),
      closing_id: 'cl',
      created_at: '2027-02-02T09:00:00Z',
    });
    const app = await open();
    await until(() => app.text().includes(t('audit.note.title', { year: 2025 })));
    const card = app.container.querySelector<HTMLElement>('article[aria-labelledby="audit-note"]')!;
    expect(card.textContent).toContain('Erika Muster');
    expect(card.textContent).toContain(t('audit.heldRights', { rights: 'Einrichten' }));
    expect(card.textContent).toContain('Ein Beleg fehlte.');
    expect(card.textContent).toContain(de.audit.dischargeName.NO);
    expect(card.textContent).toContain('ef'.repeat(32));
    expect([...card.querySelectorAll('button')].map((b) => b.textContent)).toEqual([de.audit.note.print]);
    expect(controls(app.container)).not.toContain(de.audit.create.button);
    await click(button(card, de.audit.note.print));
    await until(() => printing.urls.length === 1);
    expect(server.callsTo('GET', '/api/years/2025/audit/report')).toHaveLength(1);
  });

  it('a blocked window says how to allow it', async () => {
    server.addAuditDraft({ year: 2025 });
    printing.blocked = true;
    const app = await open();
    await until(() => app.text().includes(t('audit.draft.title', { year: 2025 })));
    await click(button(app.container, de.audit.draft.print));
    await until(() => app.text().includes(de.audit.popupBlocked));
  });
});

describe('refusals (AK 10)', () => {
  const reload: [string, string][] = [
    ['facts_changed', 'error.code.facts_changed'],
    ['draft_open', 'error.code.draft_open'],
    ['draft_closed', 'error.code.draft_closed'],
    ['audited', 'error.code.audited_audit'],
    ['year_open', 'error.code.year_open_audit'],
    ['already_signed', 'error.code.already_signed'],
  ];
  it.each(reload)('%s on signing closes the dialog, loads anew and keeps its text', async (code, key) => {
    const d = server.addAuditDraft({ year: 2025 });
    const app = await open();
    await until(() => app.text().includes(t('audit.draft.title', { year: 2025 })));
    await click(button(app.container, de.audit.sign.button));
    await type(field(openDialog(), de.audit.sign.name), 'Erika');
    const before = audits().length;
    // The draft is gone on the server: the page draws the form anew, the text stays above it.
    server.auditDrafts.find((x) => x.id === d.id)!.state = 'DISCARDED';
    server.failNext('POST', /\/sign$/, 409, code);
    await click(button(openDialog(), de.audit.sign.confirm));
    await until(() => audits().length > before);
    await until(() => !!app.container.querySelector('form'));
    expect(document.querySelector('dialog[open]')).toBeNull();
    expect(app.container.querySelector('[role="alert"]')!.textContent).toBe(t(key));
  });

  it.each(['auditor_is_bookkeeper', 'restore_unconfirmed', 'invalid'])('%s stays in the dialog with its text', async (code) => {
    server.addAuditDraft({ year: 2025 });
    const app = await open();
    await until(() => app.text().includes(t('audit.draft.title', { year: 2025 })));
    await click(button(app.container, de.audit.discard.button));
    server.failNext('POST', /\/discard$/, code === 'invalid' ? 400 : 409, code);
    await click(button(openDialog(), de.audit.discard.confirm));
    const want = t(errorKey(new ApiError(409, code), 'audit'));
    await until(() => openDialog().textContent!.includes(want));
  });

  it('auditor_is_bookkeeper on signing keeps the dialog with its text and loads anew', async () => {
    server.addAuditDraft({ year: 2025 });
    const app = await open();
    await until(() => app.text().includes(t('audit.draft.title', { year: 2025 })));
    await click(button(app.container, de.audit.sign.button));
    await type(field(openDialog(), de.audit.sign.name), 'Erika');
    const before = audits().length;
    server.auditConflict = true;
    await click(button(openDialog(), de.audit.sign.confirm));
    const want = t('error.code.auditor_is_bookkeeper');
    await until(() => audits().length > before);
    await until(() => app.text().includes(de.audit.conflict.noActions));
    expect(openDialog().textContent).toContain(want);
    expect(field(openDialog(), de.audit.sign.name).value).toBe('Erika');
    await click(button(openDialog(), de.action.cancel));
    expect(queryButton(app.container, de.audit.sign.button)).toBeUndefined();
    expect(app.container.querySelector('[role="alert"]')!.textContent).toBe(want);
  });

  it('auditor_is_bookkeeper on creating loads anew; the form goes, the text stays above', async () => {
    const app = await open();
    const form = app.container.querySelector('form')!;
    await choose(form, de.audit.resultChoice.CLEAN);
    await choose(form, de.audit.dischargeChoice.YES);
    await submit(form, de.audit.create.button);
    const before = audits().length;
    server.auditConflict = true;
    await click(button(openDialog(), de.audit.create.confirm));
    await until(() => audits().length > before);
    await until(() => app.text().includes(de.audit.conflict.noDraft));
    expect(app.container.querySelector('form')).toBeNull();
    expect(app.container.querySelector('[role="alert"]')!.textContent).toBe(t('error.code.auditor_is_bookkeeper'));
  });

  it.each([
    ['facts_changed', ''],
    ['draft_open', ''],
    ['draft_closed', ''],
    ['audited', '_audit'],
    ['year_open', '_audit'],
    ['already_signed', ''],
    ['auditor_is_bookkeeper', ''],
    ['restore_unconfirmed', '_audit'],
    ['invalid', '_audit'],
  ])('%s has a text of its own in de and en', (code, suffix) => {
    expect(errorKey(new ApiError(409, code), 'audit')).toBe(`error.code.${code}${suffix}`);
    for (const locale of [de, en]) {
      const text = (locale.error.code as Record<string, string>)[`${code}${suffix}`];
      expect(text).toBeTruthy();
      expect(text).not.toBe(locale.error.conflict);
    }
  });

  it('the texts of the human check point', () => {
    expect(t('audit.conflict.text', { year: 2025 })).toBe(
      'Du hast 2025 selbst an der Kasse mitgearbeitet, etwa gebucht oder gezählt – und wer die Bücher führt, prüft sie nicht selbst. Lesen und drucken kannst du alles; prüfen muss eine andere Person mit dem Recht „Kasse prüfen“.',
    );
    expect(t('audit.conflict.short', { year: 2026 })).toBe('Du hast 2026 selbst an der Kasse mitgearbeitet; prüfen wird dieses Jahr eine andere Person.');
    expect(de.audit.discard.signatures).toContain('Alle Prüfer unterschreiben ihn neu');
    expect(de.audit.sample.explain).toContain('unterschreibt nicht');
    expect(de.audit.sample.explain).toContain('neue Stichprobe');
    expect(t('audit.sign.nameHint', { keep: '31.12.2035' })).toBe('So steht dein Name im Prüfbericht; er wird bis 31.12.2035 aufbewahrt.');
    expect(de.audit.sign.confirm).toBe('Verbindlich unterschreiben');
  });
});

/**
 * Clicks el as a browser does (the focus goes to it) and then holds every
 * later call, like a slow network the reload after a step. The returned
 * function lets the calls go.
 */
async function clickThenHold(el: HTMLElement) {
  let release!: () => void;
  await act(async () => {
    el.focus();
    el.click();
    server.hold = new Promise((r) => (release = r));
  });
  return async () => {
    await act(async () => {
      server.hold = null;
      release();
    });
  };
}

/** The status message of the page that holds the focus, with text. */
const focusedStatus = (text: string) => {
  const el = document.activeElement;
  return el?.getAttribute('role') === 'status' && !!el.textContent?.includes(text);
};

describe('focus (F4c-iv)', () => {
  it('"Prüfentwurf anlegen" with errors focuses the first field with an error, no dialog', async () => {
    const app = await open();
    const form = app.container.querySelector('form')!;
    await type(field(form, de.audit.auditedOn), '2027-02-11');
    await choose(form, de.audit.resultChoice.FINDINGS);
    await choose(form, de.audit.dischargeChoice.YES);
    button(form, de.audit.create.button).focus();
    await submit(form, de.audit.create.button);
    await until(() => document.activeElement === field(form, de.audit.auditedOn));
    expect(field(form, de.audit.auditedOn).getAttribute('aria-invalid')).toBe('true');
    expect(form.textContent).toContain(de.audit.form.findingsMissing);
    expect(document.querySelector('dialog[open]')).toBeNull();
  });

  it('only the result missing: the focus goes to an option of "Ergebnis"', async () => {
    const app = await open();
    const form = app.container.querySelector('form')!;
    await choose(form, de.audit.dischargeChoice.YES);
    button(form, de.audit.create.button).focus();
    await submit(form, de.audit.create.button);
    const group = [...form.querySelectorAll('fieldset')].find((f) => f.querySelector('legend')?.textContent === de.audit.result)!;
    expect(group.getAttribute('aria-invalid')).toBe('true');
    await until(() => document.activeElement instanceof HTMLInputElement && group.contains(document.activeElement));
    expect(document.activeElement).toBe(group.querySelector('input[type="radio"]'));
    expect(document.querySelector('dialog[open]')).toBeNull();
  });

  it('"Verbindlich unterschreiben" without a name focuses the name field and sends nothing', async () => {
    server.addAuditDraft({ year: 2025 });
    const app = await open();
    await until(() => app.text().includes(t('audit.draft.title', { year: 2025 })));
    await click(button(app.container, de.audit.sign.button));
    const dialog = openDialog();
    const name = field(dialog, de.audit.sign.name);
    button(dialog, de.audit.sign.confirm).focus();
    await click(button(dialog, de.audit.sign.confirm));
    await until(() => document.activeElement === name);
    expect(name.getAttribute('aria-invalid')).toBe('true');
    await type(name, 'x'.repeat(81));
    button(dialog, de.audit.sign.confirm).focus();
    await click(button(dialog, de.audit.sign.confirm));
    await until(() => document.activeElement === name);
    expect(server.callsTo('POST', /\/sign$/)).toHaveLength(0);
  });

  it('after creating the focus is on the message, once the page is drawn anew', async () => {
    const app = await open();
    const form = app.container.querySelector('form')!;
    await choose(form, de.audit.resultChoice.CLEAN);
    await choose(form, de.audit.dischargeChoice.YES);
    await submit(form, de.audit.create.button);
    const go = await clickThenHold(button(openDialog(), de.audit.create.confirm));
    // The reload is held: no message yet, the focus waits for the page.
    expect(app.text()).not.toContain(de.audit.create.done);
    await go();
    await until(() => focusedStatus(de.audit.create.done));
    expect(app.text()).toContain(t('audit.draft.signed', { n: 0, m: 2 }));
  });

  it.each<[string, AuditSignature[], string]>([
    ['a signature', [], t('audit.sign.done', { year: 2025, keep: '31.12.2035' })],
    ['the last signature', [{ display_name: 'Erika Muster', held_rights: [], signed_at: '2027-02-02T09:00:00Z' }], t('audit.sign.doneLast', { year: 2025 })],
  ])('after %s the focus is on the message', async (_, signatures, done) => {
    server.addAuditDraft({ year: 2025, signatures });
    const app = await open();
    await until(() => app.text().includes(t('audit.draft.signed', { n: signatures.length, m: 2 })));
    await click(button(app.container, de.audit.sign.button));
    await type(field(openDialog(), de.audit.sign.name), 'Max Prüfer');
    const go = await clickThenHold(button(openDialog(), de.audit.sign.confirm));
    expect(app.text()).not.toContain(done);
    await go();
    await until(() => focusedStatus(done));
    expect(queryButton(app.container, de.audit.sign.button)).toBeUndefined();
  });

  it('after discarding the focus is on the message', async () => {
    server.addAuditDraft({ year: 2025 });
    const app = await open();
    await until(() => app.text().includes(t('audit.draft.title', { year: 2025 })));
    await click(button(app.container, de.audit.discard.button));
    const go = await clickThenHold(button(openDialog(), de.audit.discard.confirm));
    await go();
    await until(() => focusedStatus(de.audit.discard.done));
    expect(app.container.querySelector('form')).not.toBeNull();
  });

  it('"Abbrechen" gives the focus back to the trigger', async () => {
    server.addAuditDraft({ year: 2025 });
    const app = await open();
    await until(() => app.text().includes(t('audit.draft.title', { year: 2025 })));
    for (const label of [de.audit.sign.button, de.audit.discard.button]) {
      const trigger = button(app.container, label);
      trigger.focus();
      await click(trigger);
      await click(button(openDialog(), de.action.cancel));
      await until(() => document.activeElement === trigger);
    }
    expect(server.callsTo('POST', /audit-drafts/)).toHaveLength(0);
  });
});
