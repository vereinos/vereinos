import { act } from 'react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import helpDe from '../../../../docs/hilfe/de/finanzen-abschluss.md?raw';
import helpEn from '../../../../docs/hilfe/en/finanzen-abschluss.md?raw';
import decideDe from '../../../../docs/hilfe/de/finanzen-eingangskorb-entscheiden.md?raw';
import decideEn from '../../../../docs/hilfe/en/finanzen-eingangskorb-entscheiden.md?raw';
import beitraegeManifest from '../../../../modules/beitraege/module.json';
import spendenManifest from '../../../../modules/spenden/module.json';
import de from './locales/de.json';
import en from './locales/en.json';
import { createI18n } from './i18n';
import { ApiError } from './lib/api';
import { errorKey } from './lib/errors';
import { permissionsOf } from './lib/rights';
import { closingYear, reasonError } from './pages/closing';
import { FakeServer } from './test/fake-server';
import { InboxFake, proposal, source } from './test/inbox-fake';
import { button, click, controls, field, openDialog, plain, queryButton, renderApp, submit, type, until } from './test/helpers';
import { setWide } from './test/setup';
import { CHECK_KEYS, RIGHT_BOOK, RIGHT_CLOSE, RIGHT_CONFIRM, RIGHT_READ, RIGHT_SETUP, RIGHT_SUB_CASH } from './types';

const t = createI18n('de').t;

let server: FakeServer;
beforeEach(() => {
  server = new FakeServer();
});
afterEach(() => {
  vi.restoreAllMocks();
});

async function open(path = '/closing?year=2025') {
  const app = await renderApp({ path });
  await until(() => app.text().includes(de.closing.checks.title) || app.text().includes(t('closing.proof.title', { year: 2025 })) || app.text().includes(de.closing.reopen.title));
  return app;
}

/**
 * Clicks el as a browser does (the focus goes to it) and then holds every
 * later call, like a slow network the reload after a step: the page still
 * shows what was there before. The returned function lets the calls go.
 */
async function clickThenHold(el: HTMLElement) {
  let release!: () => void;
  await act(async () => {
    el.focus();
    el.click();
    server.hold = new Promise((r) => (release = r));
  });
  return () => {
    server.hold = null;
    release();
  };
}

/** The card of a point of the checklist. */
const card = (root: HTMLElement, key: string) => root.querySelector<HTMLElement>(`[data-check="${key}"]`)!;
const closes = () => server.callsTo('POST', '/api/years/2025/close');
const statement = (root: HTMLElement) => field(root, `${t('closing.bank.statement', { year: 2025 })}${t('closing.bank.statementOf', { account: 'K1 · Girokonto' })}`);

describe('pure rules', () => {
  it('picks the asked year, else the oldest open one that is over, else the youngest open, else the youngest', () => {
    const years = [
      { year: 2024, state: 'CLOSED' },
      { year: 2025, state: 'OPEN' },
      { year: 2026, state: 'OPEN' },
    ];
    const cases: [readonly { year: number; state: string }[], number | null, number, number | null][] = [
      [years, 2024, 2026, 2024],
      [years, 1999, 2026, 2025],
      [years, null, 2026, 2025],
      [years, null, 2027, 2025],
      [years, null, 2025, 2026],
      [[{ year: 2024, state: 'OPEN' }, ...years.slice(1)], null, 2026, 2024],
      [[{ year: 2024, state: 'CLOSED' }], null, 2026, 2024],
      [[], null, 2026, null],
    ];
    for (const [list, asked, now, want] of cases) expect(closingYear(list, asked, now)).toBe(want);
  });

  it('checks the reason as the server counts it', () => {
    expect(reasonError('   ')).toBe('closing.reopen.reasonMissing');
    expect(reasonError('x'.repeat(140))).toBeNull();
    expect(reasonError(` ${'ä'.repeat(140)} `)).toBeNull();
    expect(reasonError('x'.repeat(141))).toBe('closing.reopen.reasonLong');
  });

  it('confirm needs finanzen.bestaetigen and finanzen.lesen', () => {
    expect(permissionsOf([RIGHT_READ, RIGHT_CONFIRM]).confirm).toBe(true);
    expect(permissionsOf([RIGHT_CONFIRM]).confirm).toBe(false);
    expect(permissionsOf([RIGHT_READ]).confirm).toBe(false);
    expect(permissionsOf([RIGHT_READ, RIGHT_CLOSE]).close).toBe(true);
  });
});

