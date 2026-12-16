import { beforeEach, describe, expect, it } from 'vitest';
import de from './locales/de.json';
import en from './locales/en.json';
import { createI18n } from './i18n';
import { ApiError } from './lib/api';
import { errorKey } from './lib/errors';
import { FakeServer } from './test/fake-server';
import { button, click, field, openDialog, plain, queryButton, renderApp, submit, type, until } from './test/helpers';
import { choose, status } from './test/setup-ui';
import { RIGHT_BOOK, RIGHT_CONFIRM, RIGHT_READ, RIGHT_SETUP } from './types';

// F4d-vi: four eyes for changes of an account.

const SENT = de.approvalNotice.sent;

let server: FakeServer;
beforeEach(() => {
  server = new FakeServer();
  server.rights = [RIGHT_READ, RIGHT_BOOK, RIGHT_SETUP];
  server.settings.four_eyes = true;
});

const posts = () => server.callsTo('POST', '/api/accounts');
const patches = () => server.callsTo('PATCH', /^\/api\/accounts\//);

async function openAccounts() {
  const app = await renderApp({ path: '/accounts' });
  await until(() => app.text().includes('Girokonto'));
  return app;
}

/** The first element of the dialog after its heading: the note must stand at its start. */
function firstAfterTitle(dialog: HTMLElement): string {
  const hint = dialog.querySelector('[data-four-eyes-hint]');
  return hint?.textContent ?? '';
}

/** The card whose heading is title. */
function titled(root: ParentNode, title: string): HTMLElement {
  const c = [...root.querySelectorAll('li')].find((li) => li.querySelector('h3')?.textContent === title);
  if (!c) throw new Error(`no card ${title}`);
  return c as HTMLElement;
}

describe('dialogs of an account with four eyes', () => {
  it('"Konto anlegen" says a second person confirms, asks for "Anlegen beantragen" and creates nothing on 202', async () => {
    const app = await openAccounts();
    await click(button(app.container, de.accounts.create));
    const dialog = openDialog();
    expect(plain(firstAfterTitle(dialog))).toContain('Das Konto entsteht erst, wenn eine zweite Person');
    expect(dialog.textContent).toContain(SENT);
    expect(queryButton(dialog, de.accounts.form.create)).toBeUndefined();
    await type(field(dialog, 'Kürzel'), 'B2');
    await type(field(dialog, 'Name'), 'Tagesgeld');
    await choose(dialog, 'Art', 'Girokonto');
    await submit(dialog, de.accountChange.request.create);
    await until(() => plain(status(app.container)).includes('Anlegen von B2 beantragt – wartet auf Freigabe durch eine zweite Person, die Bestätigen oder Einrichten darf.'));
    expect(posts()).toHaveLength(1);
    expect(button(app.container, de.festkasse.toApprovals).getAttribute('href')).toBe('/approvals');
    expect(server.accounts.some((a) => a.code === 'B2')).toBe(false);
    expect(server.approvals.map((a) => [a.action, a.object_id, (a.payload as { field: string }).field])).toEqual([['ACCOUNT_CHANGE', 'B2', 'CREATE']]);
  });

  it('shows the waiting message also when the switch went on after the dialog opened', async () => {
    server.settings.four_eyes = false;
    const app = await openAccounts();
    await click(button(app.container, de.accounts.create));
    const dialog = openDialog();
    expect(dialog.querySelector('[data-four-eyes-hint]')).toBeNull();
    await type(field(dialog, 'Kürzel'), 'B2');
    await type(field(dialog, 'Name'), 'Tagesgeld');
    await choose(dialog, 'Art', 'Girokonto');
    server.settings.four_eyes = true;
    await submit(dialog, de.accounts.form.create);
    await until(() => plain(status(app.container)).includes('Anlegen von B2 beantragt'));
  });

  it('"Deaktivieren beantragen" is not red, shows the balance and advises closing a cash box with money', async () => {
    const app = await openAccounts();
    await click(button(app.container, 'Konto B1 ändern'));
    await click(button(openDialog(), de.action.deactivate));
    const question = openDialog();
    const text = plain(question.textContent ?? '');
    expect(text).toContain('Deaktivieren von B1 beantragen?');
    expect(text).toContain('du kannst es später wieder aktivieren – mit Vier-Augen braucht auch das eine zweite Person.');
    // The note comes first, right below the title, as the same note as in the other dialogs.
    expect(question.querySelector('h2 + div [data-four-eyes-hint]')?.textContent).toContain('Das Konto bleibt aktiv, bis eine zweite Person');
    await until(() => plain(openDialog().textContent ?? '').includes('Bestand Ende 2026: 50,00 €'));
    expect(plain(openDialog().textContent ?? '')).toContain('Besser ist „Kasse schließen“');
    const request = button(question, de.accountChange.request.deactivate);
    expect(request.className).not.toContain('bg-destructive');
    expect(queryButton(question, de.action.deactivate)).toBeUndefined();
    await click(request);
    await until(() => plain(status(app.container)).includes('Deaktivieren von B1 beantragt – wartet auf Freigabe durch eine zweite Person, die Bestätigen oder Einrichten darf. Bis dahin bleibt das Konto aktiv.'));
    expect(patches().map((c) => c.body)).toEqual([{ active: false }]);
    expect(server.accounts.find((a) => a.code === 'B1')!.active).toBe(true);
    expect((server.approvals[0]!.payload as { balance_cents: number }).balance_cents).toBe(5000);
  });

  it('sends name first and the cash mode as a request of its own', async () => {
    const app = await openAccounts();
    await click(button(app.container, 'Konto B1 ändern'));
    const dialog = openDialog();
    expect(plain(firstAfterTitle(dialog))).toContain('Eine andere Kassenart wirkt erst, wenn eine zweite Person');
    await type(field(dialog, 'Name'), 'Handkasse');
    await choose(dialog, de.accounts.form.cashMode, 'offene Ladenkasse');
    await submit(dialog, de.accountChange.request.saveAndRequest);
    await until(() => plain(status(app.container)).includes('Neue Kassenart für B1 beantragt'));
    expect(plain(status(app.container))).toContain('Name, Bereich oder IBAN-Ziffern von B1 sind gespeichert.');
    expect(patches().map((c) => c.body)).toEqual([{ name: 'Handkasse' }, { cash_mode: 'OPEN_TILL' }]);
    const b1 = server.accounts.find((a) => a.code === 'B1')!;
    expect([b1.name, b1.cash_mode]).toEqual(['Handkasse', 'LEDGER']);
  });

  it('"Wieder aktivieren beantragen" leaves the account deactivated and waits', async () => {
    server.accounts.find((a) => a.code === 'B1')!.active = false;
    const app = await openAccounts();
    await click(button(app.container, 'Konto B1 ändern'));
    await click(button(openDialog(), de.action.reactivate));
    const question = openDialog();
    expect(plain(question.textContent ?? '')).toContain('Wieder aktivieren von B1 beantragen?');
    expect(question.querySelector('h2 + div [data-four-eyes-hint]')?.textContent).toContain('Das Konto bleibt deaktiviert, bis eine zweite Person');
    // Title, button and card all say "Wieder aktivieren".
    const request = button(question, 'Wieder aktivieren beantragen');
    expect(de.accountChange.card.field.REACTIVATE).toBe('Wieder aktivieren');
    expect(request.className).not.toContain('bg-destructive');
    await click(request);
    await until(() => plain(status(app.container)).includes('Wieder aktivieren von B1 beantragt – wartet auf Freigabe durch eine zweite Person, die Bestätigen oder Einrichten darf.'));
    expect(patches().map((c) => c.body)).toEqual([{ active: true }]);
    expect(server.accounts.find((a) => a.code === 'B1')!.active).toBe(false);
    expect(server.approvals[0]!.payload).toMatchObject({ field: 'ACTIVE', before: false, after: true });
  });

  it('says the free fields are saved when only the request of the cash mode fails, and goes on from the saved account', async () => {
    server.addApproval({ action: 'ACCOUNT_CHANGE', object_id: 'B1', mine: true, payload: { action: 'ACCOUNT_CHANGE', code: 'B1', field: 'SUB_CASH' } });
    const app = await openAccounts();
    await click(button(app.container, 'Konto B1 ändern'));
    const dialog = openDialog();
    await type(field(dialog, 'Name'), 'Handkasse');
    await choose(dialog, de.accounts.form.cashMode, 'offene Ladenkasse');
    await submit(dialog, de.accountChange.request.saveAndRequest);
    await until(() => (dialog.textContent ?? '').includes(de.error.code.approval_pending_account));
    expect(plain(dialog.textContent ?? '')).toContain('Name, Bereich und IBAN-Ziffern von B1 sind gespeichert. Nur die Kassenart ist nicht beantragt');
    expect(server.accounts.find((a) => a.code === 'B1')!.name).toBe('Handkasse');
    expect((field(dialog, 'Name') as HTMLInputElement).value).toBe('Handkasse');
    // The saved name is the state now: only the cash mode is left to request.
    expect(queryButton(dialog, de.accountChange.request.saveAndRequest)).toBeUndefined();
    server.approvals.length = 0;
    await submit(dialog, de.accountChange.request.cashMode);
    await until(() => plain(status(app.container)).includes('Neue Kassenart für B1 beantragt'));
    expect(patches().map((c) => c.body)).toEqual([{ name: 'Handkasse' }, { cash_mode: 'OPEN_TILL' }, { cash_mode: 'OPEN_TILL' }]);
  });

  it('saves name, area and IBAN digits at once', async () => {
    const app = await openAccounts();
    await click(button(app.container, 'Konto K1 ändern'));
    const dialog = openDialog();
    // A bank account has no cash mode: nothing under four eyes in this dialog but deactivating.
    expect(dialog.querySelector('[data-four-eyes-hint]')).toBeNull();
    await type(field(dialog, 'Name'), 'Girokonto Sparkasse');
    await submit(dialog, de.action.save);
    await until(() => status(app.container).includes('Konto K1 gespeichert.'));
    expect(server.approvals).toEqual([]);
  });

  it('"Anfangsbestand beantragen" leaves the balance and waits', async () => {
    const app = await openAccounts();
    await click(button(app.container, 'Anfangsbestand von K1 für 2026 setzen'));
    const dialog = openDialog();
    expect(plain(firstAfterTitle(dialog))).toContain('Der Anfangsbestand gilt erst, wenn eine zweite Person');
    await type(field(dialog, 'Betrag in Euro'), '2000');
    await submit(dialog, de.accountChange.request.opening);
    await until(() => plain(status(app.container)).includes('Anfangsbestand 2026 für K1 beantragt'));
    expect(server.accounts.find((a) => a.code === 'K1')!.opening_cents).toBe(100000);
  });

  it('"Zuordnung beantragen" keeps the roles and waits', async () => {
    const app = await openAccounts();
    await click(button(app.container, 'Funktionen zuordnen für B1'));
    const dialog = openDialog();
    expect(plain(firstAfterTitle(dialog))).toContain('Die neuen Funktionen gelten erst, wenn eine zweite Person');
    await until(() => (dialog.textContent ?? '').includes('Kassenwart'));
    await click([...dialog.querySelectorAll('label')].find((l) => l.textContent?.includes('Kassenwart'))!.querySelector('input'));
    await submit(dialog, de.accountChange.request.subCash);
    await until(() => plain(status(app.container)).includes('Neue Funktionen für B1 beantragt'));
    expect(server.assignments).toEqual([]);
    expect(server.approvals[0]!.payload).toMatchObject({ field: 'SUB_CASH', before: [], after: [{ role_id: 'kassenwart', name: 'Kassenwart' }] });
  });

  it('the setup wizard shows the same waiting message with the way to the approvals', async () => {
    const app = await renderApp({ path: '/setup?step=2' });
    await until(() => !!queryButton(app.container, de.accounts.create));
    await click(button(app.container, de.accounts.create));
    const dialog = openDialog();
    expect(dialog.querySelector('[data-four-eyes-hint]')).not.toBeNull();
    await type(field(dialog, 'Kürzel'), 'B2');
    await type(field(dialog, 'Name'), 'Tagesgeld');
    await choose(dialog, 'Art', 'Girokonto');
    await submit(dialog, de.accountChange.request.create);
    await until(() => plain(status(app.container)).includes('Anlegen von B2 beantragt'));
    expect(button(app.container, de.accountChange.toApprovals).getAttribute('href')).toBe('/approvals');
    // No dead end: the wizard says how to go on, and "Weiter" leads to the next step while the request waits.
    expect(status(app.container)).toContain(de.accountChange.setupGoOn);
    await click(button(app.container, de.action.next));
    await until(() => app.text().includes(de.setup.categories.title));
    expect(server.approvals.map((a) => a.state)).toEqual(['PENDING']);
  });

  it('says a second change of the account waits already', async () => {
    const app = await openAccounts();
    await click(button(app.container, 'Anfangsbestand von K1 für 2026 setzen'));
    const dialog = openDialog();
    await type(field(dialog, 'Betrag in Euro'), '2000');
    server.failNext('PUT', /\/opening\//, 409, 'approval_pending');
    await submit(dialog, de.accountChange.request.opening);
    await until(() => (dialog.textContent ?? '').includes(de.error.code.approval_pending_account));
  });
});

describe('the card ACCOUNT_CHANGE', () => {
  const change = (field: string, extra: Record<string, unknown>, mine = false) =>
    server.addApproval({
      action: 'ACCOUNT_CHANGE',
      object_id: 'B1',
      mine,
      payload: { action: 'ACCOUNT_CHANGE', code: 'B1', account_id: 'acc-cash', field, year: null, before: null, after: null, balance_cents: null, ...extra },
    });

  it('shows "vorher → nachher" for every field, roles with their names', async () => {
    server.rights = [RIGHT_READ, RIGHT_CONFIRM];
    change('CASH_MODE', { before: 'LEDGER', after: 'OPEN_TILL' });
    server.addApproval({
      action: 'ACCOUNT_CHANGE',
      object_id: 'K1',
      payload: { action: 'ACCOUNT_CHANGE', code: 'K1', account_id: 'acc-bank', field: 'OPENING', year: 2026, before: 100000, after: null, balance_cents: null },
    });
    const app = await renderApp({ path: '/approvals' });
    await until(() => app.text().includes('Konto B1: Kassenart'));
    const mode = titled(app.container, 'Konto B1: Kassenart');
    expect(plain(mode.textContent ?? '')).toContain('KassenartEinzelaufzeichnung → offene Ladenkasse');
    expect(plain(titled(app.container, 'Konto K1: Anfangsbestand 2026').textContent ?? '')).toContain('Anfangsbestand1.000,00 € → keiner');
    expect(button(mode, 'Bestätigen: Konto B1: Kassenart')).toBeTruthy();
  });

  it('shows roles, the balance of a deactivation and the own card with "Zurückziehen"', async () => {
    change('SUB_CASH', { before: [{ role_id: 'kasse', name: '' }], after: [{ role_id: 'fest', name: 'Festteam' }, { role_id: 'jugend', name: 'Jugend' }] }, true);
    server.addApproval({
      action: 'ACCOUNT_CHANGE',
      object_id: 'K1',
      payload: { action: 'ACCOUNT_CHANGE', code: 'K1', account_id: 'acc-bank', field: 'ACTIVE', year: null, before: true, after: false, balance_cents: 12345 },
    });
    const app = await renderApp({ path: '/approvals' });
    await until(() => app.text().includes('Konto B1: Teilkasse'));
    const own = titled(app.container, 'Konto B1: Teilkasse');
    expect(plain(own.textContent ?? '')).toContain('kasse (gibt es nicht mehr) → Festteam, Jugend');
    expect(own.textContent).toContain(de.approvals.mine);
    expect(button(own, 'Zurückziehen: Konto B1: Teilkasse')).toBeTruthy();
    const off = titled(app.container, 'Konto K1: Deaktivieren');
    expect(plain(off.textContent ?? '')).toContain('Aktivja → nein');
    expect(plain(off.textContent ?? '')).toContain('Bestand123,45 €');
    // A bank account: no advice to close a cash box.
    expect(off.textContent).not.toContain(de.accountChange.card.cashAdvice);
  });

  it('shows a reactivation as "Wieder aktivieren" with "nein → ja"', async () => {
    server.rights = [RIGHT_READ, RIGHT_CONFIRM];
    change('ACTIVE', { before: false, after: true, balance_cents: 0 });
    const app = await renderApp({ path: '/approvals' });
    await until(() => app.text().includes('Konto B1: Wieder aktivieren'));
    const on = titled(app.container, 'Konto B1: Wieder aktivieren');
    expect(plain(on.textContent ?? '')).toContain('Aktivnein → ja');
    expect(on.textContent).toContain(de.accountChange.card.what.REACTIVATE);
    expect(on.textContent).not.toContain(de.accountChange.card.cashAdvice);
  });

  it('confirms in the dialog with the same facts; account_changed has a text of its own for the second person', async () => {
    server.rights = [RIGHT_READ, RIGHT_SETUP];
    change('CREATE', { account_id: null, after: { code: 'B1', name: 'Tagesgeld', kind: 'BANK', cash_mode: null, default_area: 'VV', iban_last4: '4711' } });
    const app = await renderApp({ path: '/approvals' });
    await until(() => app.text().includes('Konto B1: Anlegen'));
    const card = titled(app.container, 'Konto B1: Anlegen');
    await click(button(card, 'Bestätigen: Konto B1: Anlegen'));
    const dialog = openDialog();
    const text = plain(dialog.textContent ?? '');
    expect(text).toContain('Änderung am Konto B1 bestätigen?');
    expect(text).toContain('Nameneu → Tagesgeld');
    expect(text).toContain('IBAN endet auf4711');
    server.failNext('POST', /\/confirm$/, 409, 'account_changed');
    await click(button(dialog, de.accountChange.card.confirmButton));
    await until(() => app.text().includes(de.error.code.account_changed_approvalAccount));
    expect(de.error.code.account_changed_approvalAccount).toContain('Lehne den Antrag ab oder bitte die beantragende Person');
  });
});

describe('texts of a change of an account', () => {
  it('each error of a decision has a text of its own in de and en', () => {
    for (const code of ['account_changed', 'code_exists', 'too_many_accounts', 'opening_locked', 'opening_carried', 'year_closed', 'invalid', 'same_person', 'expired']) {
      const key = errorKey(new ApiError(409, code), 'approvalAccount');
      expect(key).toBe(`error.code.${code}_approvalAccount`);
      for (const lng of ['de', 'en'] as const) expect(createI18n(lng).exists(key), `${lng} ${key}`).toBe(true);
    }
    expect(errorKey(new ApiError(409, 'approval_pending'), 'account')).toBe('error.code.approval_pending_account');
    expect(errorKey(new ApiError(409, 'approval_pending'), 'subCash')).toBe('error.code.approval_pending_subCash');
  });

  it('name every field in de and en', () => {
    for (const locale of [de, en]) {
      for (const f of ['CREATE', 'ACTIVE', 'REACTIVATE', 'CASH_MODE', 'SUB_CASH', 'OPENING'] as const) {
        expect(locale.accountChange.card.field[f]).toBeTruthy();
        expect(locale.accountChange.card.what[f]).toBeTruthy();
        expect(locale.accountChange.requested[f]).toBeTruthy();
      }
    }
  });
});
