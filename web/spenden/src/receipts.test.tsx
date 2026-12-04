import { act } from 'react';
import { afterEach, beforeAll, beforeEach, describe, expect, it, vi } from 'vitest';
import { restoreYears } from './components/restore-banner';
import { createI18n } from './i18n';
import { fill, fillReceipts } from './test/data';
import { FakeServer } from './test/fake-server';
import { button, click, controls, eventually, field, menu, openDialog, plain, queryButton, renderApp, submit, type, until, warmUp } from './test/helpers';
import { setWide } from './test/setup';
import { RIGHT_CONFIRM, RIGHT_MANAGE, RIGHT_READ } from './types';

const de = createI18n('de').t;
const en = createI18n('en').t;

type FakeWindow = { opener: unknown; closed: boolean; location: { href: string }; document: { readyState: string }; close: () => void };
let opened: FakeWindow | null;
let urls: string[];
let revoked: string[];
let blobs: Blob[];
/** How many calls the server had seen when a window opened: 0 means before the call. */
let callsAtOpen: number[];
let server: FakeServer;

function setUp(rights = [RIGHT_READ, RIGHT_CONFIRM]) {
  server = new FakeServer();
  server.rights = rights;
  fill(server);
  fillReceipts(server);
  return server;
}

beforeAll(() => warmUp('/receipts', () => void setUp(), (page) => page.textContent!.includes('2026-0002')));

beforeEach(() => {
  vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] });
  urls = [];
  revoked = [];
  blobs = [];
  callsAtOpen = [];
  opened = { opener: window, closed: false, location: { href: 'about:blank' }, document: { readyState: 'complete' }, close: vi.fn() };
  vi.stubGlobal(
    'open',
    vi.fn(() => {
      callsAtOpen.push(server.calls.filter((c) => c.method === 'POST').length);
      return opened;
    }),
  );
  URL.createObjectURL = vi.fn((b: Blob) => {
    blobs.push(b);
    const u = `blob:https://spenden.example/${urls.length}`;
    urls.push(u);
    return u;
  });
  URL.revokeObjectURL = vi.fn((u: string) => void revoked.push(u));
});
afterEach(() => {
  vi.useRealTimers();
});

const issueErika = 'Bestätigung ausstellen für die Zuwendung vom 15.03.2026 über 120,00 €';
const issueAnna = 'Bestätigung ausstellen für die Zuwendung vom 01.02.2026 über 50,00 €';

/** The button whose aria-label is label, with the no-break spaces of Intl as plain ones. */
function labelled(root: ParentNode, label: string): HTMLElement {
  const b = [...root.querySelectorAll<HTMLElement>('button')].find((e) => plain(e.getAttribute('aria-label') ?? '') === label);
  if (!b) throw new Error(`no button "${label}"`);
  return b;
}

function queryLabelled(root: ParentNode, label: string): HTMLElement | undefined {
  try {
    return labelled(root, label);
  } catch {
    return undefined;
  }
}

async function openIssue(path: string, label: string) {
  const app = await renderApp({ path });
  await click(await eventually(() => labelled(app.container, label)));
  return { app, d: openDialog() };
}

