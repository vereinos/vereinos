import { beforeEach, describe, expect, it } from 'vitest';
import manifest from '../../../../modules/finanzen/module.json';
import de from './locales/de.json';
import en from './locales/en.json';
import { confirmTone } from './lib/approvals';
import { resetReadNotice } from './lib/read-notice';
import { FakeServer } from './test/fake-server';
import { button, click, openDialog, plain, queryButton, renderApp, until } from './test/helpers';
import { settle } from './test/setup-ui';
import {
  ACTION_ACCOUNT_CHANGE,
  ACTION_CLOSE_CASH_BOX,
  ACTION_CLOSE_YEAR,
  ACTION_COUNT_DIFFERENCE,
  ACTION_FOUR_EYES_OFF,
  ACTION_OPEN_CASH_BOX,
  ACTION_REVERSE,
  ACTION_SETTING_CHANGE,
  type Approval,
  RIGHT_BOOK,
  RIGHT_CLOSE,
  RIGHT_CONFIRM,
  RIGHT_READ,
  RIGHT_SETUP,
  RIGHT_SUB_CASH,
} from './types';

// 2026.11.72: deciding needs finanzen.lesen; "Bestätigen" is red only for a reversal and a closing.

const ACTIONS = [ACTION_REVERSE, ACTION_FOUR_EYES_OFF, ACTION_CLOSE_YEAR, ACTION_OPEN_CASH_BOX, ACTION_CLOSE_CASH_BOX, ACTION_ACCOUNT_CHANGE, ACTION_COUNT_DIFFERENCE, ACTION_SETTING_CHANGE];

beforeEach(() => resetReadNotice());

describe('confirmTone', () => {
  it.each(ACTIONS)('%s', (action) => {
    expect(confirmTone(action)).toBe(action === ACTION_REVERSE || action === ACTION_CLOSE_YEAR ? 'destructive' : 'default');
  });
  it('is default for an action the UI does not know', () => {
    expect(confirmTone('OPEN_CASH')).toBe('default');
  });
});

/** An approval of another account of action that the card can show. */
function addOf(s: FakeServer, action: string): Approval {
  switch (action) {
    case ACTION_REVERSE: {
      const e = s.addEntry({ account_id: 'acc-bank', text: 'Beitrag' });
      return s.addApproval({ object_id: e.id });
    }
    case ACTION_FOUR_EYES_OFF:
      return s.addApproval({ action, object_id: 'settings', payload: { action } });
    case ACTION_CLOSE_YEAR:
      return s.addApproval({ action, object_id: '2025', payload: { action, year: 2025, checklist_sha256: 'sha-2025-0', bank: [], corrections: [] } });
    case ACTION_OPEN_CASH_BOX:
      return s.addApproval({
        action,
        object_id: 'F2',
        cash_box: 'F2',
        payload: { action, code: 'F2', name: 'Sommerfest', default_area: 'WGB', from_account_id: 'acc-bank', amount_cents: 15000, booked_on: '2026-11-25' },
      });
    case ACTION_CLOSE_CASH_BOX:
      return s.addApproval({
        action,
        object_id: 'acc-cash',
        cash_box: 'B1',
        payload: { action, account_id: 'acc-cash', to_account_id: 'acc-bank', day: '2026-11-25', count_id: 'c1', amount_cents: 2000 },
      });
    case ACTION_ACCOUNT_CHANGE:
      return s.addApproval({ action, object_id: 'B1', payload: { action, code: 'B1', account_id: 'acc-cash', field: 'CASH_MODE', before: 'LEDGER', after: 'OPEN_TILL' } });
    case ACTION_COUNT_DIFFERENCE:
      return s.addApproval({
        action,
        object_id: 'acc-cash',
        cash_box: 'B1',
        accounts: ['acc-cash'],
        categories: {},
        payload: {
          action,
          account_id: 'acc-cash',
          counted_on: '2026-11-25',
          mode: 'LEDGER',
          denominations: { '2000': 2 },
          counted_cents: 4000,
          book_cents: 5000,
          diff_cents: -1000,
          last_count_id: null,
          lines: [],
          reason: 'Wechselgeld',
        },
      });
    default:
      return s.addApproval({ action, object_id: 'notify_role', payload: { action, field: 'notify_role', before: 'kassenwart', after: 'vorstand' } });
  }
}

