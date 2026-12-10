import { describe, expect, it } from 'vitest';
import { errorOf } from './test/book';
import { FakeServer } from './test/fake-server';
import { answer, button, click, field, openDialog, queryButton, renderApp, submit, type, until } from './test/helpers';
import { settle, status } from './test/setup-ui';
import { RIGHT_SETUP } from './types';

function server() {
  const s = new FakeServer();
  s.rights = [...s.rights, RIGHT_SETUP];
  return s;
}

const opened = (s: FakeServer) => s.callsTo('POST', '/api/years');

async function openSettings() {
  const app = await renderApp({ path: '/settings' });
  await until(() => !!app.container.querySelector('#years-title') && !app.text().includes('Wird geladen'));
  return app;
}

describe('fiscal years', () => {
  it('without a year: the first year, checked before it is sent, after a question', async () => {
    const s = server();
    s.years = [];
    const app = await openSettings();
    const first = field(app.container, 'Erstes Jahr');
    expect(first.value).toBe('2026');
    for (const bad of ['1999', '2027', 'abcd', '']) {
      await type(first, bad);
      await click(button(app.container, 'Geschäftsjahr eröffnen'));
      await settle();
      expect(errorOf(first)).toBe('Bitte ein Jahr von 2000 bis 2026 eingeben.');
      expect(document.activeElement).toBe(first);
      expect(() => openDialog()).toThrow();
    }
    await type(first, '2024');
    await click(button(app.container, 'Geschäftsjahr eröffnen'));
    expect(errorOf(first)).toBe('');
    const dialog = openDialog();
    expect(dialog.textContent).toContain('Geschäftsjahr 2024 eröffnen?');
    expect(dialog.textContent).toContain('lässt sich nie wieder löschen. Als nächstes kannst du danach das Jahr 2025 eröffnen.');
    expect(opened(s)).toEqual([]);
    await click(button(dialog, 'Jahr 2024 eröffnen'));
    await until(() => status(app.container).includes('Geschäftsjahr 2024 eröffnet.'));
    expect(opened(s).map((c) => c.body)).toEqual([{ year: 2024 }]);
    await until(() => !!queryButton(app.container, 'Jahr 2025 eröffnen'));
    expect(app.text()).toContain('offen · eröffnet am');
  });

  it('with years: exactly the next one, not beyond next year; cancel sends nothing', async () => {
    const s = server();
    const app = await openSettings();
    const next = button(app.container, 'Jahr 2027 eröffnen');
    await click(next);
    await click(button(openDialog(), 'Abbrechen'));
    await settle();
    expect(opened(s)).toEqual([]);
    expect(document.activeElement).toBe(next);
    await click(next);
    await click(button(openDialog(), 'Jahr 2027 eröffnen'));
    await until(() => status(app.container).includes('Geschäftsjahr 2027 eröffnet.'));
    expect(opened(s).map((c) => c.body)).toEqual([{ year: 2027 }]);
    // 2028 would lie beyond next year.
    await until(() => app.text().includes('Das Jahr 2028 lässt sich ab dem 1.1.2027 eröffnen.'));
    expect(queryButton(app.container, 'Jahr 2028 eröffnen')).toBeUndefined();
  });

  for (const [code, status, text] of [
    ['year_exists', 409, 'Dieses Geschäftsjahr ist schon eröffnet.'],
    ['year_not_next', 409, 'Eröffnen lässt sich nur das Jahr direkt nach dem letzten.'],
    ['invalid', 400, 'Das Jahr passt nicht'],
  ] as const) {
    it(`${code} shows its text in the question`, async () => {
      const s = server();
      s.failNext('POST', /^\/api\/years$/, status, code);
      const app = await openSettings();
      await click(button(app.container, 'Jahr 2027 eröffnen'));
      await click(button(openDialog(), 'Jahr 2027 eröffnen'));
      await until(() => openDialog().textContent!.includes(text));
      expect(openDialog().querySelector('[role="alert"]')).not.toBeNull();
    });
  }

  it('the buttons of the question are off while the call runs; it goes out once', async () => {
    const s = server();
    const app = await openSettings();
    await click(button(app.container, 'Jahr 2027 eröffnen'));
    let release!: () => void;
    s.hold = new Promise((r) => (release = r));
    await click(button(openDialog(), 'Jahr 2027 eröffnen'));
    const dialog = openDialog();
    expect((button(dialog, 'Jahr 2027 eröffnen') as HTMLButtonElement).disabled).toBe(true);
    expect((button(dialog, 'Abbrechen') as HTMLButtonElement).disabled).toBe(true);
    await click(button(dialog, 'Jahr 2027 eröffnen'));
    s.hold = null;
    release();
    await until(() => status(app.container).includes('Geschäftsjahr 2027 eröffnet.'));
    expect(opened(s)).toHaveLength(1);
  });
});