describe('the page Bestätigungen', () => {
  for (const wide of [false, true]) {
    it(`lists a year with number, kind, donor, day, amount, state and address source (${wide ? 'table' : 'cards'})`, async () => {
      setWide(wide);
      setUp([RIGHT_READ]);
      const app = await renderApp({ path: '/' });
      await until(() => !!app.container.querySelector('vos-nav'));
      expect([...app.container.querySelectorAll('vos-nav a')].map((a) => [a.textContent, a.getAttribute('icon')])).toContainEqual(['Bestätigungen', 'description']);
      await menu(app.container, 'Bestätigungen');
      await until(() => app.text().includes('2026-0002'));
      const text = plain(app.text());
      for (const s of ['2026-0001', 'Einzelbestätigung', 'Erika Muster', '02.05.2026', '30,00 €', 'gültig', 'Anschrift aus den Spenderdaten', 'widerrufen', 'Anschrift von Hand']) {
        expect(text).toContain(s);
      }
      // Members without spenden.verwalten: "Mitglied", the register is not asked.
      expect(text).toContain('Mitglied');
      expect(text).not.toContain('Anna Ahorn');
      expect(server.callsTo('GET', '/api/members')).toEqual([]);
      expect(server.callsTo('GET', '/api/receipts?year=2026')).toHaveLength(1);
      // Only reading: no action, no box.
      expect(controls(app.container).filter((c) => /drucken|widerruf|ersatz/i.test(c))).toEqual([]);
      expect(app.container.querySelectorAll('input[type="checkbox"]')).toHaveLength(0);
    });
  }

  it('says when a year has none and names members with spenden.verwalten', async () => {
    setUp([RIGHT_READ, RIGHT_MANAGE, RIGHT_CONFIRM]);
    const app = await renderApp({ path: '/receipts' });
    await until(() => app.text().includes('Anna Ahorn'));
    await type(field<HTMLSelectElement>(app.container, 'Jahr'), '2025');
    await until(() => app.text().includes('Keine Bestätigungen in 2025.'));
    expect(app.text()).toContain('Bestätigungen stellst du bei den Zuwendungen oder beim Spender aus.');
  });
});

describe('issuing a single receipt', () => {
  it('opens the preview in a window opened before the call, without opener, and frees the URL', async () => {
    setUp();
    const { d } = await openIssue('/', issueErika);
    expect(d.textContent).toContain('Schritt 1 von 2');
    expect(document.activeElement?.textContent).toBe('Bestätigung ausstellen');
    await submit(d, 'Vorschau öffnen');
    await until(() => urls.length === 1);
    expect(window.open).toHaveBeenCalledWith('', '_blank');
    expect(callsAtOpen).toEqual([0]);
    expect(opened!.opener).toBeNull();
    expect(opened!.location.href).toBe(urls[0]);
    expect(blobs[0]!.type).toBe('text/html;charset=utf-8');
    expect(await blobs[0]!.text()).toContain('Vorschau');
    expect(server.callsTo('POST', '/api/receipts/preview').map((c) => c.body)).toEqual([{ donation_id: 'don-2' }]);
    await vi.advanceTimersByTimeAsync(300);
    expect(revoked).toEqual([urls[0]]);
    // Nothing of the page in the query cache.
    expect(JSON.stringify(server.calls.filter((c) => c.method === 'GET').map((c) => c.path))).not.toContain('preview');
  });

  it('says so when the browser blocks the window, and asks the server nothing', async () => {
    setUp();
    vi.stubGlobal('open', vi.fn(() => null));
    const { d } = await openIssue('/', issueErika);
    await submit(d, 'Vorschau öffnen');
    await until(() => d.textContent!.includes('Pop-ups'));
    expect(server.calls.filter((c) => c.method === 'POST')).toEqual([]);
    expect(urls).toEqual([]);
  });

  it('sends confirm and liability_ack only with both boxes; then the number and the chip', async () => {
    setUp();
    const { app, d } = await openIssue('/', issueErika);
    await submit(d, 'Vorschau öffnen');
    await until(() => d.textContent!.includes('Schritt 2 von 2'));
    expect(document.activeElement?.tagName).toBe('H2');
    expect(d.textContent).toContain(de('issue.liability'));
    // A sentence in plain words first; the box keeps the wording of R14.
    expect(d.textContent).toContain(`${de('issue.liabilityPlain')}${de('issue.liability')}`);
    expect(de('issue.liability')).toBe(
      'Wer vorsätzlich oder grob fahrlässig eine unrichtige Bestätigung ausstellt oder Zuwendungen zweckwidrig verwendet, haftet für die entgangene Steuer (§ 10b Abs. 4 EStG, pauschal 30 % der Zuwendung).',
    );
    await submit(d, 'Ausstellen');
    expect(server.callsTo('POST', '/api/receipts')).toEqual([]);
    const boxes = d.querySelectorAll<HTMLInputElement>('input[type="checkbox"]');
    expect([...boxes].map((b) => b.getAttribute('aria-invalid'))).toEqual(['true', 'true']);
    await click(boxes[0]);
    await submit(d, 'Ausstellen');
    expect(server.callsTo('POST', '/api/receipts')).toEqual([]);
    await click(boxes[1]);
    await submit(d, 'Ausstellen');
    await until(() => app.text().includes('Bestätigung Nr. 2026-0003 ausgestellt.'));
    expect(server.callsTo('POST', '/api/receipts').map((c) => c.body)).toEqual([{ donation_id: 'don-2', confirm: true, liability_ack: true }]);
    expect(callsAtOpen).toEqual([0, 1]);
    expect(await blobs[1]!.text()).toContain('Nr. 2026-0003');
    await until(() => app.text().includes('Bestätigt Nr. 2026-0003'));
    expect(queryLabelled(app.container, issueErika)).toBeUndefined();
    expect(app.container.querySelector('dialog[open]')).toBeNull();
  });

  it('the liability notice stands word for word in English too', async () => {
    setUp();
    const app = await renderApp({ path: '/', language: 'en' });
    await click(await eventually(() => labelled(app.container, 'Issue receipt for the donation of Mar 15, 2026 for €120.00')));
    const d = openDialog();
    await submit(d, 'Open preview');
    await until(() => d.textContent!.includes(en('issue.liability')));
    expect(en('issue.liability')).toBe(
      'Anyone who intentionally or through gross negligence issues an incorrect receipt or uses donations for other purposes is liable for the tax lost (§ 10b(4) EStG, a flat 30 % of the donation).',
    );
  });
});