const toneOf = (el: Element) => (el.className.includes('bg-destructive') ? 'destructive' : el.className.includes('bg-primary') ? 'default' : 'other');

describe('the button "Bestätigen"', () => {
  it.each(ACTIONS)('%s: card and dialog have the same tone', async (action) => {
    const s = new FakeServer();
    s.rights = [RIGHT_READ, RIGHT_CONFIRM];
    addOf(s, action);
    const app = await renderApp({ path: '/approvals' });
    const open = 'section[aria-labelledby="approvals-open"] li';
    await until(() => !!app.container.querySelector(open) && !app.text().includes('Die Buchung wird geladen'));
    const card = app.container.querySelector<HTMLElement>(open)!;
    const onCard = button(card, de.approvals.confirm);
    expect(toneOf(onCard)).toBe(confirmTone(action));
    await click(onCard);
    const dialog = openDialog();
    const last = [...dialog.querySelectorAll('button')].at(-1)!;
    expect(toneOf(last)).toBe(confirmTone(action));
    // Declining stays the quiet button.
    await click(button(dialog, 'Abbrechen'));
    await click(button(card, de.approvals.decline));
    expect(toneOf([...openDialog().querySelectorAll('button')].at(-1)!)).toBe('default');
  });
});

describe('without finanzen.lesen', () => {
  it('the right in the texts is the name of finanzen.lesen in the manifest', () => {
    const names = manifest.provides.right_names['finanzen.lesen'];
    expect(de.missingRead.right).toBe(names.de);
    expect(en.missingRead.right).toBe(names.en);
    expect(de.error.code.read_required).toContain(`„${names.de}“`);
    expect(en.error.code.read_required).toContain(`“${names.en}”`);
    expect(de.approvals.readNotice.confirmRight).toBe(manifest.provides.right_names['finanzen.bestaetigen'].de);
    expect(en.approvals.readNotice.confirmRight).toBe(manifest.provides.right_names['finanzen.bestaetigen'].en);
  });

  it.each(['/approvals', '/', '/settings'])('bestaetigen alone sees MissingReadPage on %s with the counts, the right and who gives it, and no decision', async (path) => {
    const s = new FakeServer();
    s.rights = [RIGHT_CONFIRM];
    addOf(s, ACTION_REVERSE);
    addOf(s, ACTION_REVERSE);
    addOf(s, ACTION_CLOSE_YEAR);
    const app = await renderApp({ path });
    await until(() => app.text().includes('2 Stornos'));
    const text = plain(app.text());
    expect(text).toContain('Freigaben warten auf dich');
    expect(text).toContain('2 Stornos, 1 Jahresabschluss');
    expect(text).toContain('Um sie zu prüfen, brauchst du zusätzlich das Recht „Kassenbuch, Konten und Auswertungen ansehen“. Das vergibt, wer im Verein Funktionen verwalten darf.');
    for (const name of [de.approvals.confirm, de.approvals.decline, de.approvals.withdraw]) expect(queryButton(app.container, name)).toBeUndefined();
    expect(button(app.container, de.missingRead.toDesk).getAttribute('href')).toBe('https://verein.example');
    expect(app.container.querySelector('a[href$="/hilfe/finanzen-vier-augen#wer-entscheidet"]')?.textContent).toBe(de.missingRead.help);
    // Only the counts were asked for, nothing of the books.
    expect(s.calls.map((c) => `${c.method} ${c.path}`).filter((c) => c.startsWith('GET /api/') && c !== 'GET /api/me')).toEqual(['GET /api/approvals/waiting']);
    expect(document.title).toContain('Freigaben warten auf dich');
  });

  it('a direct confirmation is 403 read_required', async () => {
    const s = new FakeServer();
    s.rights = [RIGHT_CONFIRM];
    const a = addOf(s, ACTION_REVERSE);
    await renderApp({ path: '/approvals' });
    const res = await fetch(`/api/approvals/${a.id}/confirm`, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ confirm: true, payload_sha256: a.payload_sha256 }) });
    expect(res.status).toBe(403);
    expect(await res.json()).toEqual({ error: 'read_required' });
  });

  it('names its own requests and, with none waiting, says so', async () => {
    const s = new FakeServer();
    s.rights = [RIGHT_BOOK];
    const e = s.addEntry({ account_id: 'acc-bank', text: 'Beitrag' });
    s.addApproval({ object_id: e.id, mine: true });
    const app = await renderApp({ path: '/approvals' });
    await until(() => app.text().includes('Gerade wartet keine Freigabe auf dich'));
    expect(plain(app.text())).toContain('Du hast selbst 1 Antrag gestellt, der auf eine zweite Person wartet.');
    expect(app.text()).not.toContain('Stornos');
  });

  it('when the counts fail, the sentence stands alone', async () => {
    const s = new FakeServer();
    s.rights = [RIGHT_SETUP];
    s.failNext('GET', /\/api\/approvals\/waiting$/, 500);
    const app = await renderApp({ path: '/approvals' });
    await until(() => app.text().includes('Freigaben warten auf dich'));
    await settle();
    expect(plain(app.text())).toContain('Um sie zu prüfen, brauchst du zusätzlich das Recht');
  });

  it.each<[string, string[]]>([
    ['nothing', []],
    ['teilkasse alone', [RIGHT_SUB_CASH]],
  ])('%s does not see it', async (_, rights) => {
    const s = new FakeServer();
    s.rights = rights;
    const app = await renderApp({ path: '/approvals' });
    await settle();
    expect(app.text()).not.toContain(de.missingRead.title);
  });

  it('abschliessen alone counts only closings', async () => {
    const s = new FakeServer();
    s.rights = [RIGHT_CLOSE];
    addOf(s, ACTION_REVERSE);
    addOf(s, ACTION_CLOSE_YEAR);
    const app = await renderApp({ path: '/approvals' });
    await until(() => app.text().includes('1 Jahresabschluss'));
    expect(app.text()).not.toContain('Storno');
  });

  it('speaks English', async () => {
    const s = new FakeServer();
    s.rights = [RIGHT_CONFIRM];
    addOf(s, ACTION_REVERSE);
    addOf(s, ACTION_COUNT_DIFFERENCE);
    addOf(s, ACTION_COUNT_DIFFERENCE);
    const app = await renderApp({ path: '/approvals', language: 'en' });
    await until(() => app.text().includes('reversal'));
    expect(plain(app.text())).toContain('1 reversal, 2 counts with a difference');
    expect(plain(app.text())).toContain('To review them, you also need the right “View the cash book, accounts and reports”.');
  });
});

