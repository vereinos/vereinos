import { describe, expect, it } from 'vitest';
import helpDe from '../../../docs/hilfe/de/finanzen-freigaben.md?raw';
import helpEn from '../../../docs/hilfe/en/finanzen-freigaben.md?raw';
import { createI18n } from './i18n';
import { ApiError } from './lib/api';
import { errorKey } from './lib/errors';
import { daysLeft, DONE_STEP } from './pages/approvals';
import { FakeServer } from './test/fake-server';
import { button, click, controls, field, openDialog, plain, queryButton, renderApp, submit, type, until } from './test/helpers';
import { settle, status } from './test/setup-ui';
import { RIGHT_BOOK, RIGHT_CONFIRM, RIGHT_READ, RIGHT_SETUP, RIGHT_SUB_CASH } from './types';

const approvalCalls = (s: FakeServer) => s.callsTo('GET', /^\/api\/approvals/);

/** The card of the approval whose entry has this number. */
function card(root: ParentNode, number: string): HTMLElement {
  const c = [...root.querySelectorAll('li')].find((li) => li.querySelector('h3')?.textContent === `Storno von ${number}`);
  if (!c) throw new Error(`no card of ${number}`);
  return c as HTMLElement;
}

/** The section "Offen" or "Erledigt". */
function section(root: ParentNode, title: string): HTMLElement {
  const s = [...root.querySelectorAll('section')].find((x) => x.querySelector('h2')?.textContent === title);
  if (!s) throw new Error(`no section ${title}`);
  return s as HTMLElement;
}

async function openApprovals() {
  const app = await renderApp({ path: '/approvals' });
  await until(() => !!app.container.querySelector('#approvals-open') && !app.text().includes('Die Buchung wird geladen'));
  return app;
}

describe('the switch of four eyes', () => {
  function setupServer() {
    const s = new FakeServer();
    s.rights = [...s.rights, RIGHT_SETUP];
    return s;
  }
  const puts = (s: FakeServer) => s.callsTo('PUT', '/api/settings');

  it('switches on and off after a question, changing only four_eyes; the warning always stands', async () => {
    const s = setupServer();
    s.settings.notify_role = 'kassenwart';
    const app = await renderApp({ path: '/settings' });
    await until(() => !!app.container.querySelector('#four-eyes-title'));
    const box = app.container.querySelector<HTMLElement>('section[aria-labelledby="four-eyes-title"]')!;
    const warning = 'Schalte es nur ein, wenn mindestens eine zweite Person das Recht „Buchen“ oder „Bestätigen“ hat.';
    expect(box.textContent).toContain('Zustand: ausgeschaltet');
    expect(box.textContent).toContain(warning);
    const turnOn = button(box, 'Einschalten');
    await click(turnOn);
    let dialog = openDialog();
    expect(dialog.textContent).toContain('Vier-Augen-Prinzip einschalten?');
    await click(button(dialog, 'Abbrechen'));
    await settle();
    expect(puts(s)).toEqual([]);
    expect(document.activeElement).toBe(turnOn);
    await click(turnOn);
    await click(button(openDialog(), 'Einschalten'));
    await until(() => status(app.container).includes('Vier-Augen-Prinzip eingeschaltet.'));
    expect(puts(s).map((c) => c.body)).toEqual([{ small_business: true, notify_role: 'kassenwart', four_eyes: true }]);
    await until(() => box.textContent!.includes('Zustand: eingeschaltet'));
    expect(box.textContent).toContain(warning);
    await settle();
    expect(document.activeElement).toBe(turnOn);
    await click(button(box, 'Ausschalten'));
    dialog = openDialog();
    expect(dialog.textContent).toContain('Offene Freigaben bleiben bestehen');
    expect(dialog.textContent).toContain('Prüfprotokoll');
    await click(button(dialog, 'Ausschalten'));
    await until(() => status(app.container).includes('Vier-Augen-Prinzip ausgeschaltet.'));
    expect(puts(s).at(-1)!.body).toEqual({ small_business: true, notify_role: 'kassenwart', four_eyes: false });
    expect(s.settings.four_eyes).toBe(false);
    expect(s.settings.notify_role).toBe('kassenwart');
  });

  it('the default role goes as null, a failure stays in the dialog', async () => {
    const s = setupServer();
    const app = await renderApp({ path: '/settings' });
    await until(() => !!app.container.querySelector('#four-eyes-title'));
    s.failNext('PUT', /\/api\/settings$/, 503, 'core_unavailable');
    await click(button(app.container, 'Einschalten'));
    await click(button(openDialog(), 'Einschalten'));
    await until(() => !!openDialog().querySelector('[role="alert"]'));
    expect(openDialog().textContent).toContain('VereinOS antwortet gerade nicht');
    await click(button(openDialog(), 'Einschalten'));
    await until(() => status(app.container).includes('Vier-Augen-Prinzip eingeschaltet.'));
    expect(puts(s).at(-1)!.body).toEqual({ small_business: true, notify_role: null, four_eyes: true });
  });

  it('only with finanzen.einrichten', async () => {
    new FakeServer();
    const app = await renderApp({ path: '/settings' });
    await until(() => app.text().includes('Kein Zugriff'));
    expect(app.container.querySelector('#four-eyes-title')).toBeNull();
  });
});

