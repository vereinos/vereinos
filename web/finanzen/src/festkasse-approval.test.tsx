import { beforeEach, describe, expect, it } from 'vitest';
import de from './locales/de.json';
import { createI18n } from './i18n';
import { ApiError } from './lib/api';
import { forgetCount } from './lib/count';
import { errorKey } from './lib/errors';
import { FakeServer } from './test/fake-server';
import { button, click, controls, field, openDialog, plain, queryButton, renderApp, submit, type, until } from './test/helpers';
import { status } from './test/setup-ui';
import { RIGHT_BOOK, RIGHT_CLOSE, RIGHT_CONFIRM, RIGHT_READ, RIGHT_SETUP } from './types';

// F4d-viii: four eyes for opening and closing a cash box.

const SENT = de.approvalNotice.sent;

let server: FakeServer;
beforeEach(() => {
  forgetCount();
  server = new FakeServer();
  server.rights = [RIGHT_READ, RIGHT_BOOK, RIGHT_SETUP];
  server.settings.four_eyes = true;
});

const opens = () => server.callsTo('POST', '/api/festkassen');
const closes = () => server.callsTo('POST', /\/close$/);

/** The card whose heading is title. */
function titled(root: ParentNode, title: string): HTMLElement {
  const c = [...root.querySelectorAll('li')].find((li) => li.querySelector('h3')?.textContent === title);
  if (!c) throw new Error(`no card ${title}`);
  return c as HTMLElement;
}

async function openAccounts() {
  const app = await renderApp({ path: '/accounts' });
  await until(() => app.text().includes('Girokonto'));
  return app;
}

async function fillFest(dialog: HTMLElement) {
  await type(field(dialog, de.festkasse.name), 'Sommerfest');
  await type(field(dialog, de.festkasse.amount), '150');
}

describe('Festkasse öffnen with four eyes', () => {
  it('says a second person confirms, asks for "Öffnen beantragen" and opens nothing on 202', async () => {
    const app = await openAccounts();
    await click(button(app.container, de.festkasse.open));
    const dialog = openDialog();
    expect(plain(dialog.textContent ?? '')).toContain('Die Kasse wird erst angelegt und das Wechselgeld erst umgebucht, wenn eine zweite Person');
    expect(dialog.textContent).toContain(SENT);
    expect(queryButton(dialog, de.festkasse.submit)).toBeUndefined();
    await fillFest(dialog);
    await submit(dialog, de.festkasse.request);
    await until(() => plain(app.text()).includes('Öffnen der Festkasse F1 beantragt – wartet auf Freigabe durch eine zweite Person.'));
    expect(opens()).toHaveLength(1);
    expect(app.text()).toContain(SENT);
    expect(button(app.container, de.festkasse.toApprovals).getAttribute('href')).toBe('/approvals');
    // No new cash box, no offer to assign one.
    expect(server.accounts.some((a) => a.code === 'F1')).toBe(false);
    expect(app.text()).not.toContain('F1 · Sommerfest');
    expect(app.text()).not.toContain(de.festkasse.whoKeeps);
    expect(server.approvals.map((a) => [a.action, a.object_id, a.state])).toEqual([['OPEN_CASH_BOX', 'F1', 'PENDING']]);
  });

  it('shows the waiting message also when the switch went on after the dialog opened', async () => {
    server.settings.four_eyes = false;
    const app = await openAccounts();
    await click(button(app.container, de.festkasse.open));
    const dialog = openDialog();
    expect(queryButton(dialog, de.festkasse.request)).toBeUndefined();
    await fillFest(dialog);
    server.settings.four_eyes = true;
    await submit(dialog, de.festkasse.submit);
    await until(() => plain(app.text()).includes('Öffnen der Festkasse F1 beantragt'));
    expect(button(app.container, de.festkasse.toApprovals)).toBeTruthy();
  });

  it('says a second request of the code waits already', async () => {
    const app = await openAccounts();
    await click(button(app.container, de.festkasse.open));
    const dialog = openDialog();
    await fillFest(dialog);
    server.failNext('POST', /\/api\/festkassen$/, 409, 'approval_pending');
    await submit(dialog, de.festkasse.request);
    await until(() => (dialog.textContent ?? '').includes(de.error.code.approval_pending_festkasse));
  });
});