describe('an open year', () => {
  it('shows every point met with its title and word, the preview and the bank balance', async () => {
    const app = await open();
    for (const key of CHECK_KEYS) {
      const c = card(app.container, key);
      expect(c.textContent).toContain(t(`closing.check.${key}.title`, { year: 2025, next: 2026, prev: 2024 }));
      expect(c.textContent).toContain(de.closing.checks.ok);
      expect(c.querySelector('svg')).not.toBeNull();
    }
    const text = plain(app.text());
    expect(text).toContain('buchen, stornieren, Kassen zählen, Entwürfe mit einem Tag im Jahr speichern und Anfangsbestände ändern');
    expect(text).toContain(t('closing.preview.nextExists', { next: 2026 }));
    expect(text).toContain('Laut Buch: 1.000,00 €');
    expect(app.container.querySelector('a[href$="/hilfe/finanzen-abschluss#abschluss"]')).not.toBeNull();
    expect(app.container.querySelector('a[href$="/hilfe/finanzen-abschluss#pruefliste"]')).not.toBeNull();
    expect(app.container.querySelector('a[href$="/hilfe/finanzen-abschluss#bankbestand"]')).not.toBeNull();
  });

  /** A broken chain or count: booking goes on, and the details to pass on name year, point and time, nothing else. */
  const supported = (c: HTMLElement, key: string) => {
    expect(c.querySelector('a[href$="/hilfe/finanzen-abschluss#pruefliste"]')).not.toBeNull();
    expect(c.textContent).toContain(de.closing.checks.support);
    const report = plain(c.querySelector('[data-report]')!.textContent!);
    expect(report).toMatch(new RegExp(`^Jahresabschluss 2025, Prüfpunkt „${t(`closing.check.${key}.title`)}“ nicht erfüllt, gesehen am \\S`));
    expect(report).not.toContain('Barkasse');
  };

  // One table over all nine keys (AK 1, F8-v AK 4): title, "nicht erfüllt", the accounts, what to do.
  const remedies: Record<string, (root: HTMLElement) => void> = {
    year_ended: (c) => expect(plain(c.textContent!)).toContain('Abschließen geht erst ab dem 01.01.2026.'),
    previous_closed: (c) => expect(c.querySelector('a[href="/closing?year=2024"]')).not.toBeNull(),
    restore_confirmed: (c) => expect(c.querySelector('a[href="/"]')).not.toBeNull(),
    chain_complete: (c) => supported(c, 'chain_complete'),
    counts_intact: (c) => supported(c, 'counts_intact'),
    cash_counted: (c) => expect(c.querySelector('a[href="/count?account=acc-cash"]')?.textContent).toBe('B1 · Barkasse zählen'),
    no_drafts: (c) => expect(c.querySelector('a[href="/?account=acc-cash&year=2025"]')).not.toBeNull(),
    inbox_clear: (c) => {
      expect(plain(c.textContent!)).toContain('Im Eingangskorb warten noch 2 Einträge aus 2025 auf eine Entscheidung. Buche, verknüpfe oder ignoriere sie.');
      expect(c.querySelector('a[href="/inbox?year=2025"]')?.textContent).toBe('2 Vorschläge aus 2025 ansehen');
      expect(c.querySelector('a[href*="conflict=true"]')).toBeNull();
      expect(c.textContent).toContain(de.closing.check.inbox_clear.hint);
      expect(c.querySelector('a[href$="/hilfe/finanzen-eingangskorb-entscheiden#jahresabschluss"]')?.textContent).toContain(de.closing.check.inbox_clear.help);
      expect(c.querySelector('[data-inbox-disturbed]')).toBeNull();
      expect(c.querySelector('ul')).toBeNull();
    },
    carry_possible: (c) => {
      expect(c.textContent).toContain(t('closing.check.carry_possible.hint', { year: 2025 }));
      expect(c.querySelector('a[href$="/hilfe/finanzen-abschluss#pruefliste"]')).not.toBeNull();
    },
  };
  it.each(CHECK_KEYS)('a failed %s names its accounts and what to do', async (key) => {
    const accounts = ['chain_complete', 'cash_counted', 'no_drafts', 'carry_possible'].includes(key) ? ['acc-cash'] : [];
    server.failing = { 2025: { [key]: key === 'inbox_clear' ? ['7', '12'] : accounts } };
    const app = await open();
    const c = card(app.container, key);
    expect(c.textContent).toContain(de.closing.checks.failed);
    expect(c.className).toContain('border-s-error');
    if (accounts.length) expect(c.querySelector('ul')!.textContent).toBe('B1 · Barkasse');
    remedies[key]!(c);
    for (const other of CHECK_KEYS.filter((k) => k !== key)) expect(card(app.container, other).textContent).toContain(de.closing.checks.ok);
  });

  it('an open entry of the ledger inbox: one entry in the singular, the button locked and why beside it', async () => {
    server.failing = { 2025: { inbox_clear: ['7'] } };
    const app = await open();
    await type(statement(app.container), '1000');
    const c = card(app.container, 'inbox_clear');
    expect(c.textContent).toContain(t('closing.check.inbox_clear.title'));
    expect(c.textContent).toContain(de.closing.checks.failed);
    expect(plain(c.textContent!)).toContain('Im Eingangskorb wartet noch 1 Eintrag aus 2025 auf eine Entscheidung. Buche, verknüpfe oder ignoriere ihn.');
    expect(c.querySelector('a[href="/inbox?year=2025"]')?.textContent).toBe('1 Vorschlag aus 2025 ansehen');
    const b = button(app.container, 'Jahr 2025 abschließen');
    expect(b).toHaveProperty('disabled', true);
    expect(document.getElementById(b.getAttribute('aria-describedby')!)!.textContent).toBe(de.closing.close.whyChecks);
  });

  it('a met inbox_clear shows only "erfüllt", no sentence and no link', async () => {
    const app = await open();
    const c = card(app.container, 'inbox_clear');
    expect(c.textContent).toBe(t('closing.check.inbox_clear.title') + de.closing.checks.ok);
    expect(c.querySelector('a')).toBeNull();
  });

  it('the links of inbox_clear show exactly the rows it counts: open suggestions and open conflicts of the year', async () => {
    const inbox = new InboxFake(server);
    inbox.sources = [source({ cutoff_on: '2024-01-01' })];
    const conflict = { conflict_sha256: 'e'.repeat(64), conflict_at: '2026-01-02T08:00:00Z' };
    inbox.items = [
      proposal(1, { date: '2025-03-01' }),
      proposal(2, { date: '2025-04-01', ...conflict }),
      proposal(3, { date: '2025-05-01', state: 'BOOKED', entry_id: 'e-3', ...conflict }),
      proposal(4, { date: '2025-06-01', state: 'IGNORED', reason: 'not_ours' }),
      proposal(5, { date: '2025-07-01', state: 'BOOKED', entry_id: 'e-5', ...conflict, conflict_decided_at: '2026-01-02T09:00:00Z' }),
      proposal(6, { date: '2026-01-01' }),
      proposal(7, { date: '2024-12-31', ...conflict }),
    ];
    // What the server counts: a day in the year, NEW or with an open conflict.
    const openConflict = (it: (typeof inbox.items)[number]) => it.conflict_at !== null && it.conflict_decided_at === null;
    const counted = inbox.items.filter((it) => it.date.startsWith('2025') && (it.state === 'NEW' || openConflict(it)));
    const ids = (list: typeof counted) => list.map((it) => String(it.n));
    server.failing = { 2025: { inbox_clear: ids(counted) } };
    server.closingOverride = {
      2025: { inbox: { new: ids(counted.filter((it) => it.state === 'NEW')), conflicts: ids(counted.filter(openConflict)) } },
    };
    const app = await open();
    const c = card(app.container, 'inbox_clear');
    expect(plain(c.textContent!)).toContain('Im Eingangskorb warten noch 3 Einträge aus 2025');
    const links = [...c.querySelectorAll<HTMLAnchorElement>('a[href^="/inbox?"]')];
    expect(links.map((a) => [a.getAttribute('href'), a.textContent])).toEqual([
      ['/inbox?year=2025', '2 Vorschläge aus 2025 ansehen'],
      ['/inbox?state=all&year=2025&conflict=true', '2 Konflikte aus 2025 ansehen'],
    ]);
    const behind = new Set<string>();
    for (const a of links) {
      const list = await renderApp({ path: a.getAttribute('href')! });
      await until(() => list.container.querySelector('[data-inbox-list]') !== null);
      const rows = [...list.container.querySelectorAll('[data-inbox-list] a')].map((r) => r.getAttribute('href')!.replace('/inbox/', ''));
      // As many rows as the link names.
      expect(rows).toHaveLength(Number(/^\d+/.exec(a.textContent!)![0]));
      for (const n of rows) behind.add(n);
    }
    expect([...behind].sort()).toEqual(ids(counted).sort());
  });

  it('the help on the inbox point: links to the section before closing, which names the way out and what the point does not see', () => {
    for (const [help, decide, ignore, ignoreDecide, fetched] of [
      [helpDe, decideDe, 'mit Grund ignorieren', 'ignoriere ihn mit dem passenden Grund', 'prüft nur, was schon'],
      [helpEn, decideEn, 'ignore it with a reason', 'ignore it with the fitting reason', 'only checks what'],
    ] as const) {
      expect(help).toContain('/hilfe/finanzen-eingangskorb-entscheiden#jahresabschluss');
      expect(help).toContain(ignore);
      expect(help).toContain(fetched);
      expect(decide).toContain('{#jahresabschluss}');
      expect(decide).toContain(ignoreDecide);
      expect(decide).toContain(fetched);
      expect(decide).toContain('/hilfe/finanzen-eingangskorb#stoerungen');
      for (const text of [help, decide]) {
        expect(text.split('\n').length).toBeLessThanOrEqual(60);
        expect(text).not.toMatch(/\bKern\b|\bcore\b/);
      }
    }
  });

  it('a disturbed source shows a hint at inbox_clear that locks nothing, met or not', async () => {
    server.closingOverride = { 2025: { disturbed_sources: ['beitraege'] } };
    const app = await open();
    await type(statement(app.container), '1000');
    const c = card(app.container, 'inbox_clear');
    expect(c.textContent).toContain(de.closing.checks.ok);
    const hint = c.querySelector('[data-inbox-disturbed]')!;
    expect(plain(hint.textContent!)).toBe(
      'Quelle Beiträge ist gestört – hole vor dem Abschluss erst ab, sonst können Einträge aus 2025 fehlen.' + de.closing.check.inbox_clear.action,
    );
    expect(hint.querySelector('a[href="/inbox"]')?.textContent).toBe(de.closing.check.inbox_clear.action);
    expect(button(app.container, 'Jahr 2025 abschließen')).toHaveProperty('disabled', false);

    server.closingOverride = { 2025: { disturbed_sources: ['beitraege', 'spenden'] } };
    server.failing = { 2025: { inbox_clear: ['7'] } };
    const again = await open();
    const d = card(again.container, 'inbox_clear');
    expect(plain(d.querySelector('[data-inbox-disturbed]')!.textContent!)).toContain('Quellen Beiträge und Spenden sind gestört');
    expect(d.textContent).toContain(de.closing.checks.failed);

    server.closingOverride = { 2025: { disturbed_sources: ['kantine'] } };
    const unknown = await open();
    expect(plain(card(unknown.container, 'inbox_clear').querySelector('[data-inbox-disturbed]')!.textContent!)).toContain('Quelle kantine ist gestört');
  });

  it('names disturbed sources in English, the ID for one not known', async () => {
    server.closingOverride = { 2025: { disturbed_sources: ['beitraege', 'kantine'] } };
    const app = await renderApp({ path: '/closing?year=2025', language: 'en' });
    await until(() => app.text().includes(en.closing.checks.title));
    expect(plain(card(app.container, 'inbox_clear').querySelector('[data-inbox-disturbed]')!.textContent!)).toContain(
      'Sources Membership fees and kantine are disturbed',
    );
  });

  it('knows the sources by the names of their manifests', () => {
    for (const m of [beitraegeManifest, spendenManifest]) {
      expect(de.inbox.knownSource[m.id as keyof typeof de.inbox.knownSource]).toBe(m.name.de);
      expect(en.inbox.knownSource[m.id as keyof typeof en.inbox.knownSource]).toBe(m.name.en);
    }
  });

  it('names an inactive account by code and name', async () => {
    server.accounts.push({ ...server.accounts[1]!, id: 'acc-old', code: 'B9', name: 'Alte Kasse', active: false });
    server.failing = { 2025: { cash_counted: ['acc-old'] } };
    const app = await open();
    expect(card(app.container, 'cash_counted').textContent).toContain('B9 · Alte Kasse');
  });

  it('lets a long source in the preview wrap, only the amounts stay whole', async () => {
    server.closingOverride = {
      2025: { carry: [{ account_id: 'acc-cash', current_cents: 5000, current_source: 'MANUAL', carried_cents: 4000, conflict: true }] },
    };
    const app = await open();
    const item = app.container.querySelector('#closing-preview')!.closest('section')!.querySelector('li')!;
    const dds = [...item.querySelectorAll('dd')];
    expect(plain(dds[0]!.textContent!)).toBe('50,00 € (von Hand)');
    expect(dds[0]!.className).toContain('break-words');
    expect(plain(dds[0]!.querySelector('.whitespace-nowrap')!.textContent!)).toBe('50,00 €');
    expect(dds[1]!.className).toContain('whitespace-nowrap');
    expect(dds[2]!.className).toContain('break-words');
    expect(dds[2]!.textContent).toBe(de.closing.preview.conflictYes);
  });

  it('has no close button without finanzen.abschliessen', async () => {
    server.rights = [RIGHT_READ, RIGHT_BOOK];
    const app = await open();
    expect(queryButton(app.container, 'Jahr 2025 abschließen')).toBeUndefined();
  });

  it('locks the button while a point is red and says why, even with every amount', async () => {
    server.failing = { 2025: { year_ended: [] } };
    const app = await open();
    await type(statement(app.container), '1000');
    const b = button(app.container, 'Jahr 2025 abschließen');
    expect(b).toHaveProperty('disabled', true);
    expect(document.getElementById(b.getAttribute('aria-describedby')!)!.textContent).toBe(de.closing.close.whyChecks);
  });

  it('marks a bank amount off the books and opens the dialog only when all is there', async () => {
    const app = await open();
    const b = button(app.container, 'Jahr 2025 abschließen');
    expect(b).toHaveProperty('disabled', true);
    expect(document.getElementById(b.getAttribute('aria-describedby')!)!.textContent).toBe(de.closing.close.whyBank);
    await type(statement(app.container), '999,00');
    await until(() => plain(app.text()).includes('Weicht vom Buch ab: Unterschied \u22121,00 €.'));
    expect(statement(app.container).getAttribute('aria-invalid')).toBe('true');
    // The server decides: a difference does not lock the button, but the note beside it says what will happen.
    const off = button(app.container, 'Jahr 2025 abschließen');
    expect(off).toHaveProperty('disabled', false);
    expect(document.getElementById(off.getAttribute('aria-describedby')!)!.textContent).toBe(de.closing.close.bankOff);
    await type(statement(app.container), 'zehn');
    await until(() => button(app.container, 'Jahr 2025 abschließen').hasAttribute('disabled'));
    expect(app.text()).toContain(de.closing.close.whyBankInvalid);
    await type(statement(app.container), '1000,00');
    await until(() => app.text().includes(de.closing.bank.match));
    expect(statement(app.container).getAttribute('aria-invalid')).toBeNull();
    expect(closes()).toHaveLength(0);
  });

  it('closes after the dialog with its consequences: one POST, then the proof and a message', async () => {
    const app = await open();
    await type(statement(app.container), '1000');
    await click(button(app.container, 'Jahr 2025 abschließen'));
    const dialog = openDialog();
    const text = plain(dialog.textContent!);
    expect(text).toContain('Jahr 2025 abschließen?');
    expect(text).toContain('Im Jahr 2025 geht nicht mehr: buchen, stornieren, Kassen zählen');
    expect(text).toContain(t('closing.close.carry', { next: 2026 }));
    expect(text).toContain(t('closing.close.correct', { year: 2025 }));
    expect(text).toContain(de.closing.close.reopen);
    expect(closes()).toHaveLength(0);
    await click(button(dialog, 'Jahr 2025 abschließen'));
    await until(() => app.text().includes(t('closing.proof.title', { year: 2025 })));
    expect(closes()).toHaveLength(1);
    expect(closes()[0]!.body).toEqual({ confirm: true, checklist_sha256: 'sha-2025-0', bank: [{ account_id: 'acc-bank', statement_cents: 100000 }] });
    expect(app.text()).toContain(t('closing.close.done', { year: 2025, next: 2026 }));
    expect(app.container.querySelector('[role="status"]')!.textContent).toContain(t('closing.close.done', { year: 2025, next: 2026 }));
  });

  it('checklist_changed loads the checklist again and says so', async () => {
    const app = await open();
    await type(statement(app.container), '1000');
    server.checklistRevision = 1;
    await click(button(app.container, 'Jahr 2025 abschließen'));
    const gets = server.callsTo('GET', '/api/years/2025/closing').length;
    await click(button(openDialog(), 'Jahr 2025 abschließen'));
    await until(() => app.text().includes(de.error.code.checklist_changed));
    await until(() => server.callsTo('GET', '/api/years/2025/closing').length > gets);
    expect(document.querySelector('dialog[open]')).toBeNull();
    // A second try sends the new hash.
    await click(button(app.container, 'Jahr 2025 abschließen'));
    await click(button(openDialog(), 'Jahr 2025 abschließen'));
    await until(() => closes().length === 2 && app.text().includes(t('closing.close.done', { year: 2025, next: 2026 })));
    expect(closes()[1]!.body.checklist_sha256).toBe('sha-2025-1');
  });

  it('checklist_failed names the points, bank_mismatch the accounts', async () => {
    const app = await open();
    await type(statement(app.container), '1000');
    server.failNext('POST', /\/close$/, 409, 'checklist_failed', { keys: ['cash_counted', 'no_drafts'] });
    await click(button(app.container, 'Jahr 2025 abschließen'));
    await click(button(openDialog(), 'Jahr 2025 abschließen'));
    await until(() => plain(app.text()).includes('Nicht erfüllt: Jede Barkasse ist am 31.12. gezählt und Keine offenen Entwürfe aus dem Jahr.'));
    server.failNext('POST', /\/close$/, 409, 'bank_mismatch', { accounts: ['acc-bank'] });
    await click(button(app.container, 'Jahr 2025 abschließen'));
    await click(button(openDialog(), 'Jahr 2025 abschließen'));
    await until(() => plain(app.text()).includes('Der Kontoauszug passt nicht zum Buch bei: K1 · Girokonto.'));
  });

  it('checklist_failed at the ledger inbox says what to do there', async () => {
    const app = await open();
    await type(statement(app.container), '1000');
    server.failNext('POST', /\/close$/, 409, 'checklist_failed', { keys: ['inbox_clear'] });
    await click(button(app.container, 'Jahr 2025 abschließen'));
    await click(button(openDialog(), 'Jahr 2025 abschließen'));
    await until(() => app.container.querySelector('[role="alert"]') !== null);
    expect(plain(app.container.querySelector('[role="alert"]')!.textContent!)).toBe(
      'Abschließen geht noch nicht. Nicht erfüllt: Keine offenen Einträge im Eingangskorb aus dem Jahr. ' +
        'Entscheide zuerst über die offenen Einträge aus 2025 im Eingangskorb: buchen, verknüpfen oder mit Grund ignorieren. Danach lässt sich das Jahr abschließen.',
    );
  });
});

