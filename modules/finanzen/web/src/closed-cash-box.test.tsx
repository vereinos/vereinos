import { afterEach, beforeEach, describe, expect, it } from 'vitest';
import helpDe from '../../../../docs/hilfe/de/finanzen-festkasse.md?raw';
import helpEn from '../../../../docs/hilfe/en/finanzen-festkasse.md?raw';
import de from './locales/de.json';
import en from './locales/en.json';
import { createI18n } from './i18n';
import { ApiError } from './lib/api';
import { errorKey } from './lib/errors';
import { cash, FakeServer } from './test/fake-server';
import { InboxFake, proposal, source } from './test/inbox-fake';
import { button, click, field, openDialog, queryButton, renderApp, submit, type, until } from './test/helpers';
import { setWide } from './test/setup';
import { RIGHT_BOOK, RIGHT_CLOSE, RIGHT_CONFIRM, RIGHT_READ, RIGHT_SETUP } from './types';

// F3a-v: nothing is booked on a closed cash box, a reversal neither. The
// cash book says so before the click, the errors say what to do, the
// checklist of the closing names a closed box that still has a balance.

let server: FakeServer;
beforeEach(() => {
  server = new FakeServer();
  server.rights = [RIGHT_READ, RIGHT_BOOK, RIGHT_CLOSE, RIGHT_SETUP];
  server.accounts.push(cash({ id: 'acc-fest', code: 'F1', name: 'Sommerfest', cash_mode: 'OPEN_TILL', active: false, opening_cents: null }));
});
afterEach(() => setWide(false));

/** The return of the closed box F1 to the bank: both halves, as the server lists them. */
function returned() {
  const out = server.addEntry({ account_id: 'acc-fest', kind: 'TRANSFER_OUT', text: 'Kassenbestand bei Schließung Sommerfest', transfer_pair_id: 'p-close', pair_account_id: 'acc-bank', lines: [] });
  const inn = server.addEntry({ account_id: 'acc-bank', kind: 'TRANSFER_IN', text: 'Kassenbestand bei Schließung Sommerfest', transfer_pair_id: 'p-close', pair_account_id: 'acc-fest', lines: [] });
  return { out, inn };
}

const note = (root: ParentNode) => root.querySelector<HTMLElement>('[data-closed-box]');

/** The toggle "Warum? Wie weiter?" of a note and the part it opens. */
function why(n: HTMLElement) {
  const toggle = n.querySelector<HTMLButtonElement>('button[aria-expanded]')!;
  const panel = n.ownerDocument.getElementById(toggle.getAttribute('aria-controls')!)!;
  return { toggle, panel };
}

/** Opens the note's "Warum? Wie weiter?" and returns the part it opened. */
async function expand(n: HTMLElement) {
  const { toggle, panel } = why(n);
  await click(toggle);
  await until(() => toggle.getAttribute('aria-expanded') === 'true');
  return panel;
}