describe('the address by hand', () => {
  it('opens on 409 address_missing with the focus on the first field and sends recipient', async () => {
    setUp();
    const { app, d } = await openIssue('/', issueAnna);
    await submit(d, 'Vorschau öffnen');
    await until(() => d.textContent!.includes('Anschrift für die Bestätigung'));
    expect(opened!.close).toHaveBeenCalled();
    expect(document.activeElement).toBe(field(d, 'Straße und Hausnummer'));
    expect(field(d, 'Land').value).toBe('DE');
    await submit(d, 'Vorschau öffnen');
    expect(server.callsTo('POST', '/api/receipts/preview')).toHaveLength(1);
    expect(field(d, 'Straße und Hausnummer').getAttribute('aria-invalid')).toBe('true');
    await type(field(d, 'Straße und Hausnummer'), 'Am Hang 3');
    await type(field(d, 'Postleitzahl'), '09113');
    await type(field(d, 'Ort'), 'Chemnitz');
    await submit(d, 'Vorschau öffnen');
    await until(() => d.textContent!.includes('Schritt 2 von 2'));
    const recipient = { street: 'Am Hang 3', postcode: '09113', city: 'Chemnitz', country: null };
    expect(server.callsTo('POST', '/api/receipts/preview')[1]!.body).toEqual({ donation_id: 'don-1', recipient });
    // Back to the address: what was typed is still there.
    await click(button(d, 'Anschrift ändern'));
    expect(field(d, 'Straße und Hausnummer').value).toBe('Am Hang 3');
    await submit(d, 'Vorschau öffnen');
    await until(() => d.textContent!.includes('Schritt 2 von 2'));
    for (const b of d.querySelectorAll('input[type="checkbox"]')) await click(b);
    await submit(d, 'Ausstellen');
    await until(() => app.text().includes('ausgestellt.'));
    expect(server.callsTo('POST', '/api/receipts')[0]!.body).toEqual({ donation_id: 'don-1', recipient, confirm: true, liability_ack: true });
  });

  it('names address_ignored when the core knew the address after all', async () => {
    setUp();
    server.coreAddresses.add('m-anna');
    server.failNext('POST', /^\/api\/receipts\/preview$/, 409, 'address_missing');
    const { app, d } = await openIssue('/', issueAnna);
    await submit(d, 'Vorschau öffnen');
    await until(() => d.textContent!.includes('Anschrift für die Bestätigung'));
    await type(field(d, 'Straße und Hausnummer'), 'Am Hang 3');
    await type(field(d, 'Postleitzahl'), '09113');
    await type(field(d, 'Ort'), 'Chemnitz');
    await submit(d, 'Vorschau öffnen');
    await until(() => d.textContent!.includes('Schritt 2 von 2'));
    for (const b of d.querySelectorAll('input[type="checkbox"]')) await click(b);
    await submit(d, 'Ausstellen');
    await until(() => app.text().includes(de('hint.address_ignored')));
  });

  it('never sends recipient for an external: the address comes from the donor', async () => {
    setUp();
    server.addresses.set('donor-erika', null);
    const { d } = await openIssue('/', issueErika);
    await submit(d, 'Vorschau öffnen');
    await until(() => d.textContent!.includes('Anschrift fehlt – bitte eintragen.'));
    expect(d.textContent).toContain(de('issue.externalAddress'));
    expect(() => field(d, 'Straße und Hausnummer')).toThrow();
    expect(server.calls.some((c) => c.body && typeof c.body === 'object' && 'recipient' in (c.body as object))).toBe(false);
  });
});