describe('the reversal with four eyes', () => {
  async function openReverse(s: FakeServer) {
    const e = s.addEntry({ account_id: 'acc-bank', text: 'Beitrag' });
    const app = await renderApp();
    await until(() => app.text().includes('Beitrag'));
    await click(button(app.container, `Buchung ${e.doc_no} stornieren`));
    return { app, e, dialog: openDialog() };
  }

  it('says a second person must confirm, requests and books nothing', async () => {
    const s = new FakeServer();
    s.settings.four_eyes = true;
    const { app, e, dialog } = await openReverse(s);
    expect(dialog.textContent).toContain('Eine zweite Person muss das Storno binnen 7 Tagen bestätigen');
    expect(dialog.textContent).toContain('Sag ihr Bescheid – sie bekommt noch keine Nachricht.');
    await type(field(dialog, 'Grund'), 'Betrag falsch');
    await submit(dialog, 'Storno beantragen');
    await until(() => status(app.container).includes(`Storno von ${e.doc_no} beantragt. Es wartet auf Freigabe durch eine zweite Person. Sag ihr Bescheid – sie bekommt noch keine Nachricht.`));
    expect(button(app.container, 'Zu den Freigaben').getAttribute('href')).toBe('/approvals');
    expect(s.entries).toHaveLength(1);
    expect(s.approvals.map((a) => [a.object_id, a.state])).toEqual([[e.id, 'PENDING']]);
    await until(() => app.text().includes('Storno wartet auf Freigabe'));
    expect(queryButton(app.container, `Buchung ${e.doc_no} stornieren`)).toBeUndefined();
    expect(button(app.container, `Zur Freigabe von Buchung ${e.doc_no}`).getAttribute('href')).toBe('/approvals');
    expect(app.text()).not.toContain(`Storno von ${e.doc_no}K1`);
    // The message links to the approvals: no second line with the same link above it.
    expect(app.text()).not.toContain('1 Freigabe wartet');
    expect(controls(app.container).filter((x) => x === 'Zu den Freigaben')).toHaveLength(1);
    // Choosing another account drops the message, the count is back.
    await click(button(app.container, 'B1 · Barkasse'));
    await until(() => app.text().includes('1 Freigabe wartet auf eine zweite Person.'));
    expect(controls(app.container).filter((x) => x === 'Zu den Freigaben')).toHaveLength(1);
  });

  it('shows an approval also when the switch went on after the dialog opened', async () => {
    const s = new FakeServer();
    const { app, e, dialog } = await openReverse(s);
    expect(dialog.textContent).not.toContain('zweite Person');
    s.settings.four_eyes = true;
    await type(field(dialog, 'Grund'), 'Betrag falsch');
    await submit(dialog, 'Stornieren');
    await until(() => status(app.container).includes(`Storno von ${e.doc_no} beantragt.`));
    expect(s.entries).toHaveLength(1);
    expect(app.text()).not.toContain('Storniert:');
  });

  it('a second request says one is waiting', async () => {
    const s = new FakeServer();
    s.settings.four_eyes = true;
    const { dialog } = await openReverse(s);
    s.failNext('POST', /\/reverse$/, 409, 'approval_pending');
    await type(field(dialog, 'Grund'), 'Fehler');
    await submit(dialog, 'Storno beantragen');
    await until(() => !!dialog.querySelector('[role="alert"]'));
    expect(dialog.querySelector('[role="alert"]')!.textContent).toContain('wartet schon ein Storno auf Freigabe');
  });
});