describe('Kasse schließen with four eyes', () => {
  async function counted() {
    const till = server.addTill({ opening_cents: 0 });
    server.addEntry({ account_id: 'acc-bank', booked_on: '2026-11-25', kind: 'TRANSFER_OUT', amount_cents: 2000, transfer_pair_id: 'p1', lines: [] });
    server.addEntry({ account_id: till.id, booked_on: '2026-11-25', kind: 'TRANSFER_IN', amount_cents: 2000, transfer_pair_id: 'p1', lines: [] });
    const app = await renderApp({ path: `/count?account=${till.id}` });
    await until(() => !!app.container.querySelector('#count-50000') && !!app.container.querySelector('details'));
    await type(app.container.querySelector<HTMLInputElement>('#count-1000')!, '2');
    await submit(app.container, 'Speichern');
    await until(() => app.text().includes(de.count.noEntry));
    return app;
  }

  it('asks for "Schließen beantragen", leaves the box open on 202 and links to the approvals', async () => {
    const app = await counted();
    await click(button(app.container, de.closeBox.button));
    const dialog = openDialog();
    const text = plain(dialog.textContent ?? '');
    expect(text).toContain('Nach der Bestätigung wird der gezählte Bestand von');
    expect(text).not.toContain('Das bucht');
    expect(text).toContain('Eine zweite Person muss binnen 7 Tagen bestätigen');
    expect(text).toContain('Wird vorher auf ihr gebucht oder neu gezählt, gilt der Antrag nicht mehr.');
    expect(queryButton(dialog, de.closeBox.confirm)).toBeUndefined();
    // A request loses nothing yet: not in the colour of a destructive action.
    expect(button(dialog, de.closeBox.request).className).not.toContain('bg-destructive');
    await click(button(dialog, de.closeBox.request));
    await until(() => plain(app.text()).includes('Schließen der Kasse T1 beantragt – wartet auf Freigabe durch eine zweite Person.'));
    expect(closes()).toHaveLength(1);
    expect(server.accounts.find((a) => a.id === 'acc-till')!.active).toBe(true);
    expect(button(app.container, de.closeBox.toApprovals).getAttribute('href')).toBe('/approvals');
    expect(queryButton(app.container, de.closeBox.toLedger)).toBeUndefined();
    const a = server.approvals[0]!;
    expect([a.action, a.object_id, (a.payload as { amount_cents: number }).amount_cents]).toEqual(['CLOSE_CASH_BOX', 'acc-till', 2000]);
  });

  it('says a second request for the box waits already', async () => {
    const app = await counted();
    await click(button(app.container, de.closeBox.button));
    const dialog = openDialog();
    server.failNext('POST', /\/close$/, 409, 'approval_pending');
    await click(button(dialog, de.closeBox.request));
    await until(() => (dialog.textContent ?? '').includes(de.error.code.approval_pending_close));
  });
});