describe('the printout of an open year', () => {
  it('has neither the club line nor the line to sign', async () => {
    server.clubName = 'TSV Musterstadt e. V.';
    const app = await open();
    // The button needs the rights from /api/me, which also brings the name of the club.
    await until(() => queryButton(app.container, 'Jahr 2025 abschließen') !== null);
    expect(app.container.querySelector('[data-print-club]')).toBeNull();
    expect(app.container.querySelector('[data-print-sign]')).toBeNull();
  });
});

describe('a closed year', () => {
  beforeEach(() => {
    server.closeYear(2025);
  });

  it('shows the proof of every closing and prints it without menu and buttons', async () => {
    server.closings.push({ ...server.closings[0]!, id: 'cl-2', closed_at: '2027-02-01T10:00:00Z', entry_count: 7 });
    const print = vi.fn();
    vi.stubGlobal('print', print);
    const app = await open();
    const proof = app.container.querySelector('[data-print-closing]')!;
    expect(proof.querySelectorAll('article')).toHaveLength(2);
    const text = plain(proof.textContent!);
    for (const want of ['Abschluss 1 vom', 'Abschluss 2 vom', 'Kettenkopf', 'ab'.repeat(32), 'Buchungen', 'Zählungen', 'K1 · Girokonto', 'B1 · Barkasse', 'Bestätigter Kontoauszug', '1.000,00 €', de.closing.proof.valid, de.closing.proof.replaced, de.closing.proof.explain]) {
      expect(text, want).toContain(want);
    }
    expect(app.container.querySelector('a[href="/overview?year=2025"]')).not.toBeNull();
    const printButton = button(app.container, 'Drucken');
    expect(printButton.closest('.print\\:hidden')).not.toBeNull();
    expect(app.container.querySelector('#closing-reopen')!.closest('section')!.className).toContain('print:hidden');
    await click(printButton);
    expect(print).toHaveBeenCalledTimes(1);
  });

  it('carries the time of printing on paper only and no help link', async () => {
    vi.useFakeTimers({ toFake: ['Date'] });
    try {
      vi.setSystemTime(new Date('2026-03-01T08:00:00Z'));
      const app = await open();
      await until(() => app.container.querySelector('a[href*="/hilfe/"]') !== null);
      for (const a of app.container.querySelectorAll('a[href*="/hilfe/"]')) expect(a.className, a.getAttribute('href')!).toContain('print:hidden');
      const printed = app.container.querySelector('[data-printed-at]')!;
      expect(printed.className).toContain('hidden print:block');
      const at = (d: string) => t('closing.proof.printedAt', { at: new Intl.DateTimeFormat('de', { dateStyle: 'medium', timeStyle: 'short' }).format(new Date(d)) });
      expect(plain(printed.textContent!)).toBe(plain(at('2026-03-01T08:00:00Z')));
      vi.setSystemTime(new Date('2026-03-02T09:30:00Z'));
      act(() => {
        window.dispatchEvent(new Event('beforeprint'));
      });
      expect(plain(printed.textContent!)).toBe(plain(at('2026-03-02T09:30:00Z')));
    } finally {
      vi.useRealTimers();
    }
  });

  it('heads the sheet with the name of the club above the page heading, on paper only', async () => {
    server.clubName = 'TSV <Muster> & "Co"';
    const app = await open();
    await until(() => app.container.querySelector('[data-print-club]') !== null);
    const club = app.container.querySelector('[data-print-club]')!;
    const heading = app.container.querySelector('h1')!;
    expect(heading.textContent).toBe(t('closing.titleYear', { year: 2025 }));
    expect(club.textContent).toBe('TSV <Muster> & "Co"');
    expect(club.children).toHaveLength(0);
    expect(club.classList.contains('break-words')).toBe(true);
    expect(club.classList.contains('font-semibold')).toBe(true);
    expect(club.className).toContain('hidden');
    expect(club.className).toContain('print:block');
    expect(club.compareDocumentPosition(heading) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(app.container.querySelectorAll('[data-print-club]')).toHaveLength(1);
  });

  it('loads the closing of the year exactly once', async () => {
    server.clubName = 'TSV Musterstadt e. V.';
    const app = await open();
    // By then /api/me has answered too: a second load would follow on it.
    await until(() => app.container.querySelector('[data-print-club]') !== null && queryButton(app.container, 'Wiederöffnen beantragen') !== null);
    expect(server.callsTo('GET', '/api/years/2025/closing')).toHaveLength(1);
  });

  it('prints no club line when the core gives no name', async () => {
    server.clubName = '';
    const app = await open();
    // The proof needs the rights from /api/me: by then the name would be there.
    await until(() => app.container.querySelector('[data-printed-at]') !== null && queryButton(app.container, 'Wiederöffnen beantragen') !== null);
    expect(app.container.querySelector('[data-print-club]')).toBeNull();
  });

  it('has one empty line to sign below the proof of every closing, on paper only', async () => {
    server.closings.push({ ...server.closings[0]!, id: 'cl-2', closed_at: '2027-02-01T10:00:00Z', entry_count: 7 });
    const app = await open();
    const proof = app.container.querySelector('[data-print-closing]')!;
    expect(proof.querySelectorAll('article')).toHaveLength(2);
    const signs = app.container.querySelectorAll('[data-print-sign]');
    expect(signs).toHaveLength(1);
    const sign = signs[0]!;
    expect(proof.contains(sign)).toBe(true);
    expect(sign.classList.contains('hidden')).toBe(true);
    expect(sign.classList.contains('print:flex')).toBe(true);
    expect([...sign.children].map((p) => p.textContent)).toEqual([de.closing.proof.signPlace, de.closing.proof.sign]);
    expect(sign.previousElementSibling!.textContent).toBe(de.closing.proof.explain);
    expect(sign.nextElementSibling).toBeNull();
  });

  it('asks to reopen with the reason and the last closing; an empty or too long reason stays here', async () => {
    const app = await open();
    expect(app.container.querySelector('a[href$="/hilfe/finanzen-abschluss#wiederoeffnen"]')).not.toBeNull();
    await click(button(app.container, 'Wiederöffnen beantragen'));
    const dialog = openDialog();
    expect(dialog.textContent).toContain(de.closing.reopen.reasonHint);
    // A click focuses the button in a browser; the focus then goes to the field that says what is wrong.
    dialog.querySelector<HTMLElement>('button[type="submit"]')!.focus();
    await submit(dialog, 'Antrag stellen');
    expect(dialog.textContent).toContain(de.closing.reopen.reasonMissing);
    // The focus goes to the field that says what is wrong.
    await until(() => document.activeElement === field(dialog, 'Grund'));
    expect(field(dialog, 'Grund').getAttribute('aria-invalid')).toBe('true');
    await type(field(dialog, 'Grund'), 'x'.repeat(141));
    expect(dialog.textContent).toContain('141 von 140 Zeichen');
    await submit(dialog, 'Antrag stellen');
    expect(dialog.textContent).toContain('Höchstens 140 Zeichen.');
    expect(server.callsTo('POST', /reopenings$/)).toHaveLength(0);
    await type(field(dialog, 'Grund'), '  Beleg der Hallenmiete fehlt  ');
    await submit(dialog, 'Antrag stellen');
    await until(() => app.text().includes(de.closing.reopen.requested));
    expect(server.callsTo('POST', '/api/years/2025/reopenings')).toEqual([
      { method: 'POST', path: '/api/years/2025/reopenings', body: { confirm: true, reason: 'Beleg der Hallenmiete fehlt', closing_id: server.closings[0]!.id } },
    ]);
    // The own request: withdraw only, never confirm.
    await until(() => app.text().includes(de.closing.reopen.pendingTitle));
    expect(app.text()).toContain('Beleg der Hallenmiete fehlt');
    expect(app.text()).toContain(de.closing.reopen.blocked.pending);
    expect(queryButton(app.container, 'Bestätigen')).toBeUndefined();
    expect(queryButton(app.container, 'Wiederöffnen beantragen')).toBeUndefined();
    await click(button(app.container, 'Zurückziehen'));
    const go = await clickThenHold(button(openDialog(), 'Zurückziehen'));
    await until(() => app.text().includes(t('closing.reopen.withdrawDone', { year: 2025 })));
    // The reload is still under way and the button still there: the focus waits for it.
    go();
    expect(server.reopenings[0]!.state).toBe('WITHDRAWN');
    await until(() => app.text().includes(de.closing.reopen.history));
    expect(app.text()).toContain('zurückgezogen');
    // The button is gone with the request: the focus goes to the heading, not to body.
    await until(() => document.activeElement?.id === 'closing-reopen');
  });

  for (const right of [RIGHT_CLOSE, RIGHT_CONFIRM]) {
    it(`another account with ${right} confirms after the dialog with its consequences`, async () => {
      server.rights = [RIGHT_READ, right];
      const r = server.addReopening({ year: 2025 });
      const app = await open();
      await until(() => app.text().includes(de.closing.reopen.pendingTitle));
      expect(queryButton(app.container, 'Zurückziehen')).toBeUndefined();
      expect(queryButton(app.container, 'Ablehnen')).toBeDefined();
      await click(button(app.container, 'Bestätigen'));
      const dialog = openDialog();
      expect(dialog.textContent).toContain('Wiederöffnen von 2025 bestätigen?');
      for (const key of ['confirmOpen', 'confirmProof', 'confirmCarry', 'confirmAudit']) {
        expect(plain(dialog.textContent!)).toContain(t(`closing.reopen.${key}`, { year: 2025, next: 2026 }));
      }
      const go = await clickThenHold(button(dialog, 'Wiederöffnen'));
      await until(() => app.text().includes(t('closing.reopen.confirmDone', { year: 2025 })));
      go();
      expect(server.callsTo('POST', `/api/reopenings/${r.id}/confirm`)).toEqual([{ method: 'POST', path: `/api/reopenings/${r.id}/confirm`, body: { confirm: true } }]);
      await until(() => app.text().includes(de.closing.checks.title));
      // The year is open and the part to reopen gone: the page heading takes the focus.
      await until(() => document.activeElement?.tagName === 'H1');
      expect(document.activeElement).not.toBe(document.body);
    });
  }

  it('confirming over a slow network, the focus goes to the heading of the page once the part is gone', async () => {
    // The accounts answer later than the checklist: the part to reopen is gone before restore comes.
    server.delay('GET', /^\/api\/accounts/, 60);
    server.rights = [RIGHT_READ, RIGHT_CONFIRM];
    server.addReopening({ year: 2025 });
    const app = await open();
    await until(() => app.text().includes(de.closing.reopen.pendingTitle));
    await click(button(app.container, 'Bestätigen'));
    const go = button(openDialog(), 'Wiederöffnen');
    await act(async () => {
      go.focus();
      go.click();
    });
    await until(() => app.text().includes(de.closing.checks.title));
    await until(() => document.activeElement?.tagName === 'H1');
    expect(document.activeElement!.textContent).toBe(app.container.querySelector('#main h1')!.textContent);
  });

  it('another account declines', async () => {
    const r = server.addReopening({ year: 2025 });
    const app = await open();
    await until(() => app.text().includes(de.closing.reopen.pendingTitle));
    await click(button(app.container, 'Ablehnen'));
    const go = await clickThenHold(button(openDialog(), 'Ablehnen'));
    await until(() => app.text().includes(t('closing.reopen.declineDone', { year: 2025 })));
    go();
    expect(server.callsTo('POST', `/api/reopenings/${r.id}/cancel`)).toHaveLength(1);
    expect(server.reopenings[0]!.state).toBe('DECLINED');
    await until(() => document.activeElement?.id === 'closing-reopen');
  });

  it('a reader sees the request but no button', async () => {
    server.rights = [RIGHT_READ];
    server.addReopening({ year: 2025 });
    const app = await open();
    await until(() => app.text().includes(de.closing.reopen.pendingTitle));
    expect(app.text()).toContain(de.closing.reopen.othersDecide);
    for (const name of ['Bestätigen', 'Ablehnen', 'Zurückziehen', 'Wiederöffnen beantragen']) expect(queryButton(app.container, name)).toBeUndefined();
  });

  it.each([
    ['audited', de.closing.reopen.blocked.audited, null],
    ['next_year_closed', t('closing.reopen.blocked.next_year_closed', { next: 2026 }), '/closing?year=2026'],
  ] as const)('reopen_blocked %s says why, without the request button', async (blocked, text, link) => {
    server.closingOverride = { 2025: { reopen_blocked: blocked } };
    const app = await open();
    await until(() => plain(app.text()).includes(plain(text)));
    expect(queryButton(app.container, 'Wiederöffnen beantragen')).toBeUndefined();
    if (link) expect(app.container.querySelector(`a[href="${link}"]`)?.textContent).toBe('Jahresabschluss 2026 öffnen');
  });

  // AK 6: a text of its own for each refusal of a decision.
  it.each(['same_person', 'expired', 'reopening_closed', 'audited'])('%s has a text of its own', async (code) => {
    server.addReopening({ year: 2025 });
    const app = await open();
    await until(() => app.text().includes(de.closing.reopen.pendingTitle));
    server.failNext('POST', /\/confirm$/, code === 'same_person' ? 403 : 409, code);
    await click(button(app.container, 'Bestätigen'));
    await click(button(openDialog(), 'Wiederöffnen'));
    const want = (de.error.code as Record<string, string>)[code]!;
    await until(() => app.text().includes(want));
    expect(want).not.toBe(de.error.conflict);
  });

  it('never keeps the reason in the browser', async () => {
    server.addReopening({ year: 2025, reason: 'Kassenwart Max Mustermann vertippt' });
    const app = await open();
    await until(() => app.text().includes('Max Mustermann'));
    expect(JSON.stringify({ ...window.sessionStorage, ...window.localStorage })).not.toContain('Mustermann');
  });
});

describe('links and access', () => {
  it('the overview and the years of the setup lead to the closing; the menu keeps "Übersicht"', async () => {
    const app = await renderApp({ path: '/overview?year=2025' });
    await until(() => app.container.querySelector('a[href="/closing?year=2025"]') !== null);
    await click(app.container.querySelector('a[href="/closing?year=2025"]'));
    await until(() => app.text().includes(de.closing.checks.title));
    expect(app.path()).toBe('/closing?year=2025');
    const current = [...app.container.querySelectorAll('vos-nav a')].find((a) => a.getAttribute('aria-current') === 'page');
    expect(current?.textContent).toBe('Übersicht');

    server.rights = [...server.rights, RIGHT_SETUP];
    const settings = await renderApp({ path: '/settings' });
    await until(() => settings.container.querySelector('a[href="/closing?year=2026"]') !== null);
    expect(settings.container.querySelector('a[href="/closing?year=2025"]')?.getAttribute('aria-label')).toBe('Jahresabschluss 2025');
  });

  it('without ?year the oldest open year that is over', async () => {
    // 2025 and 2026 are open; from 2026 on, 2025 is over and comes first.
    const app = await renderApp({ path: '/closing' });
    await until(() => app.text().includes(t('closing.titleYear', { year: 2025 })));
    expect(server.callsTo('GET', '/api/years/2025/closing')).toHaveLength(1);
  });

  it('a sub cash box sees neither link nor page', async () => {
    server.rights = [RIGHT_SUB_CASH];
    server.subCash = ['acc-cash'];
    const app = await renderApp({ path: '/closing?year=2025' });
    await until(() => app.text().includes(de.subCash.noAccess));
    expect(server.calls.filter((c) => c.path.includes('/closing'))).toEqual([]);
    expect(controls(app.container).some((c) => c.includes('Jahresabschluss'))).toBe(false);
  });

  for (const wide of [false, true]) {
    it(`a carried opening balance says so and opens no dialog (${wide ? 'table' : 'cards'})`, async () => {
      setWide(wide);
      server.rights = [...server.rights, RIGHT_SETUP];
      server.accounts[0]!.opening_carried = true;
      const app = await renderApp({ path: '/accounts?year=2026' });
      await until(() => app.text().includes('übernommen aus dem Abschluss 2025, bleibt'));
      expect(app.text()).not.toContain('gebucht, Anfangsbestand bleibt');
      expect(app.text()).toContain('Der Anfangsbestand 2026 von K1 ist aus dem Abschluss 2025 übernommen und bleibt.');
      expect(queryButton(app.container, 'Anfangsbestand von K1 für 2026 setzen')).toBeUndefined();
      expect(queryButton(app.container, 'Anfangsbestand von B1 für 2026 setzen')).toBeDefined();
    });
  }
});

describe('texts', () => {
  const NEW = [
    'checklist_failed',
    'checklist_changed',
    'bank_mismatch',
    'opening_carried',
    'year_open',
    'audited',
    'next_year_closed',
    'reopening_pending',
    'closing_changed',
    'reopening_closed',
    'expired',
    'same_person',
    'draft_open',
    'draft_closed',
    'facts_changed',
    'already_signed',
    'auditor_is_bookkeeper',
  ];
  it.each(NEW)('%s does not fall back to the general conflict', (code) => {
    expect(errorKey(new ApiError(409, code))).toBe(`error.code.${code}`);
    for (const locale of [de, en]) expect((locale.error.code as Record<string, string>)[code]).not.toBe(locale.error.conflict);
  });

  it('invalid has a text for the reason, year_closed names counting, drafts and the opening balance', () => {
    expect(errorKey(new ApiError(400, 'invalid'), 'reopen')).toBe('error.code.invalid_reopen');
    expect(de.error.code.year_closed).toMatch(/gezählt.*Entwürfe.*Anfangsbestand/);
    expect(en.error.code.year_closed).toMatch(/counted.*drafts.*opening balance/);
  });

  it('every key, lock, state and block has a text in de and en', () => {
    for (const lng of ['de', 'en'] as const) {
      const i18n = createI18n(lng, { fallbackLng: false });
      const all = [
        ...CHECK_KEYS.flatMap((k) =>
          k === 'inbox_clear'
            ? [
                'title',
                'fail_one',
                'fail_other',
                'action',
                'actionNew_one',
                'actionNew_other',
                'actionConflicts_one',
                'actionConflicts_other',
                'hint',
                'help',
                'disturbed_one',
                'disturbed_other',
                'closeFailed',
              ].map((x) => `closing.check.${k}.${x}`)
            : [`closing.check.${k}.title`, `closing.check.${k}.fail`],
        ),
        ...['entries', 'reversals', 'counts', 'drafts', 'openings'].map((l) => `closing.lock.${l}`),
        ...['PENDING', 'CONFIRMED', 'DECLINED', 'WITHDRAWN', 'EXPIRED'].map((s) => `closing.reopen.stateName.${s}`),
        ...['audited', 'next_year_closed', 'pending', 'year_open'].map((b) => `closing.reopen.blocked.${b}`),
        ...['beitraege', 'spenden'].map((m) => `inbox.knownSource.${m}`),
      ];
      for (const key of all) expect(i18n.exists(key), `${lng} ${key}`).toBe(true);
    }
  });
});

describe('closing with four eyes (F4d-ii)', () => {
  it('the dialog asks for the closing; 202 says it waits, links to the approvals and the year stays open', async () => {
    server.settings.four_eyes = true;
    const app = await open();
    await type(statement(app.container), '1000');
    await click(button(app.container, 'Jahr 2025 abschließen'));
    const dialog = openDialog();
    expect(dialog.textContent).toContain('Wer die Funktion für Benachrichtigungen hat, bekommt eine Nachricht.');
    expect(dialog.textContent).not.toContain('Sag ihr Bescheid');
    expect(dialog.textContent).toContain('ziehe den Antrag zurück und stelle ihn neu');
    await click(button(dialog, 'Abschluss 2025 beantragen'));
    await until(() => app.container.querySelector('[role="status"]')!.textContent!.includes('Abschluss 2025 beantragt – wartet auf Freigabe'));
    // It waits: an hourglass, not the tick of something done.
    const message = app.container.querySelector('[role="status"]')!;
    expect(message.querySelector('svg.lucide-hourglass')).not.toBeNull();
    expect(message.querySelector('svg.lucide-circle-check')).toBeNull();
    expect(message.textContent).toContain('ziehe den Antrag zurück und stelle ihn neu');
    expect(message.textContent).toContain('Wer die Funktion für Benachrichtigungen hat, bekommt eine Nachricht.');
    expect(closes()).toHaveLength(1);
    expect(server.years.find((y) => y.year === 2025)!.state).toBe('OPEN');
    expect(button(app.container, 'Zu den Freigaben').getAttribute('href')).toBe('/approvals');
    expect(app.text()).toContain(de.closing.checks.title);
    // A second request names the waiting one.
    await click(button(app.container, 'Jahr 2025 abschließen'));
    await click(button(openDialog(), 'Abschluss 2025 beantragen'));
    await until(() => app.text().includes(de.error.code.approval_pending_closeYear));
  });

  it.each([
    ['without a message to the role', false, null],
    ['the core did not take this one', true, false],
  ] as const)('%s: "Sag ihr Bescheid" where it follows', async (_, notice, notified) => {
    server.settings.four_eyes = true;
    server.approvalNotice = notice;
    server.notified = notified;
    const app = await open();
    await type(statement(app.container), '1000');
    await click(button(app.container, 'Jahr 2025 abschließen'));
    const dialog = openDialog();
    // The question follows approval_notice, the message notified.
    expect(dialog.textContent).toContain(notice ? 'bekommt eine Nachricht.' : 'Sag ihr Bescheid – sie bekommt keine Nachricht.');
    await click(button(dialog, 'Abschluss 2025 beantragen'));
    await until(() => app.container.querySelector('[role="status"]')!.textContent!.includes('Abschluss 2025 beantragt – wartet auf Freigabe'));
    const message = app.container.querySelector('[role="status"]')!.textContent!;
    expect(message).toContain('Sag ihr Bescheid – sie bekommt keine Nachricht.');
    expect(message).not.toContain('bekommt eine Nachricht.');
  });
});
