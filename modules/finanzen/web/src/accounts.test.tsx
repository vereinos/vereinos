import { act } from 'react';
import { describe, expect, it, vi } from 'vitest';
import de from './locales/de.json';
import { errorOf } from './test/book';
import { bank, FakeServer } from './test/fake-server';
import { button, click, field, openDialog, plain, queryButton, renderApp, submit, type, until } from './test/helpers';
import { choose, settle, status } from './test/setup-ui';
import { setWide } from './test/setup';
import { RIGHT_SETUP } from './types';

function server() {
  const s = new FakeServer();
  s.rights = [...s.rights, RIGHT_SETUP];
  return s;
}

async function openAccounts(path = '/accounts') {
  const app = await renderApp({ path });
  await until(() => app.text().includes('K1 · Girokonto') || app.text().includes('Girokonto'));
  return app;
}

const posts = (s: FakeServer) => s.callsTo('POST', '/api/accounts');
const patches = (s: FakeServer) => s.callsTo('PATCH', /^\/api\/accounts\//);
const openings = (s: FakeServer) => s.callsTo('PUT', /\/opening\//);

describe('accounts', () => {
  for (const wide of [false, true]) {
    it(`lists code, name, kind, mode, area, IBAN digits, state and opening (${wide ? 'table' : 'cards'})`, async () => {
      setWide(wide);
      const s = server();
      s.accounts[0]!.iban_last4 = '4711';
      s.accounts.push({ ...s.accounts[1]!, id: 'acc-old', code: 'B2', name: 'Alte Kasse', cash_mode: 'OPEN_TILL', active: false, opening_cents: null });
      const app = await openAccounts();
      const text = plain(app.text());
      for (const want of ['Girokonto', 'IBAN …4711', 'Barkasse', 'Einzelaufzeichnung', 'offene Ladenkasse', 'Bereich: ideeller Bereich', 'kein Vorschlag für den Bereich', 'aktiv', 'deaktiviert', '1.000,00 €', 'nicht gesetzt']) {
        expect(text, want).toContain(want);
      }
      expect(app.container.querySelector(wide ? 'table' : 'ul li')).not.toBeNull();
      expect(s.callsTo('GET', /^\/api\/accounts/).at(-1)!.path).toBe('/api/accounts?year=2026');
      await type(field<HTMLSelectElement>(app.container, 'Jahr'), '2025');
      await until(() => s.callsTo('GET', '/api/accounts?year=2025').length > 0);
      expect(app.path()).toBe('/accounts?year=2025');
    });
  }

  it('creating a cash box asks for its mode; a bank account sends none', async () => {
    const s = server();
    const app = await openAccounts();
    const create = button(app.container, 'Konto anlegen');
    await click(create);
    let dialog = openDialog();
    await submit(dialog, 'Anlegen');
    await settle();
    expect(errorOf(field(dialog, 'Kürzel'))).toContain('vorn ein Großbuchstabe');
    expect(errorOf(field(dialog, 'Name'))).toBe('Bitte einen Namen mit 1 bis 60 Zeichen eingeben.');
    expect(dialog.textContent).toContain('Bitte wählen: Girokonto oder Barkasse.');
    expect(document.activeElement).toBe(field(dialog, 'Kürzel'));
    await type(field(dialog, 'Kürzel'), 'b3');
    expect(field(dialog, 'Kürzel').value).toBe('B3');
    await type(field(dialog, 'Name'), 'Thekenkasse');
    await choose(dialog, 'Art', 'Barkasse');
    expect(() => field(dialog, 'Letzte 4 Ziffern der IBAN (optional)')).toThrow();
    await submit(dialog, 'Anlegen');
    expect(dialog.textContent).toContain('Bitte wählen, wie die Barkasse geführt wird.');
    expect(dialog.textContent).toContain('offene Ladenkasse');
    expect(dialog.textContent).toContain('Die Einnahmen eines Tages ergeben sich aus der Zählung am Abend');
    expect(posts(s)).toEqual([]);
    await choose(dialog, 'Wie wird die Barkasse geführt?', 'offene Ladenkasse');
    await type(field<HTMLSelectElement>(dialog, 'Vorschlag für den Bereich'), 'WGB');
    await submit(dialog, 'Anlegen');
    await until(() => status(app.container).includes('Konto B3 angelegt.'));
    expect(posts(s).map((c) => c.body)).toEqual([{ code: 'B3', name: 'Thekenkasse', kind: 'CASH', cash_mode: 'OPEN_TILL', default_area: 'WGB', iban_last4: null }]);
    await until(() => app.text().includes('B3 · Thekenkasse'));
    await settle();
    expect(document.activeElement).toBe(create);

    await click(button(app.container, 'Konto anlegen'));
    dialog = openDialog();
    await type(field(dialog, 'Kürzel'), 'K2');
    await type(field(dialog, 'Name'), 'Tagesgeld');
    await choose(dialog, 'Art', 'Barkasse');
    await choose(dialog, 'Wie wird die Barkasse geführt?', 'Einzelaufzeichnung');
    await choose(dialog, 'Art', 'Girokonto');
    for (const bad of ['123', '12a4', '12345']) {
      await type(field(dialog, 'Letzte 4 Ziffern der IBAN (optional)'), bad);
      await submit(dialog, 'Anlegen');
      expect(errorOf(field(dialog, 'Letzte 4 Ziffern der IBAN (optional)'))).toBe('Genau 4 Ziffern, oder das Feld leer lassen.');
    }
    await type(field(dialog, 'Letzte 4 Ziffern der IBAN (optional)'), '0815');
    await submit(dialog, 'Anlegen');
    await until(() => posts(s).length === 2);
    expect(posts(s)[1]!.body).toEqual({ code: 'K2', name: 'Tagesgeld', kind: 'BANK', cash_mode: null, default_area: 'IDEELL', iban_last4: '0815' });
  });

  it('checks the code against ^[A-Z][A-Z0-9]{0,4}$', async () => {
    const s = server();
    const app = await openAccounts();
    await click(button(app.container, 'Konto anlegen'));
    const dialog = openDialog();
    await type(field(dialog, 'Name'), 'Konto');
    await choose(dialog, 'Art', 'Girokonto');
    for (const code of ['1K', 'K-1', 'KÄ', 'K 1']) {
      await type(field(dialog, 'Kürzel'), code);
      await submit(dialog, 'Anlegen');
      expect(errorOf(field(dialog, 'Kürzel')), code).toContain('vorn ein Großbuchstabe');
    }
    expect(posts(s)).toEqual([]);
    // maxLength keeps a sixth character out of the field.
    expect(field(dialog, 'Kürzel').maxLength).toBe(5);
    await type(field(dialog, 'Kürzel'), 'KASSE');
    await submit(dialog, 'Anlegen');
    await until(() => posts(s).length === 1);
    expect(posts(s)[0]!.body.code).toBe('KASSE');
  });

  for (const [code, text] of [
    ['code_exists', 'Dieses Kürzel hat schon ein anderes Konto.'],
    ['too_many_accounts', 'Es gibt schon 50 Konten'],
  ] as const) {
    it(`${code} shows its text and keeps the dialog`, async () => {
      const s = server();
      s.failNext('POST', /^\/api\/accounts$/, 409, code);
      const app = await openAccounts();
      await click(button(app.container, 'Konto anlegen'));
      const dialog = openDialog();
      await type(field(dialog, 'Kürzel'), 'K1');
      await type(field(dialog, 'Name'), 'Zweites Girokonto');
      await choose(dialog, 'Art', 'Girokonto');
      await submit(dialog, 'Anlegen');
      await until(() => dialog.textContent!.includes(text));
      expect(openDialog()).toBe(dialog);
    });
  }

  it('changing sends only what changed; code and kind are read only', async () => {
    const s = server();
    const app = await openAccounts();
    const edit = button(app.container, 'Konto K1 ändern');
    await click(edit);
    const dialog = openDialog();
    expect(dialog.textContent).toContain('Konto K1 ändern');
    expect(() => field(dialog, 'Kürzel')).toThrow();
    expect(dialog.textContent).toContain('Kürzel');
    expect(dialog.textContent).toContain('Lässt sich nicht ändern.');
    expect(dialog.querySelectorAll('input[type="radio"]')).toHaveLength(0);
    // Nothing changed: nothing sent.
    await submit(dialog, 'Speichern');
    expect(patches(s)).toEqual([]);
    expect(() => openDialog()).toThrow();
    await click(edit);
    const again = openDialog();
    await type(field(again, 'Name'), 'Girokonto Sparkasse');
    await type(field(again, 'Letzte 4 Ziffern der IBAN (optional)'), '4711');
    await submit(again, 'Speichern');
    await until(() => status(app.container).includes('Konto K1 gespeichert.'));
    expect(patches(s).map((c) => [c.path, c.body])).toEqual([['/api/accounts/acc-bank', { name: 'Girokonto Sparkasse', iban_last4: '4711' }]]);
    await settle();
    expect(document.activeElement).toBe(button(app.container, 'Konto K1 ändern'));
  });

  it('deactivating asks first, reactivating too', async () => {
    const s = server();
    const app = await openAccounts();
    await click(button(app.container, 'Konto B1 ändern'));
    await click(button(openDialog(), 'Deaktivieren'));
    const question = openDialog();
    expect(question.textContent).toContain('Konto B1 deaktivieren?');
    expect(question.textContent).toContain('Seine Buchungen bleiben stehen; du kannst es später wieder aktivieren.');
    expect(question.textContent).not.toContain('zweite Person');
    expect(patches(s)).toEqual([]);
    await click(button(question, 'Deaktivieren'));
    await until(() => status(app.container).includes('Konto B1 deaktiviert.'));
    expect(patches(s).map((c) => c.body)).toEqual([{ active: false }]);
    await click(button(app.container, 'Konto B1 ändern'));
    await click(button(openDialog(), 'Wieder aktivieren'));
    await click(button(openDialog(), 'Abbrechen'));
    expect(patches(s)).toHaveLength(1);
    await click(button(app.container, 'Konto B1 ändern'));
    await click(button(openDialog(), 'Wieder aktivieren'));
    await click(button(openDialog(), 'Wieder aktivieren'));
    await until(() => patches(s).length === 2);
    expect(patches(s)[1]!.body).toEqual({ active: true });
  });

  it('while a call runs the buttons of the dialog are off and it goes out once', async () => {
    const s = server();
    const app = await openAccounts();
    await click(button(app.container, 'Konto anlegen'));
    const dialog = openDialog();
    await type(field(dialog, 'Kürzel'), 'K9');
    await type(field(dialog, 'Name'), 'Sparbuch');
    await choose(dialog, 'Art', 'Girokonto');
    let release!: () => void;
    s.hold = new Promise((r) => (release = r));
    await submit(dialog, 'Anlegen');
    expect((button(dialog, 'Anlegen') as HTMLButtonElement).disabled).toBe(true);
    expect((button(dialog, 'Abbrechen') as HTMLButtonElement).disabled).toBe(true);
    await submit(dialog, 'Anlegen');
    s.hold = null;
    release();
    await until(() => status(app.container).includes('Konto K9 angelegt.'));
    expect(posts(s)).toHaveLength(1);
    expect(() => openDialog()).toThrow();
  });

  it('without a year: no opening balance, a way to the years', async () => {
    const s = server();
    s.years = [];
    const app = await renderApp({ path: '/accounts' });
    await until(() => app.text().includes('Noch kein Geschäftsjahr'));
    expect(queryButton(app.container, 'Anfangsbestand von K1 für 2026 setzen')).toBeUndefined();
    expect(button(app.container, 'Geschäftsjahr eröffnen').getAttribute('href')).toBe('/settings');
    expect(s.callsTo('GET', /^\/api\/accounts/).at(-1)!.path).toBe('/api/accounts');
  });
});

describe('opening balance', () => {
  async function openOpening(code: string) {
    const app = await openAccounts();
    const trigger = button(app.container, `Anfangsbestand von ${code} für 2026 setzen`);
    await click(trigger);
    return { app, trigger, dialog: openDialog() };
  }

  it('a bank account may be below zero', async () => {
    const s = server();
    const { app, trigger, dialog } = await openOpening('K1');
    const amount = field(dialog, 'Betrag in Euro');
    expect(amount.value).toBe('1000,00');
    // The decimal keypad of iOS has no minus: a bank account gets the full keyboard.
    expect(amount.inputMode).toBe('text');
    expect(amount.getAttribute('autocapitalize')).toBe('off');
    expect(amount.getAttribute('spellcheck')).toBe('false');
    expect(dialog.textContent).toContain('Bestand laut Kontoauszug bzw. Zählung vom 31.12.');
    expect(button(dialog, 'Woher kommt der Anfangsbestand?').getAttribute('href')).toBe('https://verein.example/hilfe/finanzen-einrichten#anfangsbestand');
    await type(amount, '-12,50');
    await submit(dialog, 'Speichern');
    await until(() => status(app.container).includes('Anfangsbestand von K1 am 1.1.2026'));
    expect(openings(s).map((c) => [c.path, c.body])).toEqual([['/api/accounts/acc-bank/opening/2026', { amount_cents: -1250 }]]);
    await until(() => plain(app.text()).includes('\u221212,50 € (überzogen)'));
    expect(plain(app.text())).not.toContain('-12,50 €');
    await settle();
    expect(document.activeElement).toBe(trigger);
  });

  // The timer of the old restore ran before React drew the closed dialog: the button was inert and the focus fell to body.
  it('after saving the focus is back on the button without any timer, never while a dialog stands', async () => {
    const s = server();
    s.accounts.push(bank({ id: 'acc-e3', code: 'E3', name: 'Spendenkonto' }));
    const { app, trigger, dialog } = await openOpening('E3');
    await type(field(dialog, 'Betrag in Euro'), '250,00');
    // Every focus() call notes whether a modal dialog still stands (the browser would ignore it: the page is inert).
    const real = HTMLElement.prototype.focus;
    const calls: boolean[] = [];
    HTMLElement.prototype.focus = function (this: HTMLElement, options?: FocusOptions) {
      calls.push(document.querySelector('dialog[open]') !== null);
      real.call(this, options);
    };
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout', 'setInterval', 'clearInterval', 'setImmediate', 'clearImmediate'] });
    try {
      // Without flush(): it would run the due fake timers. Only promises settle here, the clock stands.
      const save = button(dialog, 'Speichern');
      await act(async () => save.click());
      for (let i = 0; i < 200 && !status(app.container).includes('Anfangsbestand von E3 am 1.1.2026'); i++) {
        await act(async () => {
          await Promise.resolve();
        });
      }
      expect(status(app.container)).toContain('Anfangsbestand von E3 am 1.1.2026');
      expect(openings(s).map((c) => c.path)).toEqual(['/api/accounts/acc-e3/opening/2026']);
      expect(document.querySelector('dialog[open]')).toBeNull();
      expect(document.activeElement).toBe(trigger);
      expect(button(app.container, 'Anfangsbestand von E3 für 2026 setzen')).toBe(trigger);
      expect(calls).toContain(false);
      expect(calls).not.toContain(true);
    } finally {
      HTMLElement.prototype.focus = real;
      vi.useRealTimers();
    }
  });

  it('a cash box not; more than 100 000 000 000 cents neither', async () => {
    const s = server();
    const { dialog } = await openOpening('B1');
    const amount = field(dialog, 'Betrag in Euro');
    expect(amount.inputMode).toBe('decimal');
    for (const [text, error] of [
      ['-12,50', 'Eine Barkasse kann nicht im Minus stehen.'],
      ['1000000000,01', 'Höchstens 1 Milliarde Euro.'],
      ['99999999999999', 'Höchstens 1 Milliarde Euro.'],
      ['12,505', 'Bitte einen Betrag in Euro mit höchstens zwei Nachkommastellen eingeben, z. B. 12,50.'],
      ['', 'Bitte einen Betrag eingeben.'],
    ] as const) {
      await type(amount, text);
      await submit(dialog, 'Speichern');
      await settle();
      expect(errorOf(amount), text).toBe(error);
      expect(document.activeElement).toBe(amount);
    }
    expect(openings(s)).toEqual([]);
    await type(amount, '1000000000');
    await submit(dialog, 'Speichern');
    await until(() => openings(s).length === 1);
    expect(openings(s)[0]!.body).toEqual({ amount_cents: 100_000_000_000 });
  });

  it('opening_locked shows its text and the list keeps the old amount', async () => {
    const s = server();
    const { app, dialog } = await openOpening('K1');
    // Booked by someone else while the dialog is open.
    s.addEntry({ account_id: 'acc-bank', text: 'Beitrag' });
    await type(field(dialog, 'Betrag in Euro'), '77,00');
    await submit(dialog, 'Speichern');
    await until(() => dialog.textContent!.includes('darum ist der Anfangsbestand gesperrt. Stimmt er nicht, gleiche den Unterschied mit einer Korrekturbuchung aus.'));
    await click(button(dialog, 'Abbrechen'));
    expect(plain(app.text())).toContain('1.000,00 €');
    expect(plain(app.text())).not.toContain('77,00 €');
  });

  for (const wide of [false, true]) {
    it(`an account booked in the year opens no dialog and says why (${wide ? 'table' : 'cards'})`, async () => {
      setWide(wide);
      const s = server();
      s.addEntry({ account_id: 'acc-bank', text: 'Beitrag' });
      const app = await openAccounts();
      await until(() => app.text().includes('gebucht, Anfangsbestand bleibt'));
      expect(queryButton(app.container, 'Anfangsbestand von K1 für 2026 setzen')).toBeUndefined();
      expect(queryButton(app.container, 'Anfangsbestand von B1 für 2026 setzen')).toBeDefined();
      expect(plain(app.text())).toContain('1.000,00 €');
      expect(document.querySelector('dialog[open]')).toBeNull();
    });
  }

  it('the actions of the table stay in one line', async () => {
    setWide(true);
    server();
    const app = await openAccounts();
    const cells = [...app.container.querySelectorAll('td[data-account-actions]')];
    expect(cells.length).toBe(2);
    for (const c of cells) {
      expect(c.className).toContain('whitespace-nowrap');
      expect(c.firstElementChild!.className).toContain('flex-nowrap');
    }
  });
});

describe('the menu', () => {
  it('marks "Einrichten" on /settings, /accounts, /categories and /setup', async () => {
    server();
    for (const path of ['/settings', '/accounts', '/categories', '/setup']) {
      const app = await renderApp({ path });
      await until(() => !!app.container.querySelector('vos-nav a[aria-current="page"]'));
      expect(app.container.querySelector('vos-nav a[aria-current="page"]')!.textContent).toBe('Einrichten');
      expect(app.container.querySelector('vos-nav a[aria-current="page"]')!.getAttribute('icon')).toBe('settings');
    }
  });
});

describe('sub cash boxes', () => {
  const puts = (s: FakeServer) => s.callsTo('PUT', /\/sub-cash$/);
  const box = (dialog: HTMLElement, label: string) => field(dialog, label);

  for (const wide of [false, true]) {
    it(`shows the roles of each account, a role gone by its ID (${wide ? 'table' : 'cards'})`, async () => {
      setWide(wide);
      const s = server();
      s.assignments = [{ account_id: 'acc-cash', role_ids: ['kassenwart', 'weg'] }];
      const app = await openAccounts();
      await until(() => app.text().includes('Kassenwart'));
      const text = app.text();
      expect(text).toContain(wide ? 'Kassenwart, weg (gibt es nicht mehr)' : 'Teilkasse: Kassenwart, weg (gibt es nicht mehr)');
      expect(text).toContain(wide ? 'keine' : 'Teilkasse: keine');
      expect(queryButton(app.container, 'Funktionen zuordnen für K1')).toBeDefined();
      expect(app.container.querySelector('a[href$="/hilfe/finanzen-einrichten#teilkassen"]')).not.toBeNull();
    });
  }

  it('assigns a role and sends role_ids once; a role gone can be deselected', async () => {
    setWide(false);
    const s = server();
    s.roles.push({ id: 'abteilungskasse', name: 'Abteilungskasse' });
    s.assignments = [{ account_id: 'acc-cash', role_ids: ['weg'] }];
    const app = await openAccounts();
    await click(button(app.container, 'Funktionen zuordnen für B1'));
    const dialog = openDialog();
    await until(() => dialog.textContent!.includes('Abteilungskasse'));
    expect(dialog.textContent).toContain(
      'Ordne nur Funktionen zu, die selbst das Recht „Nur zugeordnete Kassen führen“ haben – sonst sieht die Person die Kasse nicht.',
    );
    expect(dialog.querySelector('a[href$="/hilfe/finanzen-einrichten#teilkassen"]')).not.toBeNull();
    // The way there in three steps, with the role management of the core.
    expect([...dialog.querySelectorAll('ol li')].map((li) => li.textContent)).toEqual([de.subCashDialog.step1, de.subCashDialog.step2, de.subCashDialog.step3]);
    const roles = dialog.querySelector<HTMLAnchorElement>('a[href="https://verein.example/verwaltung/rollen"]');
    expect(roles?.textContent).toBe('Funktionen verwalten');
    expect(roles?.target).toBe('_blank');
    expect(dialog.querySelector('a[href="https://verein.example/hilfe/rollen#anlegen"]')).not.toBeNull();
    expect(dialog.textContent).not.toContain('Kern');
    expect(dialog.textContent).toContain(de.subCashDialog.goneHint);
    expect(box(dialog, 'weg – gibt es nicht mehr').checked).toBe(true);
    await click(box(dialog, 'weg – gibt es nicht mehr'));
    await click(box(dialog, 'Abteilungskasse'));
    let release!: () => void;
    s.hold = new Promise((r) => (release = r));
    await submit(dialog, 'Speichern');
    await submit(dialog, 'Speichern');
    s.hold = null;
    release();
    await until(() => app.text().includes('Funktionen für B1 gespeichert.'));
    expect(app.text()).toContain('bis zu einer Minute');
    expect(app.text()).toContain('Prüfe danach mit der Person, ob sie die Kasse sieht.');
    expect(puts(s)).toHaveLength(1);
    expect(puts(s)[0]!.path).toBe('/api/accounts/acc-cash/sub-cash');
    expect(puts(s)[0]!.body).toEqual({ role_ids: ['abteilungskasse'] });
    await until(() => app.text().includes('Teilkasse: Abteilungskasse'));
  });

  it('allows 8 roles: the 9th box is off until one is deselected', async () => {
    const s = server();
    s.roles = Array.from({ length: 10 }, (_, i) => ({ id: `rolle-${i + 1}`, name: `Rolle ${i + 1}` }));
    const app = await openAccounts();
    await click(button(app.container, 'Funktionen zuordnen für K1'));
    const dialog = openDialog();
    await until(() => dialog.textContent!.includes('Rolle 10'));
    for (let i = 1; i <= 8; i++) await click(box(dialog, `Rolle ${i}`));
    expect(box(dialog, 'Rolle 9').disabled).toBe(true);
    expect(box(dialog, 'Rolle 10').disabled).toBe(true);
    expect(box(dialog, 'Rolle 8').disabled).toBe(false);
    // The box says itself why it is off.
    const note = document.getElementById(box(dialog, 'Rolle 9').getAttribute('aria-describedby')!);
    expect(note?.textContent).toBe('Grenze erreicht');
    expect(box(dialog, 'Rolle 8').getAttribute('aria-describedby')).toBeNull();
    await click(box(dialog, 'Rolle 8'));
    expect(box(dialog, 'Rolle 9').disabled).toBe(false);
    expect(dialog.textContent).not.toContain('Grenze erreicht');
  });

  it.each([
    [422, 'unknown_role', 'Eine der Funktionen gibt es im Verein nicht mehr.'],
    [409, 'too_many_roles', 'Höchstens 8 Funktionen je Konto.'],
    [503, 'core_unavailable', 'VereinOS antwortet gerade nicht. Gespeichert ist nichts'],
  ])('%i %s stands in the dialog', async (status, code, text) => {
    const s = server();
    const app = await openAccounts();
    await click(button(app.container, 'Funktionen zuordnen für K1'));
    const dialog = openDialog();
    await until(() => dialog.textContent!.includes('Kassenwart'));
    await click(box(dialog, 'Kassenwart'));
    s.failNext('PUT', /\/sub-cash$/, status, code);
    await submit(dialog, 'Speichern');
    await until(() => dialog.querySelector('[role="alert"]')?.textContent?.includes(text) ?? false);
    expect(openDialog()).toBe(dialog);
  });

  it('without any role: the steps stand above and the empty list points to them', async () => {
    const s = server();
    s.roles = [];
    const app = await openAccounts();
    await click(button(app.container, 'Funktionen zuordnen für K1'));
    const dialog = openDialog();
    await until(() => dialog.textContent!.includes(de.subCashDialog.noRoles));
    expect(dialog.querySelectorAll('ol li')).toHaveLength(3);
    expect(dialog.querySelector('a[href="https://verein.example/verwaltung/rollen"]')).not.toBeNull();
  });

  for (const wide of [false, true]) {
    it(`if only GET /api/sub-cash fails, the accounts stay usable (${wide ? 'table' : 'cards'})`, async () => {
      setWide(wide);
      const s = server();
      s.assignments = [{ account_id: 'acc-cash', role_ids: ['kassenwart'] }];
      s.failNext('GET', /^\/api\/sub-cash$/, 500);
      const app = await openAccounts();
      await until(() => app.text().includes(de.accounts.subCashFailed));
      expect(app.text()).toContain(wide ? de.accounts.subCashUnknownCell : de.accounts.subCashUnknown);
      expect(queryButton(app.container, 'Funktionen zuordnen für K1')).toBeUndefined();
      expect(queryButton(app.container, 'Konto K1 ändern')).toBeDefined();
      await click(button(app.container, 'Noch einmal'));
      await until(() => app.text().includes(wide ? 'Kassenwart' : 'Teilkasse: Kassenwart'));
      expect(app.text()).not.toContain(de.accounts.subCashFailed);
      expect(queryButton(app.container, 'Funktionen zuordnen für K1')).toBeDefined();
    });
  }

  it('without the core the dialog stays open with a message instead of the list', async () => {
    const s = server();
    s.coreDown = true;
    const app = await openAccounts();
    await click(button(app.container, 'Funktionen zuordnen für K1'));
    const dialog = openDialog();
    await until(() => dialog.querySelector('[role="alert"]')?.textContent?.includes('VereinOS antwortet gerade nicht') ?? false);
    expect(dialog.querySelector('input[type="checkbox"]')).toBeNull();
    expect(dialog.querySelector<HTMLButtonElement>('button[type="submit"]')!.disabled).toBe(true);
    s.coreDown = false;
    await click(button(dialog, 'Noch einmal'));
    await until(() => !!dialog.querySelector('input[type="checkbox"]'));
  });
});