describe('approvals of a cash box', () => {
  const openPayload = {
    action: 'OPEN_CASH_BOX',
    code: 'F2',
    name: 'Sommerfest',
    default_area: 'WGB',
    from_account_id: 'acc-bank',
    amount_cents: 15000,
    booked_on: '2026-11-25',
  };
  function withBoth(mine: boolean) {
    const till = server.addTill({ opening_cents: 2000 });
    const count = server.addCount({ account_id: till.id, counted_on: '2026-11-25', counted_cents: 2000 });
    const closePayload = { action: 'CLOSE_CASH_BOX', account_id: till.id, to_account_id: 'acc-bank', day: '2026-11-25', count_id: count.id, amount_cents: 2000 };
    const open = server.addApproval({ action: 'OPEN_CASH_BOX', object_id: 'F2', cash_box: 'F2', payload: openPayload, mine });
    const close = server.addApproval({ action: 'CLOSE_CASH_BOX', object_id: till.id, cash_box: 'T1', payload: closePayload, mine });
    return { open, close, till };
  }
  async function openApprovals() {
    const app = await renderApp({ path: '/approvals' });
    await until(() => !!app.container.querySelector('#approvals-open') && app.text().includes('K1 · Girokonto'));
    return app;
  }

  it('shows both cards with code, accounts, amount and day; the own ones can be withdrawn', async () => {
    withBoth(true);
    const app = await openApprovals();
    const open = plain(titled(app.container, 'Festkasse F2 öffnen').textContent!);
    for (const want of ['Name der KasseSommerfest', 'Wechselgeld ausK1 · Girokonto', 'Wechselgeld150,00 €', 'Tag der Umbuchung25.11.2026', 'Von dir beantragt'])
      expect(open).toContain(want);
    const close = plain(titled(app.container, 'Kasse T1 schließen').textContent!);
    for (const want of ['Zurück aufK1 · Girokonto', 'Tag der Zählung25.11.2026', 'Bestand20,00 €']) expect(close).toContain(want);
    for (const title of ['Festkasse F2 öffnen', 'Kasse T1 schließen']) {
      const c = titled(app.container, title);
      expect(c.textContent).toContain(SENT);
      expect(queryButton(c, 'Bestätigen')).toBeUndefined();
      expect(button(c, `Zurückziehen: ${title}`)).toBeTruthy();
    }
  });

  it.each<[string, string[], boolean]>([
    ['bestaetigen', [RIGHT_READ, RIGHT_CONFIRM], true],
    ['einrichten and buchen', [RIGHT_READ, RIGHT_SETUP, RIGHT_BOOK], true],
    ['buchen alone', [RIGHT_READ, RIGHT_BOOK], false],
    ['abschliessen alone', [RIGHT_READ, RIGHT_CLOSE], false],
  ])('%s: the buttons follow mayDecide', async (_, rights, decide) => {
    withBoth(false);
    server.rights = rights;
    const app = await renderApp({ path: '/approvals' });
    await until(() => !!app.container.querySelector('#approvals-open'));
    for (const title of ['Festkasse F2 öffnen', 'Kasse T1 schließen']) {
      const c = [...app.container.querySelectorAll('li')].find((li) => li.querySelector('h3')?.textContent === title);
      expect(!!c && controls(c).includes('Bestätigen'), title).toBe(decide);
    }
  });

  it('confirms the opening with the content shown and the cash box is there', async () => {
    const { open } = withBoth(false);
    server.rights = [RIGHT_READ, RIGHT_CONFIRM];
    const app = await openApprovals();
    await click(button(titled(app.container, 'Festkasse F2 öffnen'), 'Bestätigen: Festkasse F2 öffnen'));
    const dialog = openDialog();
    expect(dialog.textContent).toContain('Öffnen der Festkasse F2 bestätigen?');
    expect(plain(dialog.textContent!)).toContain('Wechselgeld150,00 €');
    await click(button(dialog, 'Kasse öffnen'));
    await until(() => status(app.container).includes('Öffnen bestätigt. Die Festkasse F2 ist angelegt.'));
    expect(server.callsTo('POST', `/api/approvals/${open.id}/confirm`)[0]!.body).toEqual({ confirm: true, payload_sha256: open.payload_sha256 });
    expect(server.accounts.find((a) => a.code === 'F2')?.active).toBe(true);
  });

  it('a closing whose box changed stays open and says to decline or to ask for withdrawing, counting and requesting again', async () => {
    const { close, till } = withBoth(false);
    server.rights = [RIGHT_READ, RIGHT_SETUP, RIGHT_BOOK];
    server.addCount({ account_id: till.id, counted_on: '2026-11-25', counted_cents: 2000 });
    const app = await openApprovals();
    await click(button(titled(app.container, 'Kasse T1 schließen'), 'Bestätigen: Kasse T1 schließen'));
    const dialog = openDialog();
    expect(plain(dialog.textContent!)).toContain('Bestand20,00 €');
    await click(button(dialog, 'Kasse schließen'));
    await until(() => !!app.container.querySelector('[role="alert"]'));
    expect(app.container.querySelector('[role="alert"]')!.textContent).toContain('Lehne den Antrag ab oder bitte die beantragende Person, ihn zurückzuziehen, neu zu zählen und neu zu beantragen.');
    expect(close.state).toBe('PENDING');
    expect(server.accounts.find((a) => a.id === till.id)!.active).toBe(true);
  });

  it.each([
    ['approvalOpenBox', ['code_exists', 'cash_negative', 'account_inactive', 'year_closed', 'restore_unconfirmed', 'invalid', 'same_person', 'expired', 'forbidden', 'payload_mismatch']],
    ['approvalCloseBox', ['cash_box_changed', 'not_counted', 'count_stale', 'count_new_year', 'target_counted', 'account_inactive', 'year_closed', 'restore_unconfirmed', 'invalid', 'same_person', 'expired', 'forbidden']],
  ] as const)('%s: every code has a text in de and en, none of a reversal', (context, codes) => {
    for (const code of codes) {
      const key = errorKey(new ApiError(409, code), context);
      for (const lng of ['de', 'en'] as const) {
        expect(createI18n(lng).exists(key), `${lng} ${key}`).toBe(true);
        expect(createI18n(lng).t(key, { day: 'x' }), `${lng} ${key}`).not.toMatch(/Storno|reversal/);
      }
    }
    expect(errorKey(new ApiError(409, 'cash_box_changed'), 'approvalCloseBox')).toBe('error.code.cash_box_changed_approvalCloseBox');
  });
});