describe('the cash book of the target', () => {
  for (const wide of [false, true]) {
    it.each(['de', 'en'] as const)(`(${wide ? 'table' : 'cards'}, %s) shows the note with the name, the accounts and the help, no "Stornieren"`, async (lang) => {
      setWide(wide);
      const t = createI18n(lang).t;
      const { inn } = returned();
      const other = server.addEntry({ account_id: 'acc-bank', text: 'Beitrag' });
      const app = await renderApp({ path: '/?account=acc-bank', language: lang });
      await until(() => !!queryButton(app.container, t('ledger.reverseLabel', { number: other.doc_no })));
      expect(queryButton(app.container, t('ledger.reverseLabel', { number: inn.doc_no }))).toBeUndefined();
      const n = note(app.container)!;
      expect(n.closest(wide ? 'tr' : 'li')!.textContent).toContain(inn.doc_no);
      // One line and a real toggle; the rest stays closed.
      expect(n.querySelector('p')!.textContent).toBe(t('ledger.reverseClosed', { name: 'Sommerfest' }));
      const { toggle, panel } = why(n);
      expect(toggle.textContent).toBe(t('ledger.reverseClosedWhy'));
      expect(toggle.getAttribute('aria-label')).toBe(t('ledger.reverseClosedWhyLabel', { number: inn.doc_no }));
      expect(toggle.getAttribute('aria-expanded')).toBe('false');
      expect(toggle.className).toContain('min-h-12');
      expect(panel.hidden).toBe(true);
      await expand(n);
      expect(panel.hidden).toBe(false);
      expect(panel.textContent).toContain(t('ledger.reverseClosedReason'));
      expect(panel.textContent).toContain(t('ledger.reverseClosedNext'));
      expect(panel.textContent).not.toContain(t('ledger.reverseClosedAsk'));
      const accounts = panel.querySelector<HTMLAnchorElement>('a[href="/accounts"]')!;
      expect(accounts.textContent).toBe(t('ledger.toAccounts'));
      expect(accounts.getAttribute('aria-label')).toBe(t('ledger.toAccountsLabel', { number: inn.doc_no }));
      const help = panel.querySelector<HTMLAnchorElement>('a[href$="/hilfe/finanzen-festkasse#storno"]')!;
      // Help with its words, never the symbol alone.
      expect(help.textContent).toBe(t('ledger.reverseClosedHelp'));
      expect(help.getAttribute('aria-label')).toBe(t('ledger.reverseClosedHelpLabel', { number: inn.doc_no }));
      expect(app.container.querySelectorAll('[data-closed-box]')).toHaveLength(1);
      await click(toggle);
      await until(() => toggle.getAttribute('aria-expanded') === 'false');
      expect(panel.hidden).toBe(true);
    });
  }

  it.each(['de', 'en'] as const)('with four eyes says a second person confirms the reactivation and the reversal, with the right to read (%s)', async (lang) => {
    server.settings.four_eyes = true;
    const t = createI18n(lang).t;
    const { inn } = returned();
    const app = await renderApp({ path: '/?account=acc-bank', language: lang });
    await until(() => !!note(app.container));
    const panel = await expand(note(app.container)!);
    expect(panel.textContent).toContain(t('ledger.reverseClosedNextFourEyes'));
    expect(panel.textContent).not.toContain(t('ledger.reverseClosedNext'));
    // Both need a second person, who must also read the books (2026.11.72).
    expect(t('ledger.reverseClosedNextFourEyes')).toMatch(lang === 'de' ? /Aktivieren und auch das Storno/ : /reactivation and the reversal too/);
    expect(t('ledger.reverseClosedNextFourEyes')).toContain(lang === 'de' ? '„Kassenbuch, Konten und Auswertungen ansehen“' : '“View the cash book, accounts and reports”');
    expect(queryButton(app.container, t('ledger.reverseLabel', { number: inn.doc_no }))).toBeUndefined();
  });

  it('the right to read in the four-eyes text is the one the approvals name', () => {
    expect(de.ledger.reverseClosedNextFourEyes).toContain(de.settings.fourEyes.whoRead.match(/„[^“]+“/)![0]);
    expect(en.ledger.reverseClosedNextFourEyes).toContain(en.settings.fourEyes.whoRead.match(/“[^”]+”/)![0]);
  });

  it.each(['de', 'en'] as const)('without "Kasse einrichten" the note says who may and whom to ask, without the link (%s)', async (lang) => {
    server.rights = [RIGHT_READ, RIGHT_BOOK];
    const t = createI18n(lang).t;
    returned();
    const app = await renderApp({ path: '/?account=acc-bank', language: lang });
    await until(() => !!note(app.container));
    const panel = await expand(note(app.container)!);
    expect(panel.textContent).toContain(`${t('ledger.reverseClosedNext')} ${t('ledger.reverseClosedAsk')}`);
    expect(panel.querySelector('a[href="/accounts"]')).toBeNull();
  });

  it('whom to ask is the sentence of the other pages', () => {
    expect(de.ledger.setUpOther.endsWith(` ${de.ledger.reverseClosedAsk}`)).toBe(true);
    expect(en.ledger.setUpOther.endsWith(` ${en.ledger.reverseClosedAsk}`)).toBe(true);
  });

  it('an active box keeps "Stornieren"', async () => {
    server.accounts.find((a) => a.id === 'acc-fest')!.active = true;
    const { inn } = returned();
    const app = await renderApp({ path: '/?account=acc-bank' });
    await until(() => !!queryButton(app.container, `Buchung ${inn.doc_no} stornieren`));
    expect(note(app.container)).toBeNull();
  });
});

