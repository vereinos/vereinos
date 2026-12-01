import { beforeEach, describe, expect, it } from 'vitest';
import de from './locales/de.json';
import { createI18n } from './i18n';
import { ApiError } from './lib/api';
import { forgetCount } from './lib/count';
import { formatTime } from './lib/format';
import { errorKey } from './lib/errors';
import { FakeServer } from './test/fake-server';
import { button, click, controls, field, openDialog, plain, queryButton, renderApp, submit, type, until } from './test/helpers';
import { status } from './test/setup-ui';
import { type CountDifferencePayload, RIGHT_BOOK, RIGHT_CLOSE, RIGHT_CONFIRM, RIGHT_READ, RIGHT_SETUP } from './types';

// F4d-vii: four eyes for the difference of a count.

const SENT = de.approvalNotice.sent;
const TITLE = 'Kasse B1: Zählung mit Differenz';

let server: FakeServer;
beforeEach(() => {
  forgetCount();
  server = new FakeServer();
  server.addTill();
  server.settings.four_eyes = true;
});

const posts = () => server.callsTo('POST', /\/counts$/);
const hint = (root: ParentNode) => root.querySelector('[data-four-eyes-hint]');

async function openCount(account = 'acc-cash') {
  const app = await renderApp({ path: `/count?account=${account}` });
  await until(() => !!app.container.querySelector('#count-50000') && !!app.container.querySelector('details'));
  return app;
}

/** Counts 40 € on the ledger box B1 (50 € by the cash book) with a reason. */
async function shortfall(root: HTMLElement) {
  await type(root.querySelector<HTMLInputElement>('#count-2000')!, '2');
  await type(field(root, 'Begründung'), 'Wechselgeld falsch herausgegeben');
}

describe('Zählen with four eyes', () => {
  it('a ledger box with a difference: the note above "Zählung beantragen", then the waiting message without print', async () => {
    const app = await openCount();
    await type(app.container.querySelector<HTMLInputElement>('#count-2000')!, '2');
    const note = hint(app.container);
    expect(note).toBeTruthy();
    expect(plain(note!.textContent!)).toContain('Eine Zählung mit Differenz gilt erst, wenn eine zweite Person mit „Buchen“ oder „Bestätigen“ binnen 7 Tagen zustimmt.');
    expect(note!.textContent).toContain(SENT);
    // The note stands right above the button, which loses nothing yet: not red.
    const request = button(app.container, de.countApproval.request);
    expect(note!.nextElementSibling).toBe(request);
    expect(request.className).not.toContain('bg-destructive');
    expect(queryButton(app.container, 'Speichern')).toBeUndefined();
    await shortfall(app.container);
    await submit(app.container, de.countApproval.request);
    await until(() => plain(app.text()).includes('Zählung der Kasse B1 mit Differenz beantragt. Jetzt muss eine zweite Person bestätigen, die Buchen oder Bestätigen darf.'));
    // Until when, the next step, what not to do meanwhile, why there is nothing to print.
    const deadline = formatTime(server.approvals[0]!.expires_at, 'de');
    expect(app.text()).toContain(`Sie hat 7 Tage Zeit, bis ${deadline}. Danach verfällt der Antrag.`);
    expect(app.text()).toContain(de.countApproval.next.sent);
    expect(app.text()).toContain(de.countApproval.keep);
    expect(app.text()).toContain(de.countApproval.notCounted);
    expect(de.countApproval.notCounted).toContain('Beleg und Zählprotokoll entstehen erst mit der Bestätigung');
    expect(button(app.container, de.countApproval.toApprovals).getAttribute('href')).toBe('/approvals');
    expect(queryButton(app.container, de.count.printRecord)).toBeUndefined();
    expect(posts()).toHaveLength(1);
    expect(server.counts).toEqual([]);
    expect(server.approvals.map((a) => [a.action, a.object_id, a.cash_box, a.state])).toEqual([['COUNT_DIFFERENCE', 'acc-cash', 'B1', 'PENDING']]);
  });

  it('the note names what "not counted" means in practice', () => {
    expect(de.countApproval.hint).toContain('Bis dahin gilt die Kasse als nicht gezählt und lässt sich nicht schließen.');
  });

  it('without a message to anyone the waiting message says to tell the second person', async () => {
    server.notified = false;
    const app = await openCount();
    await shortfall(app.container);
    await submit(app.container, de.countApproval.request);
    await until(() => app.text().includes(de.countApproval.requestedTitle));
    expect(app.text()).toContain(de.countApproval.next.tell);
    expect(app.text()).not.toContain(de.countApproval.next.sent);
  });

  // The sentences above the button follow what the button does: request or save.
  it.each([
    ['four eyes, shortfall', true, 'acc-cash', '#count-2000', '2', de.countApproval.differenceHintOut, de.countApproval.final, [de.count.differenceHintOut, de.count.final]],
    ['four eyes, surplus', true, 'acc-cash', '#count-5000', '2', de.countApproval.differenceHintIn, de.countApproval.final, [de.count.differenceHintIn, de.count.final]],
    ['no four eyes, shortfall', false, 'acc-cash', '#count-2000', '2', de.count.differenceHintOut, de.count.final, [de.countApproval.differenceHintOut, de.countApproval.final]],
    ['four eyes, no difference', true, 'acc-cash', '#count-5000', '1', null, de.count.final, [de.countApproval.final]],
    ['four eyes, open till', true, 'acc-till', '#count-5000', '3', null, 'Die Zählung wird unveränderlich gespeichert.', [de.countApproval.final]],
  ] as const)('%s: the texts above the button', async (_, on, account, input, n, hint, final, absent) => {
    server.settings.four_eyes = on;
    const app = await openCount(account);
    await type(app.container.querySelector<HTMLInputElement>(input)!, n);
    const text = plain(app.text());
    if (hint) expect(text).toContain(hint);
    expect(text).toContain(final);
    for (const a of absent) expect(text).not.toContain(a);
  });

  it('shows the waiting message also when four eyes went on after the page loaded', async () => {
    server.settings.four_eyes = false;
    const app = await openCount();
    await shortfall(app.container);
    expect(hint(app.container)).toBeNull();
    server.settings.four_eyes = true;
    await submit(app.container, 'Speichern');
    await until(() => plain(app.text()).includes('Zählung der Kasse B1 mit Differenz beantragt'));
    expect(button(app.container, de.countApproval.toApprovals)).toBeTruthy();
    expect(server.counts).toEqual([]);
  });

  it.each([
    ['a ledger box without difference', 'acc-cash', '#count-5000', '1'],
    ['an open till with takings', 'acc-till', '#count-5000', '3'],
  ])('%s: no note, "Speichern" saves at once', async (_, account, input, n) => {
    const app = await openCount(account);
    await type(app.container.querySelector<HTMLInputElement>(input)!, n);
    expect(hint(app.container)).toBeNull();
    expect(queryButton(app.container, de.countApproval.request)).toBeUndefined();
    await submit(app.container, 'Speichern');
    await until(() => app.text().includes(de.count.doneTitle));
    expect(server.counts).toHaveLength(1);
    expect(server.approvals).toEqual([]);
  });

  it('says that a count of the box waits already', async () => {
    const app = await openCount();
    await shortfall(app.container);
    server.failNext('POST', /\/counts$/, 409, 'approval_pending');
    await submit(app.container, de.countApproval.request);
    await until(() => app.text().includes(de.error.code.approval_pending_count));
  });
});