describe('the cash book with approvals', () => {
  it('says how many wait and marks both halves of a transfer', async () => {
    const s = new FakeServer();
    const out = s.addEntry({ account_id: 'acc-bank', kind: 'TRANSFER_OUT', text: 'In die Kasse', transfer_pair_id: 'p1', lines: [] });
    const inn = s.addEntry({ account_id: 'acc-cash', kind: 'TRANSFER_IN', text: 'In die Kasse', transfer_pair_id: 'p1', lines: [] });
    const other = s.addEntry({ account_id: 'acc-bank', text: 'Beitrag' });
    s.addApproval({ object_id: out.id });
    s.addApproval({ object_id: other.id, state: 'DECLINED' });
    const app = await renderApp({ path: '/?account=acc-cash&year=2026' });
    await until(() => app.text().includes('In die Kasse') && app.text().includes('1 Freigabe wartet auf eine zweite Person.'));
    expect(button(app.container, 'Zu den Freigaben').getAttribute('href')).toBe('/approvals');
    expect(app.text()).toContain('Storno wartet auf Freigabe');
    expect(button(app.container, `Zur Freigabe von Buchung ${inn.doc_no}`)).toBeTruthy();
    expect(approvalCalls(s).map((c) => c.path)).toEqual(['/api/approvals?state=PENDING']);
    // The other half on K1 is the object itself.
    await click(button(app.container, 'K1 · Girokonto'));
    await until(() => app.text().includes('Beitrag'));
    expect(button(app.container, `Zur Freigabe von Buchung ${out.doc_no}`)).toBeTruthy();
    expect(button(app.container, `Buchung ${other.doc_no} stornieren`)).toBeTruthy();
  });

  it('without an open approval no line', async () => {
    const s = new FakeServer();
    s.addEntry({ account_id: 'acc-bank', text: 'Beitrag' });
    const app = await renderApp();
    await until(() => app.text().includes('Beitrag'));
    await until(() => approvalCalls(s).length === 1);
    expect(app.text()).not.toContain('warte');
    expect(queryButton(app.container, 'Zu den Freigaben')).toBeUndefined();
  });

  it('a sub cash box alone asks for approvals and sees its own one waiting', async () => {
    const s = new FakeServer();
    s.rights = [RIGHT_SUB_CASH];
    s.subCash = ['acc-cash'];
    const e = s.addEntry({ account_id: 'acc-cash', text: 'Kuchen' });
    s.addApproval({ object_id: e.id, mine: true });
    const app = await renderApp({ path: '/?account=acc-cash&year=2026' });
    await until(() => app.text().includes('Kuchen') && app.text().includes('Storno wartet auf Freigabe'));
    expect(approvalCalls(s).map((c) => c.path)).toEqual(['/api/approvals?state=PENDING']);
    expect(button(app.container, `Zur Freigabe von Buchung ${e.doc_no}`).getAttribute('href')).toBe('/approvals');
    expect(queryButton(app.container, `Buchung ${e.doc_no} stornieren`)).toBeUndefined();
  });

  it('only finanzen.lesen does not ask for approvals', async () => {
    const s = new FakeServer();
    s.rights = [RIGHT_READ];
    const e = s.addEntry({ account_id: 'acc-bank', text: 'Beitrag' });
    s.addApproval({ object_id: e.id });
    const app = await renderApp();
    await until(() => app.text().includes('Beitrag'));
    await settle();
    expect(approvalCalls(s)).toEqual([]);
    expect(app.text()).not.toContain('Freigabe');
  });
});