describe('the errors', () => {
  it.each([
    ['reverse', 'cash_box_closed'],
    ['approval', 'cash_box_closed_approval'],
    ['inbox', 'cash_box_closed_inbox'],
  ])('in the context %s the text %s in de and en', (context, key) => {
    expect(errorKey(new ApiError(409, 'cash_box_closed'), context)).toBe(`error.code.${key}`);
    for (const lng of ['de', 'en'] as const) expect(createI18n(lng).exists(`error.code.${key}`)).toBe(true);
  });

  it('the dialog of the cash book shows the text and stays open', async () => {
    // The box was closed after the page loaded: the server answers 409.
    const e = server.addEntry({ account_id: 'acc-bank', text: 'Beitrag' });
    const app = await renderApp({ path: '/?account=acc-bank' });
    await until(() => app.text().includes('Beitrag'));
    await click(button(app.container, `Buchung ${e.doc_no} stornieren`));
    const dialog = openDialog();
    server.failNext('POST', /\/reverse$/, 409, 'cash_box_closed');
    await type(field(dialog, 'Grund'), 'Fehler');
    await submit(dialog, 'Stornieren');
    await until(() => !!dialog.querySelector('[role="alert"]'));
    expect(dialog.querySelector('[role="alert"]')!.textContent).toContain(de.error.code.cash_box_closed);
    expect(server.entries.some((x) => x.reverses_id === e.id)).toBe(false);
  });

  it('the guided reversal of the ledger inbox shows the same text; the proposal stays open', async () => {
    const t = createI18n('de').t;
    const inbox = new InboxFake(server);
    inbox.sources = [source()];
    const e = server.addEntry({ account_id: 'acc-bank', booked_on: '2026-11-20', amount_cents: 5000, text: 'Sammelbox früher' });
    inbox.items = [proposal(13, {}, { reverse: { entry_id: e.id, reversed_by_id: null, approval_id: null, approval_pending: false } })];
    const app = await renderApp({ path: '/inbox/13' });
    await until(() => app.text().includes(t('inbox.entry.data')));
    const step = () => app.container.querySelector<HTMLElement>('[data-inbox-step="1"]')!;
    await click(button(step(), t('inbox.steps.reverse')));
    const dialog = openDialog();
    server.failNext('POST', /\/reverse$/, 409, 'cash_box_closed');
    await submit(dialog, t('reverse.submit'));
    await until(() => !!dialog.querySelector('[role="alert"]'));
    // It says the proposal stays open.
    expect(dialog.querySelector('[role="alert"]')!.textContent).toContain(de.error.code.cash_box_closed_inbox);
    expect(de.error.code.cash_box_closed_inbox).toContain('Vorschlag bleibt');
    expect(en.error.code.cash_box_closed_inbox).toContain('proposal stays open');
    expect(step().getAttribute('data-state')).toBe('open');
    expect(inbox.items[0]!.state).toBe('NEW');
  });

  it('confirming an approval shows the text of the approval; it stays open', async () => {
    server.rights = [RIGHT_READ, RIGHT_CONFIRM];
    const e = server.addEntry({ account_id: 'acc-bank', text: 'Beitrag' });
    server.addApproval({ object_id: e.id, payload: { action: 'REVERSE', entry_id: e.id, booked_on: '2026-11-24', reason: 'Doppelt' } });
    const app = await renderApp({ path: '/approvals' });
    await until(() => !!queryButton(app.container, `Bestätigen: Storno von ${e.doc_no}`));
    server.failNext('POST', /\/confirm$/, 409, 'cash_box_closed');
    await click(button(app.container, `Bestätigen: Storno von ${e.doc_no}`));
    await click(button(openDialog(), 'Storno buchen'));
    await until(() => app.text().includes(de.error.code.cash_box_closed_approval) || document.body.textContent!.includes(de.error.code.cash_box_closed_approval));
    expect(server.approvals[0]!.state).toBe('PENDING');
  });

  it('no text speaks of "inaktiv" or a lock, in de or en', () => {
    const texts = (l: typeof de) =>
      JSON.stringify([
        l.error.code.cash_box_closed,
        l.error.code.cash_box_closed_approval,
        l.error.code.cash_box_closed_inbox,
        l.ledger.reverseClosed,
        l.ledger.reverseClosedWhy,
        l.ledger.reverseClosedReason,
        l.ledger.reverseClosedNext,
        l.ledger.reverseClosedNextFourEyes,
        l.ledger.reverseClosedAsk,
        l.closing.check.cash_counted,
      ]);
    expect(texts(de)).not.toMatch(/inaktiv|Sperre|Trigger/i);
    expect(texts(en as typeof de)).not.toMatch(/inactive|lock|trigger/i);
  });
});