describe('approvals of a count', () => {
  const payload: CountDifferencePayload = {
    action: 'COUNT_DIFFERENCE',
    account_id: 'acc-cash',
    counted_on: '2026-11-25',
    mode: 'LEDGER',
    denominations: { '50000': 0, '20000': 0, '10000': 0, '5000': 0, '2000': 2, '1000': 0, '500': 1, '200': 1, '100': 1, '50': 1, '20': 0, '10': 0, '5': 0, '2': 0, '1': 0 },
    counted_cents: 4850,
    book_cents: 5000,
    diff_cents: -150,
    last_count_id: null,
    lines: [{ area: 'IDEELL', category_id: 'cat-cash-diff', cost_center_id: null, amount_cents: 150 }],
    reason: 'Wechselgeld falsch herausgegeben',
  };
  function withCount(mine: boolean) {
    return server.addApproval({
      action: 'COUNT_DIFFERENCE',
      object_id: 'acc-cash',
      cash_box: 'B1',
      payload,
      categories: { 'cat-cash-diff': { de: 'Kassendifferenz', en: 'Cash difference' } },
      mine,
      accounts: ['acc-cash'],
    });
  }
  /** The card whose heading is the count. */
  function card(root: ParentNode): HTMLElement {
    const c = [...root.querySelectorAll('li')].find((li) => li.querySelector('h3')?.textContent === TITLE);
    if (!c) throw new Error('no card');
    return c as HTMLElement;
  }
  async function openApprovals() {
    const app = await renderApp({ path: '/approvals' });
    await until(() => !!app.container.querySelector('#approvals-open') && app.text().includes(TITLE));
    return app;
  }

  it('the card shows day, numbers, reason, area and category; the own one can be withdrawn', async () => {
    withCount(true);
    const app = await openApprovals();
    const text = plain(card(app.container).textContent!);
    for (const want of [
      'Tag der Zählung25.11.2026',
      'Gezählt48,50 €',
      'Laut Kassenbuch50,00 €',
      'Differenz−1,50 € Fehlbetrag',
      'BegründungWechselgeld falsch herausgegeben',
      'Kategorie (ideeller Bereich)Kassendifferenz',
      'Von dir beantragt',
      SENT,
    ])
      expect(text).toContain(want);
    // The card has no pieces; the dialog has them.
    expect(text).not.toContain('Stückelung');
    expect(queryButton(card(app.container), 'Bestätigen')).toBeUndefined();
    expect(button(card(app.container), `Zurückziehen: ${TITLE}`)).toBeTruthy();
    expect(app.text()).toContain('Zählungen mit Differenz');
  });

  it.each<[string, string[], boolean]>([
    ['buchen', [RIGHT_READ, RIGHT_BOOK], true],
    ['bestaetigen', [RIGHT_READ, RIGHT_CONFIRM], true],
    ['einrichten alone', [RIGHT_READ, RIGHT_SETUP], false],
    ['abschliessen alone', [RIGHT_READ, RIGHT_CLOSE], false],
  ])('%s: the buttons follow mayDecide', async (_, rights, decide) => {
    withCount(false);
    server.rights = rights;
    const app = await renderApp({ path: '/approvals' });
    await until(() => !!app.container.querySelector('#approvals-open'));
    const c = [...app.container.querySelectorAll('li')].find((li) => li.querySelector('h3')?.textContent === TITLE);
    expect(!!c && controls(c).includes('Bestätigen')).toBe(decide);
  });

  it('the dialog shows the pieces counted; confirmed, count and entry are there', async () => {
    const a = withCount(false);
    server.rights = [RIGHT_READ, RIGHT_BOOK];
    const app = await openApprovals();
    await click(button(card(app.container), `Bestätigen: ${TITLE}`));
    const dialog = openDialog();
    const text = plain(dialog.textContent!);
    expect(text).toContain('Zählung der Kasse B1 bestätigen?');
    expect(text).toContain('Stückelung');
    // "Bestätigt wird" of the card stands not twice; the pieces follow the difference; a late confirmation is explained.
    expect(text).not.toContain(de.countApproval.card.what);
    expect(text.indexOf('Stückelung2 × 20 €')).toBeGreaterThan(text.indexOf('Differenz−1,50 €'));
    expect(text.indexOf('Stückelung2 × 20 €')).toBeLessThan(text.indexOf('Begründung'));
    expect(text).toContain('als Nachbuchung gekennzeichnet');
    for (const want of ['2 × 20 €40,00 €', '1 × 5 €5,00 €', '1 × 0,50 €0,50 €', 'Differenz−1,50 € Fehlbetrag']) expect(text).toContain(want);
    expect(text).not.toContain('0 × ');
    expect(text).not.toContain('bezeug');
    // The help has visible text, not only an icon.
    expect(plain(dialog.querySelector('a[href$="/hilfe/finanzen-vier-augen#zaehlung"]')!.textContent!)).toContain(de.countApproval.card.dialogHelp);
    await click(button(dialog, de.countApproval.card.confirmButton));
    await until(() => status(app.container).includes('Zählung bestätigt.'));
    expect(server.callsTo('POST', `/api/approvals/${a.id}/confirm`)[0]!.body).toEqual({ confirm: true, payload_sha256: a.payload_sha256 });
    expect(server.counts.map((c) => [c.account_id, c.counted_on, c.diff_cents, c.entry?.kind])).toEqual([['acc-cash', '2026-11-25', -150, 'OUT']]);
    expect(a.state).toBe('CONFIRMED');
  });

  it('a count whose box changed stays open and tells the second person to decline or to ask for a new count', async () => {
    const a = withCount(false);
    server.rights = [RIGHT_READ, RIGHT_CONFIRM];
    server.addEntry({ account_id: 'acc-cash', booked_on: '2026-11-25', kind: 'IN', amount_cents: 100, lines: [] });
    const app = await openApprovals();
    await click(button(card(app.container), `Bestätigen: ${TITLE}`));
    await click(button(openDialog(), de.countApproval.card.confirmButton));
    await until(() => !!app.container.querySelector('[role="alert"]'));
    expect(app.container.querySelector('[role="alert"]')!.textContent).toBe(de.error.code.count_changed_approvalCount);
    expect(a.state).toBe('PENDING');
    expect(server.counts).toEqual([]);
  });

  it.each([
    ['approvalCount', ['count_changed', 'account_inactive', 'year_closed', 'restore_unconfirmed', 'cash_negative', 'invalid', 'same_person', 'expired', 'forbidden', 'payload_mismatch']],
    ['approvalCountMine', ['count_changed', 'expired', 'approval_closed']],
  ] as const)('%s: every code has a text in de and en, none of a reversal', (context, codes) => {
    for (const code of codes) {
      const key = errorKey(new ApiError(409, code), context);
      for (const lng of ['de', 'en'] as const) {
        expect(createI18n(lng).exists(key), `${lng} ${key}`).toBe(true);
        expect(createI18n(lng).t(key, { day: 'x', amount: 'y' }), `${lng} ${key}`).not.toMatch(/Storno|reversal/);
      }
    }
    // The person who asked reads to withdraw and count again; the one who decides to decline or ask for a new request.
    expect(createI18n('de').t(errorKey(new ApiError(409, 'count_changed'), 'approvalCountMine'))).toContain('Ziehe den Antrag zurück, zähle neu');
    expect(createI18n('de').t(errorKey(new ApiError(409, 'count_changed'), 'approvalCount'))).toContain('Lehne den Antrag ab oder bitte die Person, die gezählt hat');
  });
});