describe('the collective receipt', () => {
  it('sends donor_id and year from the donor page', async () => {
    setUp();
    server.coreAddresses.add('m-anna');
    server.addDonation({ id: 'don-5', donor_id: 'donor-anna', received_on: '2025-07-01', amount_cents: 700, member_obligation: false });
    const app = await renderApp({ path: '/donor?id=donor-anna' });
    const year = await eventually(() => field<HTMLSelectElement>(app.container, 'Jahr'));
    expect([...year.options].map((o) => o.value)).toEqual(['2026', '2025']);
    await type(year, '2025');
    await click(button(app.container, 'Sammelbestätigung ausstellen'));
    const d = openDialog();
    expect(d.textContent).toContain('Alle offenen Zuwendungen 2025');
    await submit(d, 'Vorschau öffnen');
    await until(() => d.textContent!.includes('Schritt 2 von 2'));
    expect(server.callsTo('POST', '/api/receipts/collective/preview')[0]!.body).toEqual({ donor_id: 'donor-anna', year: 2025 });
    for (const b of d.querySelectorAll('input[type="checkbox"]')) await click(b);
    await submit(d, 'Ausstellen');
    await until(() => app.text().includes('Bestätigung Nr. 2026-0003 ausgestellt.'));
    expect(server.callsTo('POST', '/api/receipts/collective')[0]!.body).toEqual({ donor_id: 'donor-anna', year: 2025, confirm: true, liability_ack: true });
    await until(() => app.text().includes('Sammelbestätigung'));
  });

  it('says nothing_to_receipt in the words of the README', async () => {
    setUp();
    server.failNext('POST', /collective\/preview$/, 409, 'nothing_to_receipt');
    const app = await renderApp({ path: '/donor?id=donor-anna' });
    await click(await eventually(() => button(app.container, 'Sammelbestätigung ausstellen')));
    const d = openDialog();
    await submit(d, 'Vorschau öffnen');
    await until(() => d.textContent!.includes('Für diesen Spender gibt es in dem Jahr nichts mehr zu bestätigen.'));
  });
});