describe('settings', () => {
  it('saves small_business and notify_role; an empty role is null', async () => {
    const s = server();
    s.settings.notify_role = 'kassenwart';
    const app = await openSettings();
    const role = field(app.container, 'Funktion für Benachrichtigungen');
    expect(role.value).toBe('kassenwart');
    expect(role.placeholder).toBe('vorstand');
    await answer(app.container, 'Ist der Verein Kleinunternehmer?', false);
    await type(role, '');
    // The lights hang on the settings: a cached overview is stale after saving.
    app.client.setQueryData(['overview', 2026], {});
    await submit(app.container, 'Speichern');
    await until(() => status(app.container).includes('Einstellungen gespeichert.'));
    expect(app.client.getQueryState(['overview', 2026])?.isInvalidated).toBe(true);
    expect(s.callsTo('PUT', '/api/settings').map((c) => c.body)).toEqual([{ small_business: false, notify_role: null }]);
    await type(role, ' kassenwart ');
    await submit(app.container, 'Speichern');
    await until(() => s.callsTo('PUT', '/api/settings').length === 2);
    expect(s.callsTo('PUT', '/api/settings')[1]!.body).toEqual({ small_business: false, notify_role: 'kassenwart' });
  });

  it('a role of the wrong form stays at the field; unknown_role stands at the field with the focus', async () => {
    const s = server();
    const app = await openSettings();
    const role = field(app.container, 'Funktion für Benachrichtigungen');
    await type(role, 'Vorstand!');
    await submit(app.container, 'Speichern');
    await settle();
    expect(errorOf(role)).toContain('Kleinbuchstaben, Ziffern und Bindestrich');
    expect(document.activeElement).toBe(role);
    expect(s.callsTo('PUT', '/api/settings')).toEqual([]);
    await type(role, 'jugendwart');
    await submit(app.container, 'Speichern');
    await until(() => errorOf(role).includes('Diese Funktion gibt es im Verein nicht.'));
    await settle();
    expect(document.activeElement).toBe(role);
    expect(app.container.querySelector('[role="alert"]')).toBeNull();
  });

  it('core_unavailable is a message, not at the field', async () => {
    const s = server();
    s.coreDown = true;
    const app = await openSettings();
    const role = field(app.container, 'Funktion für Benachrichtigungen');
    await type(role, 'kassenwart');
    await submit(app.container, 'Speichern');
    await until(() => !!app.container.querySelector('[role="alert"]'));
    expect(app.container.querySelector('[role="alert"]')!.textContent).toContain('VereinOS antwortet gerade nicht.');
    expect(errorOf(role)).toBe('');
  });

  it('marks a card "erledigt" only once it has something', async () => {
    const s = server();
    s.accounts = [];
    s.categories = [];
    const app = await openSettings();
    await until(() => app.text().includes('Konten: 0') && app.text().includes('Kategorien: 0'));
    expect(app.text()).not.toContain('erledigt');
  });

  it('shows the cards with their counts and the help', async () => {
    server();
    const app = await openSettings();
    await until(() => app.text().includes('Konten: 2'));
    const accounts = [...app.container.querySelectorAll('a')].find((a) => a.textContent?.startsWith('2. Konten und Anfangsbestände'));
    const categories = [...app.container.querySelectorAll('a')].find((a) => a.textContent?.startsWith('3. Kategorien und Kostenstellen'));
    expect(accounts?.getAttribute('href')).toBe('/accounts');
    expect(categories?.getAttribute('href')).toBe('/categories');
    expect(categories?.textContent).toContain('Kategorien: 5 · Kostenstellen: 1');
    expect(accounts?.textContent).toContain('erledigt');
    expect(categories?.textContent).toContain('erledigt');
    // The order of the setup: the year first, then the accounts, then the categories.
    const text = app.text();
    expect(text).toContain('Die Reihenfolge: 1. Geschäftsjahr eröffnen, 2. Konten mit Anfangsbestand anlegen, 3. Kategorien wählen.');
    const years = app.container.querySelector('#years-title')!;
    expect(years.textContent).toBe('1. Geschäftsjahr');
    expect(years.compareDocumentPosition(accounts!) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(text.indexOf('2. Konten und')).toBeLessThan(text.indexOf('3. Kategorien und'));
    expect(text.indexOf('3. Kategorien und')).toBeLessThan(text.indexOf('Funktion für Benachrichtigungen'));
    expect(button(app.container, 'Hilfe').getAttribute('href')).toBe('https://verein.example/hilfe/finanzen-einrichten');
    await click(accounts);
    await until(() => app.path() === '/accounts');
  });
});