describe('the checklist of the closing', () => {
  const card = (root: HTMLElement) => root.querySelector<HTMLElement>('[data-check="cash_counted"]')!;
  async function open() {
    server.failing = { 2025: { cash_counted: ['acc-fest', 'acc-cash'] } };
    const app = await renderApp({ path: '/closing?year=2025' });
    await until(() => !!app.container.querySelector('[data-check="cash_counted"]'));
    return app;
  }

  it.each(['de', 'en'] as const)('names a closed box with a balance and the way, with a link to the accounts (%s)', async (lang) => {
    server.failing = { 2025: { cash_counted: ['acc-fest', 'acc-cash'] } };
    const t = createI18n(lang).t;
    const app = await renderApp({ path: '/closing?year=2025', language: lang });
    await until(() => !!app.container.querySelector('[data-check="cash_counted"]'));
    const c = card(app.container);
    expect(c.textContent).toContain(t('closing.check.cash_counted.closed', { account: 'F1 · Sommerfest', year: 2025 }));
    expect(c.querySelector('a[href="/accounts"]')!.textContent).toBe(t('closing.check.cash_counted.toAccounts'));
    // The open box is counted, the closed one not: no dead end.
    const counts = [...c.querySelectorAll<HTMLAnchorElement>('a[href^="/count"]')].map((a) => a.getAttribute('href'));
    expect(counts).toEqual(['/count?account=acc-cash']);
    // The point still keeps the closing back.
    expect(button(app.container, t('closing.close.button', { year: 2025 }))).toHaveProperty('disabled', true);
  });

  it('without "Kasse einrichten" it says who may instead of the link', async () => {
    server.rights = [RIGHT_READ, RIGHT_BOOK, RIGHT_CLOSE];
    const app = await open();
    expect(card(app.container).textContent).toContain(`${de.closing.check.cash_counted.closedWho} ${de.ledger.reverseClosedAsk}`);
    expect(card(app.container).querySelector('a[href="/accounts"]')).toBeNull();
  });
});

describe('the help', () => {
  it.each([
    ['de', helpDe, 'Nach dem Schließen stornieren'],
    ['en', helpEn, 'Reversing after closing'],
  ])('in %s has the section storno in at most 60 lines', (_, help, title) => {
    expect(help.trimEnd().split('\n').length).toBeLessThanOrEqual(60);
    expect(help).toContain(`## ${title} {#storno}`);
  });

  it.each([
    ['de', helpDe, '(dort als „deaktiviert“ gekennzeichnet) → **Wieder aktivieren**', 'bestätigt auch das Storno eine zweite Person', '„Kassenbuch, Konten und Auswertungen ansehen“'],
    ['en', helpEn, '(marked “deactivated” there) → **Reactivate**', 'a second person confirms the reversal too', '“View the cash book, accounts and reports”'],
  ])('in %s names "deactivated", both approvals under four eyes and the right to read', (_, help, deactivated, both, read) => {
    const storno = help.slice(help.indexOf('{#storno}'), help.indexOf('{#naechstes-fest}'));
    expect(storno).toContain(deactivated);
    expect(storno).toContain(both);
    expect(storno).toContain(read);
    expect(storno).toContain('/hilfe/finanzen-vier-augen#wer-entscheidet');
  });
});