describe('printing', () => {
  it('prints one or the selection with confirm; revoked ones cannot be chosen', async () => {
    setUp();
    const app = await renderApp({ path: '/receipts' });
    await until(() => app.text().includes('2026-0002'));
    expect(app.container.querySelector('input[aria-label="Nr. 2026-0002 zum Drucken wählen"]')).toBeNull();
    expect(queryButton(app.container, 'Drucken: Nr. 2026-0002')).toBeUndefined();
    expect(button(app.container, 'Auswahl drucken').hasAttribute('disabled')).toBe(true);
    await click(app.container.querySelector('input[aria-label="Nr. 2026-0001 zum Drucken wählen"]'));
    await click(button(app.container, 'Auswahl drucken'));
    const d = openDialog();
    expect(d.textContent).toContain('Nr. 2026-0001. Bestätigungen, die schon gedruckt wurden, erscheinen als „Zweitschrift“: eine als Kopie gekennzeichnete Ausfertigung');
    await click(button(d, 'Drucken'));
    await until(() => urls.length === 1);
    expect(callsAtOpen).toEqual([0]);
    expect(server.callsTo('POST', '/api/receipts/print').map((c) => c.body)).toEqual([{ ids: ['rec-1'], confirm: true }]);
    expect(await blobs[0]!.text()).toContain('Zweitschrift 2026-0001');
    await until(() => app.text().includes('Die Bestätigung ist im neuen Fenster zum Drucken geöffnet.'));

    await click(button(app.container, 'Drucken: Nr. 2026-0001'));
    await click(button(openDialog(), 'Drucken'));
    await until(() => server.callsTo('POST', '/api/receipts/print').length === 2);
  });

  it('takes at most 50', async () => {
    setUp();
    for (let i = 3; i <= 53; i++) server.addReceipt({ id: `r-${i}`, number: `2026-${String(i).padStart(4, '0')}`, donor_id: 'donor-erika' });
    const app = await renderApp({ path: '/receipts' });
    await until(() => app.text().includes('2026-0053'));
    const boxes = [...app.container.querySelectorAll<HTMLInputElement>('input[type="checkbox"]')];
    expect(boxes).toHaveLength(52);
    // 49 boxes in one act, drawn once: a click each drew all 52 rows 49 times (over 1 s alone). The 50th reaches the limit.
    await act(async () => {
      for (const b of boxes.slice(0, 49)) b.click();
    });
    expect(boxes.slice(0, 49).every((b) => b.checked)).toBe(true);
    await click(boxes[49]);
    expect(app.text()).toContain('50 von höchstens 50 zum Drucken gewählt');
    expect(boxes.slice(50).every((b) => b.disabled && !b.checked)).toBe(true);
    await click(boxes[51]);
    expect(boxes[51]!.checked).toBe(false);
    await click(button(app.container, 'Auswahl drucken'));
    await click(button(openDialog(), 'Drucken'));
    await until(() => server.callsTo('POST', '/api/receipts/print').length === 1);
    expect((server.callsTo('POST', '/api/receipts/print')[0]!.body as { ids: string[] }).ids).toHaveLength(50);
  });
});

describe('revoking and replacing', () => {
  it('needs reason and box, names reclaim_original, then offers a replacement with replaces_id', async () => {
    setUp();
    server.coreAddresses.add('m-anna');
    const app = await renderApp({ path: '/receipts' });
    await click(await eventually(() => button(app.container, 'Widerrufen: Nr. 2026-0001')));
    const d = openDialog();
    await submit(d, 'Widerrufen');
    expect(server.callsTo('POST', /revoke$/)).toEqual([]);
    expect(field<HTMLTextAreaElement>(d, 'Grund des Widerrufs').getAttribute('aria-invalid')).toBe('true');
    await type(field<HTMLTextAreaElement>(d, 'Grund des Widerrufs'), 'Betrag falsch');
    expect(d.textContent).toContain('13 von 200 Zeichen');
    await submit(d, 'Widerrufen');
    expect(server.callsTo('POST', /revoke$/)).toEqual([]);
    await click(d.querySelector('input[type="checkbox"]'));
    await submit(d, 'Widerrufen');
    await until(() => app.text().includes(de('hint.reclaim_original')));
    expect(server.callsTo('POST', '/api/receipts/rec-1/revoke').map((c) => c.body)).toEqual([{ reason: 'Betrag falsch', confirm: true }]);
    expect(app.text()).toContain('Bestätigung Nr. 2026-0001 widerrufen.');
    // The reason is shown nowhere.
    expect(app.text()).not.toContain('Betrag falsch');

    await click(await eventually(() => button(app.container, 'Ersatz ausstellen für Nr. 2026-0001')));
    const r = openDialog();
    await submit(r, 'Weiter');
    expect(r.textContent).toContain('Bitte auswählen.');
    await type(field<HTMLSelectElement>(r, 'Zuwendung'), 'don-3');
    await submit(r, 'Weiter');
    await submit(r, 'Vorschau öffnen');
    await until(() => r.textContent!.includes('Schritt 2 von 2'));
    expect(server.callsTo('POST', '/api/receipts/preview')[0]!.body).toEqual({ donation_id: 'don-3', replaces_id: 'rec-1' });
    for (const b of r.querySelectorAll('input[type="checkbox"]')) await click(b);
    await submit(r, 'Ausstellen');
    await until(() => app.text().includes('Bestätigung Nr. 2026-0003 ausgestellt.'));
    expect(server.callsTo('POST', '/api/receipts')[0]!.body).toEqual({ donation_id: 'don-3', replaces_id: 'rec-1', confirm: true, liability_ack: true });
    await until(() => app.text().includes('widerrufen und ersetzt'));
    expect(queryButton(app.container, 'Ersatz ausstellen für Nr. 2026-0001')).toBeUndefined();
    // 2026-0002 is not replaced yet.
    expect(queryButton(app.container, 'Ersatz ausstellen für Nr. 2026-0002')).toBeDefined();
  });

  it('a replacement can also be a collective receipt', async () => {
    setUp();
    server.coreAddresses.add('m-anna');
    const app = await renderApp({ path: '/receipts' });
    await click(await eventually(() => button(app.container, 'Ersatz ausstellen für Nr. 2026-0002')));
    const r = openDialog();
    await click([...r.querySelectorAll('label')].find((l) => l.textContent === 'Sammelbestätigung über ein Jahr')!.querySelector('input'));
    await type(field<HTMLSelectElement>(r, 'Jahr'), '2026');
    await submit(r, 'Weiter');
    await submit(r, 'Vorschau öffnen');
    await until(() => server.callsTo('POST', '/api/receipts/collective/preview').length === 1);
    expect(server.callsTo('POST', '/api/receipts/collective/preview')[0]!.body).toEqual({ donor_id: 'donor-anna', year: 2026, replaces_id: 'rec-2' });
  });
});

