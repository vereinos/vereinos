import { describe, expect, it } from 'vitest';
import helpDe from '../../../../docs/hilfe/de/finanzen-freigaben.md?raw';
import helpEn from '../../../../docs/hilfe/en/finanzen-freigaben.md?raw';
import { createI18n } from './i18n';
import { ApiError } from './lib/api';
import { errorKey } from './lib/errors';
import { daysLeft, DONE_STEP } from './pages/approvals';
import { FakeServer } from './test/fake-server';
import { button, click, controls, field, openDialog, plain, queryButton, renderApp, submit, type, until } from './test/helpers';
import { settle, status } from './test/setup-ui';
import { RIGHT_AUDIT, RIGHT_BOOK, RIGHT_CLOSE, RIGHT_CONFIRM, RIGHT_READ, RIGHT_SETUP, RIGHT_SUB_CASH } from './types';

/** The two sentences who learns of a waiting approval (F4d-v): with a message, and without. */
const SENT = 'Wer die Funktion für Benachrichtigungen hat, bekommt eine Nachricht.';
const TELL = 'Sag ihr Bescheid – sie bekommt keine Nachricht.';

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

  /** Ticks "Ich habe verstanden" in the open dialog and switches on. */
  async function switchOn() {
    const dialog = openDialog();
    expect((button(dialog, 'Vier-Augen-Prinzip einschalten') as HTMLButtonElement).disabled).toBe(true);
    await click(dialog.querySelector<HTMLInputElement>('input[type="checkbox"]')!);
    await click(button(dialog, 'Vier-Augen-Prinzip einschalten'));
  }

  it('switches on and off after a question, changing only four_eyes; the warning always stands', async () => {
    const s = setupServer();
    s.settings.notify_role = 'kassenwart';
    const app = await renderApp({ path: '/settings' });
    await until(() => !!app.container.querySelector('#four-eyes-title'));
    const box = app.container.querySelector<HTMLElement>('section[aria-labelledby="four-eyes-title"]')!;
    const warning = 'Allein kannst du es danach nicht mehr ausschalten.';
    expect(box.textContent).toContain('Zustand: ausgeschaltet');
    expect(box.textContent).toContain(warning);
    expect(box.textContent).toContain('„Buchen“ allein reicht nur für Stornos.');
    expect(box.textContent).toContain('Verwaltung → Funktionen');
    expect(box.textContent).toContain('Verwaltung → Personen');
    expect(box.querySelector('a[href$="/hilfe/rollen"]')?.textContent).toBe('Hilfe: Funktionen');
    // Who confirms what, as a list.
    expect([...box.querySelectorAll('dl > div')].map((d) => plain(d.textContent!))).toEqual([
      'Storno:„Buchen“ oder „Bestätigen“',
      'Jahresabschluss:„Abschließen“ oder „Bestätigen“',
      'Festkasse öffnen oder schließen:„Bestätigen“ oder „Einrichten“ und „Buchen“',
      'Kontoänderungen:„Bestätigen“ oder „Einrichten“',
      'Zählung mit Differenz:„Buchen“ oder „Bestätigen“',
      'Funktion für Benachrichtigungen:„Bestätigen“ oder „Einrichten“',
      'Ausschalten:„Bestätigen“ oder „Einrichten“',
    ]);
    expect(box.textContent).toContain('Gewöhnliche Buchungen und Zählungen ohne Differenz sind davon nicht betroffen.');
    const turnOn = button(box, 'Einschalten');
    await click(turnOn);
    let dialog = openDialog();
    expect(dialog.textContent).toContain('Vier-Augen-Prinzip einschalten?');
    // The dialog says the consequence itself: nobody switches off alone, and how a second account gets the right.
    expect(dialog.textContent).toContain('Danach kann niemand es allein wieder ausschalten, auch du nicht.');
    expect(dialog.textContent).toContain('Verwaltung → Funktionen');
    expect(dialog.querySelector('a[href$="/hilfe/rollen"]')).not.toBeNull();
    expect((button(dialog, 'Vier-Augen-Prinzip einschalten') as HTMLButtonElement).disabled).toBe(true);
    await click(button(dialog, 'Abbrechen'));
    await settle();
    expect(puts(s)).toEqual([]);
    expect(document.activeElement).toBe(turnOn);
    await click(turnOn);
    await switchOn();
    await until(() => status(app.container).includes('Vier-Augen-Prinzip eingeschaltet.'));
    expect(puts(s).map((c) => c.body)).toEqual([{ small_business: true, notify_role: 'kassenwart', four_eyes: true }]);
    await until(() => box.textContent!.includes('Zustand: eingeschaltet'));
    expect(box.textContent).toContain(warning);
    await settle();
    expect(document.activeElement).toBe(turnOn);
    await click(button(box, 'Ausschalten'));
    dialog = openDialog();
    expect(dialog.textContent).toContain('Ausschalten beantragen?');
    expect(dialog.textContent).toContain('Offene Freigaben bleiben bestehen');
    expect(dialog.textContent).toContain('Prüfprotokoll');
    expect(dialog.textContent).toContain(SENT);
    expect(dialog.textContent).not.toContain('Sag ihr Bescheid');
    expect(dialog.querySelector('input[type="checkbox"]')).toBeNull();
    await click(button(dialog, 'Ausschalten beantragen'));
    // 202: switching off waits for a second person; the card says so instead of the button.
    await until(() => status(app.container).includes('Ausschalten beantragt – wartet auf Freigabe'));
    expect(status(app.container)).toContain(SENT);
    expect(app.container.querySelector('[role="status"] svg.lucide-hourglass')).not.toBeNull();
    expect(puts(s).at(-1)!.body).toEqual({ small_business: true, notify_role: 'kassenwart', four_eyes: false });
    expect(s.settings.four_eyes).toBe(true);
    expect(s.settings.notify_role).toBe('kassenwart');
    await until(() => box.textContent!.includes('Bis dahin bleibt es eingeschaltet.'));
    expect(box.textContent).toContain('Zustand: eingeschaltet');
    expect(queryButton(box, 'Ausschalten')).toBeUndefined();
    expect(box.querySelector('a[href="/approvals"]')?.textContent).toBe('Zu den Freigaben');
  });

  it('without a message to the role the card, the question and the answer say "Sag ihr Bescheid"', async () => {
    const s = setupServer();
    s.settings.four_eyes = true;
    s.approvalNotice = false;
    const app = await renderApp({ path: '/settings' });
    await until(() => !!app.container.querySelector('#four-eyes-title'));
    const box = app.container.querySelector<HTMLElement>('section[aria-labelledby="four-eyes-title"]')!;
    await until(() => box.textContent!.includes(TELL));
    expect(box.textContent).not.toContain(SENT);
    await click(button(box, 'Ausschalten'));
    expect(openDialog().textContent).toContain(TELL);
    await click(button(openDialog(), 'Ausschalten beantragen'));
    await until(() => status(app.container).includes('Ausschalten beantragt – wartet auf Freigabe'));
    expect(status(app.container)).toContain(TELL);
    await until(() => box.textContent!.includes('Bis dahin bleibt es eingeschaltet.'));
    expect(box.textContent).not.toContain(SENT);
  });

  it('the answer follows notified: the core did not take this one', async () => {
    const s = setupServer();
    s.settings.four_eyes = true;
    s.notified = false;
    const app = await renderApp({ path: '/settings' });
    await until(() => !!app.container.querySelector('#four-eyes-title'));
    const box = app.container.querySelector<HTMLElement>('section[aria-labelledby="four-eyes-title"]')!;
    await click(button(box, 'Ausschalten'));
    expect(openDialog().textContent).toContain(SENT);
    await click(button(openDialog(), 'Ausschalten beantragen'));
    await until(() => status(app.container).includes('Ausschalten beantragt – wartet auf Freigabe'));
    expect(status(app.container)).toContain(TELL);
    expect(status(app.container)).not.toContain(SENT);
  });

  it('a new question starts unticked', async () => {
    setupServer();
    const app = await renderApp({ path: '/settings' });
    await until(() => !!app.container.querySelector('#four-eyes-title'));
    await click(button(app.container, 'Einschalten'));
    await click(openDialog().querySelector<HTMLInputElement>('input[type="checkbox"]')!);
    expect((button(openDialog(), 'Vier-Augen-Prinzip einschalten') as HTMLButtonElement).disabled).toBe(false);
    await click(button(openDialog(), 'Abbrechen'));
    await settle();
    await click(button(app.container, 'Einschalten'));
    expect(openDialog().querySelector<HTMLInputElement>('input[type="checkbox"]')!.checked).toBe(false);
    expect((button(openDialog(), 'Vier-Augen-Prinzip einschalten') as HTMLButtonElement).disabled).toBe(true);
  });

  it('an open FOUR_EYES_OFF shows the hint on top instead of the button; a second request is answered with its text', async () => {
    const s = setupServer();
    s.settings.four_eyes = true;
    s.addApproval({ action: 'FOUR_EYES_OFF', object_id: 'settings', payload: { action: 'FOUR_EYES_OFF' } });
    const app = await renderApp({ path: '/settings' });
    await until(() => !!app.container.querySelector('#four-eyes-title'));
    const box = app.container.querySelector<HTMLElement>('section[aria-labelledby="four-eyes-title"]')!;
    await until(() => box.textContent!.includes('Ausschalten beantragt – wartet auf Freigabe'));
    expect(box.textContent).toContain(SENT);
    expect(box.textContent).not.toContain('Sag ihr Bescheid');
    expect(queryButton(box, 'Ausschalten')).toBeUndefined();
    expect(box.textContent).not.toContain('Ausschalten geht jederzeit');
    const text = box.textContent!;
    expect(text.indexOf('Ausschalten beantragt')).toBeLessThan(text.indexOf('Allein kannst du es danach nicht mehr ausschalten.'));
    expect(errorKey(new ApiError(409, 'approval_pending'), 'fourEyes')).toBe('error.code.approval_pending_fourEyes');
  });

  it('the default role goes as null, a failure stays in the dialog', async () => {
    const s = setupServer();
    const app = await renderApp({ path: '/settings' });
    await until(() => !!app.container.querySelector('#four-eyes-title'));
    s.failNext('PUT', /\/api\/settings$/, 503, 'core_unavailable');
    await click(button(app.container, 'Einschalten'));
    await switchOn();
    await until(() => !!openDialog().querySelector('[role="alert"]'));
    expect(openDialog().textContent).toContain('VereinOS antwortet gerade nicht');
    await click(button(openDialog(), 'Vier-Augen-Prinzip einschalten'));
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

  it('without a message to the role the dialog and the message say "Sag ihr Bescheid"', async () => {
    const s = new FakeServer();
    s.settings.four_eyes = true;
    s.approvalNotice = false;
    const { app, e, dialog } = await openReverse(s);
    expect(dialog.textContent).toContain(TELL);
    expect(dialog.textContent).not.toContain(SENT);
    await type(field(dialog, 'Grund'), 'Betrag falsch');
    await submit(dialog, 'Storno beantragen');
    await until(() => status(app.container).includes(`Storno von ${e.doc_no} beantragt. Es wartet auf Freigabe durch eine zweite Person. ${TELL}`));
  });

  it('the message follows notified, the dialog approval_notice', async () => {
    const s = new FakeServer();
    s.settings.four_eyes = true;
    s.notified = false;
    const { app, e, dialog } = await openReverse(s);
    expect(dialog.textContent).toContain(SENT);
    await type(field(dialog, 'Grund'), 'Betrag falsch');
    await submit(dialog, 'Storno beantragen');
    await until(() => status(app.container).includes(`Storno von ${e.doc_no} beantragt. Es wartet auf Freigabe durch eine zweite Person. ${TELL}`));
  });

  it('no text says "noch keine Nachricht" any more, in de or en', () => {
    for (const lng of ['de', 'en'] as const) {
      const all = JSON.stringify(createI18n(lng).getResourceBundle(lng, 'translation'));
      expect(all).not.toMatch(/noch keine Nachricht|no message yet|sagt ihr selbst Bescheid/);
      expect(createI18n(lng, { fallbackLng: false }).exists('approvalNotice.sent')).toBe(true);
      expect(createI18n(lng, { fallbackLng: false }).exists('approvalNotice.tell')).toBe(true);
    }
  });

  it('says a second person must confirm, requests and books nothing', async () => {
    const s = new FakeServer();
    s.settings.four_eyes = true;
    const { app, e, dialog } = await openReverse(s);
    expect(dialog.textContent).toContain('Eine zweite Person muss das Storno binnen 7 Tagen bestätigen');
    expect(dialog.textContent).toContain(SENT);
    expect(dialog.textContent).not.toContain('Sag ihr Bescheid');
    await type(field(dialog, 'Grund'), 'Betrag falsch');
    await submit(dialog, 'Storno beantragen');
    await until(() => status(app.container).includes(`Storno von ${e.doc_no} beantragt. Es wartet auf Freigabe durch eine zweite Person. ${SENT}`));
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
    for (const want of ['Wartet', 'K1 · Girokonto', '-25,00 €', '02.11.2026', 'Hallenmiete', 'Tag des Stornos24.11.2026', 'GrundDoppelt gebucht', 'Beantragt am', 'Läuft ab', ', noch 6 Tage']) {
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

  it('the own one without a message to the role: "Sag ihr Bescheid"', async () => {
    const s = new FakeServer();
    s.approvalNotice = false;
    const e = s.addEntry({ account_id: 'acc-bank', text: 'Beitrag' });
    s.addApproval({ object_id: e.id, mine: true });
    const app = await openApprovals();
    const c = card(app.container, e.doc_no);
    expect(c.textContent).toContain(`Du hast dieses Storno beantragt. Bestätigen muss eine andere Person. ${TELL}`);
    expect(c.textContent).not.toContain(SENT);
  });

  it('without a right that decides an approval and without a sub cash box: no access and no call', async () => {
    const s = new FakeServer();
    s.rights = [RIGHT_READ, RIGHT_AUDIT];
    const app = await renderApp({ path: '/approvals' });
    await until(() => app.text().includes('Kein Zugriff'));
    expect(app.text()).toContain('Freigaben sieht, wer das Recht „Buchen“, „Bestätigen“, „Abschließen“ oder „Einrichten“ hat');
    expect(approvalCalls(s)).toEqual([]);
  });

  it('the own one: no "Bestätigen", the sentence and "Zurückziehen"', async () => {
    const s = new FakeServer();
    const e = s.addEntry({ account_id: 'acc-bank', text: 'Beitrag' });
    s.addApproval({ object_id: e.id, mine: true });
    const app = await openApprovals();
    const c = card(app.container, e.doc_no);
    expect(c.textContent).toContain('Von dir beantragt');
    expect(c.textContent).toContain(`Du hast dieses Storno beantragt. Bestätigen muss eine andere Person. ${SENT}`);
    expect(c.textContent).not.toContain('Sag ihr Bescheid');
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

describe('approvals of switching off and of a closing (F4d-ii)', () => {
  /** The card whose heading is title. */
  function titled(root: ParentNode, title: string): HTMLElement {
    const c = [...root.querySelectorAll('li')].find((li) => li.querySelector('h3')?.textContent === title);
    if (!c) throw new Error(`no card ${title}`);
    return c as HTMLElement;
  }
  const closePayload = {
    action: 'CLOSE_YEAR',
    year: 2025,
    checklist_sha256: 'sha-2025-0',
    bank: [{ account_id: 'acc-bank', statement_cents: 100000 }],
    corrections: [{ account_id: 'acc-cash', area: '', reason: 'Zählfehler' }],
  };
  function withAll(s: FakeServer) {
    s.addApproval({ action: 'FOUR_EYES_OFF', object_id: 'settings', payload: { action: 'FOUR_EYES_OFF' } });
    s.addApproval({ action: 'CLOSE_YEAR', object_id: '2025', payload: closePayload });
    // The server shows an action it lets nobody decide only to the person who asked.
    s.addApproval({ action: 'OPEN_CASH', object_id: 'x', payload: { action: 'OPEN_CASH' }, mine: true });
  }

  it('each action has a card of its own and none loads an entry', async () => {
    const s = new FakeServer();
    s.rights = [RIGHT_READ, RIGHT_CONFIRM];
    withAll(s);
    const app = await openApprovals();
    const off = titled(app.container, 'Vier-Augen-Prinzip ausschalten');
    expect(off.textContent).toContain('Danach wirken Stornos, Jahresabschlüsse, das Öffnen und Schließen von Kassen und Änderungen an Konten wieder sofort');
    const close = plain(titled(app.container, 'Jahresabschluss 2025').textContent!);
    for (const want of ['Bestätigt wird: der Abschluss 2025', 'Geschäftsjahr2025', 'Kontoauszüge1', 'Übertragskorrekturen1', 'Läuft ab']) expect(close).toContain(want);
    const unknown = titled(app.container, 'Unbekannte Freigabe');
    expect(plain(unknown.textContent!)).toContain('ArtOPEN_CASH');
    expect(queryButton(unknown, 'Bestätigen')).toBeUndefined();
    expect(button(unknown, 'Zurückziehen: Unbekannte Freigabe')).toBeTruthy();
    expect(button(off, 'Bestätigen: Vier-Augen-Prinzip ausschalten').textContent).toBe('Bestätigen');
    expect(button(titled(app.container, 'Jahresabschluss 2025'), 'Ablehnen: Jahresabschluss 2025')).toBeTruthy();
    expect(s.callsTo('GET', /^\/api\/entries\//)).toEqual([]);
  });

  it.each<[string, string[], boolean, boolean]>([
    ['buchen alone', [RIGHT_READ, RIGHT_BOOK], false, false],
    ['einrichten alone', [RIGHT_READ, RIGHT_SETUP], true, false],
    ['abschliessen alone', [RIGHT_READ, RIGHT_CLOSE], false, true],
  ])('%s: buttons only where mayDecide allows', async (_, rights, off, close) => {
    const s = new FakeServer();
    s.rights = rights;
    s.addApproval({ action: 'FOUR_EYES_OFF', object_id: 'settings', payload: { action: 'FOUR_EYES_OFF' } });
    s.addApproval({ action: 'CLOSE_YEAR', object_id: '2025', payload: closePayload });
    const app = await openApprovals();
    const has = (title: string) => {
      const c = [...app.container.querySelectorAll('li')].find((li) => li.querySelector('h3')?.textContent === title);
      return c ? queryButton(c as HTMLElement, 'Bestätigen') !== undefined : false;
    };
    expect(has('Vier-Augen-Prinzip ausschalten')).toBe(off);
    expect(has('Jahresabschluss 2025')).toBe(close);
  });

  it('confirming switching off: the dialog says what happens, the switch goes off', async () => {
    const s = new FakeServer();
    s.rights = [RIGHT_READ, RIGHT_SETUP];
    s.settings.four_eyes = true;
    const a = s.addApproval({ action: 'FOUR_EYES_OFF', object_id: 'settings', payload: { action: 'FOUR_EYES_OFF' } });
    const app = await openApprovals();
    await click(button(titled(app.container, 'Vier-Augen-Prinzip ausschalten'), 'Bestätigen: Vier-Augen-Prinzip ausschalten'));
    const dialog = openDialog();
    expect(dialog.textContent).toContain('Ausschalten bestätigen?');
    await click(button(dialog, 'Ausschalten'));
    await until(() => status(app.container).includes('Ausschalten bestätigt.'));
    expect(s.callsTo('POST', `/api/approvals/${a.id}/confirm`)[0]!.body).toEqual({ confirm: true, payload_sha256: a.payload_sha256 });
    expect(s.settings.four_eyes).toBe(false);
  });

  it('a closing with a changed checklist stays open and says to request again', async () => {
    const s = new FakeServer();
    s.rights = [RIGHT_READ, RIGHT_CLOSE];
    const a = s.addApproval({ action: 'CLOSE_YEAR', object_id: '2025', payload: closePayload });
    s.checklistRevision = 1;
    const app = await openApprovals();
    await click(button(titled(app.container, 'Jahresabschluss 2025'), 'Bestätigen: Jahresabschluss 2025'));
    const dialog = openDialog();
    expect(plain(dialog.textContent!)).toContain('Kontoauszug K1 · Girokonto1.000,00 €');
    expect(dialog.textContent).toContain('Zählfehler');
    await click(button(dialog, 'Jahr abschließen'));
    await until(() => !!app.container.querySelector('[role="alert"]'));
    // The person seeing it did not ask, so cannot withdraw: decline and tell the one who asked.
    expect(app.container.querySelector('[role="alert"]')!.textContent).toContain('Lehne den Antrag ab und sag der Person, die ihn gestellt hat, Bescheid');
    expect(a.state).toBe('PENDING');
    s.checklistRevision = 0;
    await click(button(titled(app.container, 'Jahresabschluss 2025'), 'Bestätigen: Jahresabschluss 2025'));
    await click(button(openDialog(), 'Jahr abschließen'));
    await until(() => status(app.container).includes('Abschluss bestätigt. Das Jahr 2025 ist abgeschlossen.'));
  });

  it('the own ones: the sentence to tell the second person, and "Zurückziehen"', async () => {
    const s = new FakeServer();
    s.approvalNotice = false;
    s.addApproval({ action: 'FOUR_EYES_OFF', object_id: 'settings', payload: { action: 'FOUR_EYES_OFF' }, mine: true });
    s.addApproval({ action: 'CLOSE_YEAR', object_id: '2025', payload: closePayload, mine: true });
    const app = await openApprovals();
    for (const title of ['Vier-Augen-Prinzip ausschalten', 'Jahresabschluss 2025']) {
      const c = titled(app.container, title);
      expect(c.textContent).toContain(TELL);
      expect(c.textContent).not.toContain(SENT);
      expect(button(c, `Zurückziehen: ${title}`)).toBeTruthy();
      expect(queryButton(c, 'Bestätigen')).toBeUndefined();
    }
  });

  it.each([
    ['approvalClose', ['checklist_changed', 'checklist_failed', 'bank_mismatch', 'category_missing', 'year_closed', 'restore_unconfirmed', 'same_person', 'expired', 'forbidden', 'payload_mismatch']],
    ['approvalOff', ['same_person', 'expired', 'forbidden', 'payload_mismatch', 'approval_closed']],
  ] as const)('%s: every code has a text in de and en, none of a reversal', (context, codes) => {
    for (const code of codes) {
      const key = errorKey(new ApiError(409, code), context);
      for (const lng of ['de', 'en'] as const) {
        expect(createI18n(lng).exists(key), `${lng} ${key}`).toBe(true);
        expect(createI18n(lng).t(key, { keys: 'x', accounts: 'y' }), `${lng} ${key}`).not.toMatch(/Storno|reversal/);
      }
    }
  });
});