describe('the page of approvals', () => {
  it('shows open and done with the entry, reason, day, expiry and state in words', async () => {
    const s = new FakeServer();
    const e = s.addEntry({ account_id: 'acc-bank', kind: 'OUT', amount_cents: 2500, booked_on: '2026-11-02', text: 'Hallenmiete' });
    const d = s.addEntry({ account_id: 'acc-cash', text: 'Kuchen' });
    s.addApproval({ object_id: e.id, payload: { action: 'REVERSE', entry_id: e.id, booked_on: '2026-11-24', reason: 'Doppelt gebucht' } });
    s.addApproval({ object_id: d.id, state: 'WITHDRAWN', decided_at: '2026-11-24T12:00:00Z', mine: true });
    const app = await openApprovals();
    const open = card(section(app.container, 'Offen'), e.doc_no);
    const text = plain(open.textContent!);
    for (const want of ['Wartet', 'K1 · Girokonto', '-25,00 €', '02.11.2026', 'Hallenmiete', 'Tag des Stornos24.11.2026', 'GrundDoppelt gebucht', 'Beantragt am', 'Läuft ab am', '(noch 6 Tage)']) {
      expect(text).toContain(want);
    }
    expect(text).not.toContain('Von dir beantragt');
    const done = card(section(app.container, 'Erledigt'), d.doc_no);
    expect(done.textContent).toContain('Zurückgezogen');
    expect(done.textContent).toContain('Von dir beantragt');
    expect(done.textContent).toContain('Entschieden am');
    expect(controls(done)).not.toContain('Bestätigen');
    expect(app.container.querySelector('a[href$="/hilfe/finanzen-freigaben"]')).not.toBeNull();
  });

  it('shows the 20 newest done ones, then 20 more', async () => {
    const s = new FakeServer();
    const e = s.addEntry({ account_id: 'acc-bank', text: 'Beitrag' });
    for (let i = 0; i < DONE_STEP + 5; i++) s.addApproval({ object_id: e.id, state: 'DECLINED', decided_at: `2026-11-${String(i + 1).padStart(2, '0')}T10:00:00Z` });
    const app = await openApprovals();
    const done = section(app.container, 'Erledigt');
    expect(done.querySelectorAll('li')).toHaveLength(DONE_STEP);
    expect(done.textContent).toContain('20 von 25 erledigten Freigaben');
    expect(done.querySelector('li')!.textContent).toContain('25.11.2026');
    await click(button(done, 'Mehr anzeigen'));
    expect(done.querySelectorAll('li')).toHaveLength(25);
    expect(queryButton(done, 'Mehr anzeigen')).toBeUndefined();
    // One entry, one call: the cards share it.
    expect(s.callsTo('GET', `/api/entries/${e.id}`)).toHaveLength(1);
  });

  it('without book or confirm and without a sub cash box: no access and no call', async () => {
    const s = new FakeServer();
    s.rights = [RIGHT_READ, RIGHT_SETUP];
    const app = await renderApp({ path: '/approvals' });
    await until(() => app.text().includes('Kein Zugriff'));
    expect(app.text()).toContain('Freigaben sieht, wer das Recht „Buchen“ oder „Bestätigen“ hat');
    expect(approvalCalls(s)).toEqual([]);
  });

  it('the own one: no "Bestätigen", the sentence and "Zurückziehen"', async () => {
    const s = new FakeServer();
    const e = s.addEntry({ account_id: 'acc-bank', text: 'Beitrag' });
    s.addApproval({ object_id: e.id, mine: true });
    const app = await openApprovals();
    const c = card(app.container, e.doc_no);
    expect(c.textContent).toContain('Von dir beantragt');
    expect(c.textContent).toContain('Du hast dieses Storno beantragt. Bestätigen muss eine andere Person. Sag ihr Bescheid – sie bekommt noch keine Nachricht.');
    expect(queryButton(c, 'Bestätigen')).toBeUndefined();
    const withdraw = button(c, `Zurückziehen: Storno von ${e.doc_no}`);
    expect(withdraw.textContent).toBe('Zurückziehen');
    await click(withdraw);
    await click(button(openDialog(), 'Zurückziehen'));
    await until(() => status(app.container).includes('Antrag zurückgezogen.'));
    expect(s.callsTo('POST', /\/cancel$/).map((x) => x.body)).toEqual([{ confirm: true }]);
    await until(() => card(section(app.container, 'Erledigt'), e.doc_no).textContent!.includes('Zurückgezogen'));
    await settle();
    expect(document.activeElement).toBe(app.container.querySelector('#approvals-open'));
  });

  it('another one: "Bestätigen" sends the hash shown, then the reversal is booked', async () => {
    const s = new FakeServer();
    s.rights = [RIGHT_READ, RIGHT_CONFIRM];
    const e = s.addEntry({ account_id: 'acc-bank', text: 'Beitrag' });
    const a = s.addApproval({ object_id: e.id, payload: { action: 'REVERSE', entry_id: e.id, booked_on: '2026-11-24', reason: 'Doppelt' } });
    const app = await openApprovals();
    const confirm = button(card(app.container, e.doc_no), `Bestätigen: Storno von ${e.doc_no}`);
    expect(confirm.textContent).toBe('Bestätigen');
    expect(button(card(app.container, e.doc_no), `Ablehnen: Storno von ${e.doc_no}`).textContent).toBe('Ablehnen');
    await click(confirm);
    const dialog = openDialog();
    expect(dialog.textContent).toContain('Storno bestätigen?');
    expect(dialog.textContent).toContain('eine Gegenbuchung gebucht, die diese Buchung aufhebt');
    expect(plain(dialog.textContent!)).toMatch(/Gegenbuchung-\d/);
    for (const want of [`Beleg${e.doc_no}`, 'K1 · Girokonto', 'Beitrag', '24.11.2026', 'Doppelt']) expect(dialog.textContent).toContain(want);
    await click(button(dialog, 'Storno buchen'));
    await until(() => status(app.container).includes('Storno bestätigt und gebucht.'));
    expect(s.callsTo('POST', /\/confirm$/).map((x) => x.body)).toEqual([{ confirm: true, payload_sha256: a.payload_sha256 }]);
    expect(s.entries.find((x) => x.reverses_id === e.id)?.booked_on).toBe('2026-11-24');
    await until(() => card(section(app.container, 'Erledigt'), e.doc_no).textContent!.includes('Bestätigt'));
  });

  it('another one: "Ablehnen" declines', async () => {
    const s = new FakeServer();
    const e = s.addEntry({ account_id: 'acc-bank', text: 'Beitrag' });
    s.addApproval({ object_id: e.id });
    const app = await openApprovals();
    await click(button(card(app.container, e.doc_no), 'Ablehnen'));
    await click(button(openDialog(), 'Ablehnen'));
    await until(() => status(app.container).includes('Antrag abgelehnt.'));
    await until(() => card(section(app.container, 'Erledigt'), e.doc_no).textContent!.includes('Abgelehnt'));
    expect(s.entries).toHaveLength(1);
  });

  it('a sub cash box alone sees its own, without buttons at another one', async () => {
    const s = new FakeServer();
    s.rights = [RIGHT_SUB_CASH];
    s.subCash = ['acc-cash'];
    const mine = s.addEntry({ account_id: 'acc-cash', text: 'Kuchen' });
    const other = s.addEntry({ account_id: 'acc-cash', text: 'Kaffee' });
    const bank = s.addEntry({ account_id: 'acc-bank', text: 'Beitrag' });
    s.addApproval({ object_id: mine.id, mine: true });
    s.addApproval({ object_id: other.id });
    s.addApproval({ object_id: bank.id });
    const app = await openApprovals();
    expect(section(app.container, 'Offen').querySelectorAll('li')).toHaveLength(2);
    const c = card(app.container, other.doc_no);
    expect(controls(c).filter((x) => ['Bestätigen', 'Ablehnen', 'Zurückziehen'].includes(x))).toEqual([]);
    expect(c.textContent).toContain('Bestätigen oder ablehnen kann eine Person mit dem Recht „Buchen“ oder „Bestätigen“');
    expect(button(card(app.container, mine.doc_no), 'Zurückziehen')).toBeTruthy();
  });

  it.each(['payload_mismatch', 'approval_closed', 'expired', 'same_person', 'not_found'])('%s closes the dialog, loads anew and says so', async (code) => {
    const s = new FakeServer();
    const e = s.addEntry({ account_id: 'acc-bank', text: 'Beitrag' });
    s.addApproval({ object_id: e.id });
    const app = await openApprovals();
    const before = approvalCalls(s).length;
    s.failNext('POST', /\/confirm$/, code === 'same_person' ? 403 : code === 'not_found' ? 404 : 409, code);
    await click(button(card(app.container, e.doc_no), 'Bestätigen'));
    await click(button(openDialog(), 'Storno buchen'));
    await until(() => !!app.container.querySelector('main [role="alert"], [role="alert"]'));
    expect(() => openDialog()).toThrow();
    const alert = [...app.container.querySelectorAll('[role="alert"]')].map((x) => x.textContent).join(' ');
    expect(alert).toContain(createI18n('de').t(errorKey(new ApiError(409, code), 'approval')));
    await until(() => approvalCalls(s).length > before);
  });

  it('a reversal that fails at confirming leaves the approval open and names why', async () => {
    const s = new FakeServer();
    const e = s.addEntry({ account_id: 'acc-cash', kind: 'IN', text: 'Kuchen' });
    s.addApproval({ object_id: e.id });
    const app = await openApprovals();
    s.failNext('POST', /\/confirm$/, 409, 'cash_negative', { day: '2026-11-24' });
    await click(button(card(app.container, e.doc_no), 'Bestätigen'));
    await click(button(openDialog(), 'Storno buchen'));
    await until(() => !!app.container.querySelector('[role="alert"]'));
    const alert = app.container.querySelector('[role="alert"]')!.textContent!;
    expect(alert).toContain('Die Barkasse wäre am 24.11.2026 im Minus.');
    expect(alert).toContain('Die Freigabe bleibt offen');
    expect(card(section(app.container, 'Offen'), e.doc_no).textContent).toContain('Wartet');
  });

  it('a failure without answer stays in the dialog', async () => {
    const s = new FakeServer();
    const e = s.addEntry({ account_id: 'acc-bank', text: 'Beitrag' });
    s.addApproval({ object_id: e.id });
    const app = await openApprovals();
    s.failNext('POST', /\/cancel$/, 500);
    await click(button(card(app.container, e.doc_no), 'Ablehnen'));
    await click(button(openDialog(), 'Ablehnen'));
    await until(() => !!openDialog().querySelector('[role="alert"]'));
    expect(s.approvals[0]!.state).toBe('PENDING');
  });
});