describe('the restore', () => {
  function restored() {
    setUp();
    server.settings.restore_pending = true;
    server.settings.restored_at = '2025-06-01T10:00:00Z';
    server.settings.next_numbers = { '2025': 5, '2026': 3 };
  }

  it('the years run from the marker in Europe/Berlin to today', () => {
    expect(restoreYears('2025-06-01T10:00:00Z', '2026-11-24')).toEqual([2025, 2026]);
    // 23:30 UTC on New Year's Eve is already the new year in Berlin.
    expect(restoreYears('2025-12-31T23:30:00Z', '2026-11-24')).toEqual([2026]);
  });

  it('locks issuing and revoking, not printing, and sends value + 1 per year with restored_at unchanged', async () => {
    restored();
    const app = await renderApp({ path: '/receipts' });
    await until(() => app.text().includes('2026-0002'));
    expect(app.text()).toContain(de('restore.title'));
    expect(app.text()).toContain(de('lock.restore'));
    expect(button(app.container, 'Widerrufen: Nr. 2026-0001').hasAttribute('disabled')).toBe(true);
    expect(button(app.container, 'Ersatz ausstellen für Nr. 2026-0002').hasAttribute('disabled')).toBe(true);
    expect(button(app.container, 'Drucken: Nr. 2026-0001').hasAttribute('disabled')).toBe(false);
    const note = app.container.querySelector('[role="status"][id]')!;
    expect(button(app.container, 'Widerrufen: Nr. 2026-0001').getAttribute('aria-describedby')).toBe(note.id);

    await click(button(app.container, 'Nummern bestätigen'));
    const d = openDialog();
    expect([...d.querySelectorAll('label')].map((l) => l.textContent)).toEqual(['Höchste Nummer auf Papier 2025', 'Höchste Nummer auf Papier 2026']);
    // Empty at first, the least value only as hint: the number comes from the paper.
    expect(field(d, 'Höchste Nummer auf Papier 2025').value).toBe('');
    expect(field(d, 'Höchste Nummer auf Papier 2026').value).toBe('');
    expect(d.textContent).toContain('mindestens 4');
    await submit(d, 'Bestätigen');
    expect(server.callsTo('POST', '/api/receipts/restore-ack')).toEqual([]);
    expect(field(d, 'Höchste Nummer auf Papier 2025').getAttribute('aria-invalid')).toBe('true');
    expect(field(d, 'Höchste Nummer auf Papier 2026').getAttribute('aria-invalid')).toBe('true');
    await until(() => document.activeElement === field(d, 'Höchste Nummer auf Papier 2025'));
    await type(field(d, 'Höchste Nummer auf Papier 2025'), '3');
    await type(field(d, 'Höchste Nummer auf Papier 2026'), '7');
    await submit(d, 'Bestätigen');
    expect(server.callsTo('POST', '/api/receipts/restore-ack')).toEqual([]);
    expect(field(d, 'Höchste Nummer auf Papier 2025').getAttribute('aria-invalid')).toBe('true');
    expect(field(d, 'Höchste Nummer auf Papier 2026').getAttribute('aria-invalid')).toBeNull();
    await until(() => document.activeElement === field(d, 'Höchste Nummer auf Papier 2025'));
    expect(d.textContent).toContain('ab 4');
    await type(field(d, 'Höchste Nummer auf Papier 2025'), '4');
    await submit(d, 'Bestätigen');
    await until(() => app.text().includes(de('restore.done')));
    expect(server.callsTo('POST', '/api/receipts/restore-ack').map((c) => c.body)).toEqual([
      { restored_at: '2025-06-01T10:00:00Z', next_numbers: { '2025': 5, '2026': 8 }, confirm: true },
    ]);
    expect(app.text()).not.toContain(de('restore.title'));
    await until(() => !button(app.container, 'Widerrufen: Nr. 2026-0001').hasAttribute('disabled'));
  });

  it('shows the banner on every page; without spenden.bestaetigen only the text', async () => {
    restored();
    server.rights = [RIGHT_READ, RIGHT_MANAGE];
    for (const path of ['/', '/donors', '/import', '/settings', '/receipts']) {
      const app = await renderApp({ path });
      await until(() => app.text().includes(de('restore.title')));
      expect(app.text()).toContain(de('restore.askConfirm'));
      expect(queryButton(app.container, 'Nummern bestätigen')).toBeUndefined();
    }
  });

  it('on the donations the buttons to issue are off with the reason', async () => {
    restored();
    const app = await renderApp({ path: '/' });
    const b = await eventually(() => labelled(app.container, issueErika));
    expect(b.hasAttribute('disabled')).toBe(true);
    expect(document.getElementById(b.getAttribute('aria-describedby')!)?.textContent).toContain(de('lock.restore'));
  });
});