describe('the notice for those who set up', () => {
  it('stands on the page of approvals until "Verstanden", then stays away', async () => {
    const s = new FakeServer();
    s.rights = [RIGHT_READ, RIGHT_SETUP];
    let app = await renderApp({ path: '/approvals' });
    await until(() => !!app.container.querySelector('#approvals-open'));
    const notice = app.container.querySelector<HTMLElement>('[data-read-notice]')!;
    expect(plain(notice.textContent!)).toContain(de.approvals.readNotice.title);
    expect(plain(notice.textContent!)).toContain('Seit dieser Version braucht Bestätigen und Ablehnen auch das Recht „Kassenbuch, Konten und Auswertungen ansehen“.');
    expect(plain(notice.textContent!)).toContain('Wer nur „Freigaben als zweite Person bestätigen“ hat');
    expect(button(notice, de.approvals.readNotice.roles).getAttribute('href')).toBe('https://verein.example/verwaltung/rollen');
    expect(queryButton(notice, 'Später')).toBeUndefined();
    await click(button(notice, de.approvals.readNotice.ok));
    expect(app.container.querySelector('[data-read-notice]')).toBeNull();
    app = await renderApp({ path: '/approvals' });
    await until(() => !!app.container.querySelector('#approvals-open'));
    expect(app.container.querySelector('[data-read-notice]')).toBeNull();
  });

  it('is not there without einrichten', async () => {
    const s = new FakeServer();
    s.rights = [RIGHT_READ, RIGHT_CONFIRM];
    const app = await renderApp({ path: '/approvals' });
    await until(() => !!app.container.querySelector('#approvals-open'));
    expect(app.container.querySelector('[data-read-notice]')).toBeNull();
  });
});