describe('approvals: details', () => {
  it.each([
    ['2026-11-25', '2026-12-01T10:00:00Z', 6],
    ['2026-11-25', '2026-11-25T22:30:00Z', 0],
    // 23:30 UTC on the 25th is the 26th in Berlin.
    ['2026-11-25', '2026-11-25T23:30:00Z', 1],
    ['2026-11-25', 'nonsense', null],
  ])('daysLeft(%s, %s) = %s', (today, at, want) => {
    expect(daysLeft(today, at)).toBe(want);
  });

  it.each(['payload_mismatch', 'approval_pending', 'approval_closed', 'expired', 'same_person', 'not_found', 'year_closed', 'day_counted', 'cash_negative', 'restore_unconfirmed', 'already_reversed', 'invalid'])(
    '%s has a text of its own in the context approval in de and en',
    (code) => {
      const key = errorKey(new ApiError(409, code), 'approval');
      for (const lng of ['de', 'en'] as const) expect(createI18n(lng).exists(key), `${lng} ${key}`).toBe(true);
    },
  );

  it.each([
    ['de', helpDe],
    ['en', helpEn],
  ])('the help in %s has at most 60 lines and the sections the page links', (_, help) => {
    expect(help.trimEnd().split('\n').length).toBeLessThanOrEqual(60);
    for (const section of ['entscheiden', 'zustaende']) expect(help).toContain(`{#${section}}`);
  });

  it('a person with finanzen.buchen alone besides reading decides too', async () => {
    const s = new FakeServer();
    s.rights = [RIGHT_READ, RIGHT_BOOK];
    const e = s.addEntry({ account_id: 'acc-bank', text: 'Beitrag' });
    s.addApproval({ object_id: e.id });
    const app = await openApprovals();
    expect(controls(card(app.container, e.doc_no))).toEqual(expect.arrayContaining(['Bestätigen', 'Ablehnen']));
  });
});