describe('locks ahead of the server', () => {
  it.each([
    [
      'setup',
      (s: FakeServer): void => {
        s.settings.backup_confirmed_at = null;
      },
      'lock.setup',
    ],
    [
      'key',
      (s: FakeServer): void => {
        s.settings.key_state = 'key_unavailable';
      },
      'lock.key_unavailable',
    ],
    [
      'notice',
      (s: FakeServer): void => {
        s.status = { state: 'expired', valid_until: '2026-03-01', warn_from: null, basis_id: 'ex-1' };
      },
      'lock.exemption_expired',
    ],
  ] as const)('%s: issuing is off with text and a link to the settings, printing is not', async (_, change, text) => {
    setUp();
    change(server);
    const app = await renderApp({ path: '/donor?id=donor-anna' });
    const b = await eventually(() => button(app.container, 'Sammelbestätigung ausstellen'));
    expect(b.hasAttribute('disabled')).toBe(true);
    const note = document.getElementById(b.getAttribute('aria-describedby')!)!;
    expect(note.textContent).toContain(de(text));
    expect(note.querySelector('a[href="/settings"]')).not.toBeNull();
    const receipts = await renderApp({ path: '/receipts' });
    await until(() => receipts.text().includes('2026-0001'));
    expect(button(receipts.container, 'Drucken: Nr. 2026-0001').hasAttribute('disabled')).toBe(false);
    expect(button(receipts.container, 'Widerrufen: Nr. 2026-0001').hasAttribute('disabled')).toBe(false);
  });
});
