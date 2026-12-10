import { describe, expect, it } from 'vitest';
import { firstOpenStep, stepOf } from './lib/setup';
import { errorOf } from './test/book';
import { FakeServer } from './test/fake-server';
import { button, click, field, openDialog, plain, queryButton, renderApp, submit, type, until } from './test/helpers';
import { choose, status } from './test/setup-ui';
import { RIGHT_READ, RIGHT_SETUP } from './types';

const TITLES = ['Geschäftsjahr', 'Konten und Anfangsbestände', 'Kategorien', 'Einstellungen', 'Zusammenfassung'];
const ANCHORS = ['geschaeftsjahr', 'konten', 'kategorien', 'einstellungen', 'assistent'];

/** A server with the right to set up and the data of the fake (two years, K1 and B1 with openings, categories). */
function setupServer(): FakeServer {
  const server = new FakeServer();
  server.rights = [RIGHT_READ, RIGHT_SETUP];
  return server;
}

/** A server of a new treasury: no year, no account, no category, settings never saved. */
function emptyServer(): FakeServer {
  const server = setupServer();
  server.years = [];
  server.accounts = [];
  server.categories = [];
  server.settings.template = null;
  return server;
}

async function open(step: number) {
  const app = await renderApp({ path: `/setup?step=${step}` });
  await until(() => app.container.querySelector('h1')?.textContent === TITLES[step - 1]);
  return app;
}

const h1 = (root: HTMLElement) => root.querySelector('h1')!;

describe('setup wizard', () => {
  it('shows "Später" and "Jetzt nicht" on every step, the step as text, the hint and its help', async () => {
    setupServer();
    for (let step = 1; step <= 5; step++) {
      const app = await open(step);
      expect(queryButton(app.container, 'Später'), `step ${step}`).toBeDefined();
      expect(queryButton(app.container, 'Jetzt nicht'), `step ${step}`).toBeDefined();
      expect(queryButton(app.container, step === 5 ? 'Fertig' : 'Weiter'), `step ${step}`).toBeDefined();
      expect(app.text()).toContain(`Schritt ${step} von 5`);
      expect(app.text()).toContain('Jederzeit fortsetzen unter Vereinskasse → Einrichten oder Verwaltung → Module.');
      expect(app.container.querySelector(`a[href="https://verein.example/hilfe/finanzen-einrichten#${ANCHORS[step - 1]}"]`), `step ${step}`).not.toBeNull();
    }
  });

  it('reads the step from ?step=n, anything else is the first', () => {
    expect([null, '0', '6', 'x', '2.5', '3'].map(stepOf)).toEqual([1, 1, 1, 1, 1, 3]);
  });

  it('without ?step starts at the first open step, with every step done at the summary', () => {
    const all = { fiscal_year: true, accounts: true, categories: true, settings: true };
    expect(firstOpenStep({ ...all, fiscal_year: false, accounts: false })).toBe(1);
    expect(firstOpenStep({ ...all, accounts: false })).toBe(2);
    expect(firstOpenStep({ ...all, categories: false, settings: false })).toBe(3);
    expect(firstOpenStep({ ...all, settings: false })).toBe(4);
    expect(firstOpenStep(all)).toBe(5);
  });

  const allDone = () => {
    const server = setupServer();
    server.settings.updated_at = '2026-11-25T10:00:00Z';
  };
  it.each([
    ['a new treasury', emptyServer, 1],
    ['year, accounts and categories done', setupServer, 4],
    ['every step done', allDone, 5],
  ] as const)('/setup resumes for %s at step %i', async (_, prepare, step) => {
    prepare();
    const app = await renderApp({ path: '/setup' });
    await until(() => h1(app.container).textContent === TITLES[step - 1]);
    expect(app.text()).toContain(`Schritt ${step} von 5`);
  });

  it('an explicit ?step stays, even with every step done', async () => {
    const server = setupServer();
    server.settings.updated_at = '2026-11-25T10:00:00Z';
    const app = await open(1);
    expect(app.path()).toBe('/setup?step=1');
  });

  it('without ?step the start stays while a step gets done', async () => {
    emptyServer();
    const app = await renderApp({ path: '/setup' });
    await until(() => h1(app.container)?.textContent === TITLES[0]);
    await click(button(app.container, 'Geschäftsjahr eröffnen'));
    await click(button(openDialog(), 'Jahr 2026 eröffnen'));
    await until(() => app.text().includes('Das Geschäftsjahr 2026 ist eröffnet.'));
    expect(h1(app.container).textContent).toBe(TITLES[0]);
  });

  it('"Weiter" and "Zurück" put the step into the address and the focus on the heading', async () => {
    setupServer();
    const app = await open(1);
    await click(button(app.container, 'Weiter'));
    await until(() => h1(app.container).textContent === TITLES[1]);
    expect(app.path()).toBe('/setup?step=2');
    expect(document.activeElement).toBe(h1(app.container));
    await click(button(app.container, 'Zurück'));
    await until(() => h1(app.container).textContent === TITLES[0]);
    expect(app.path()).toBe('/setup?step=1');
    expect(document.activeElement).toBe(h1(app.container));
  });

  it.each([
    ['Später', 'later', 'Gespeichert: Du kannst jederzeit unter „Einrichten“ weitermachen.'],
    ['Jetzt nicht', 'dismissed', 'Die Einrichtung ist ausgeblendet.'],
    ['Fertig', 'done', 'Die Einrichtung ist als fertig gemerkt. Es fehlt noch: die Einstellungen.'],
  ])('"%s" sends %s and goes to the cash book with a message', async (label, state, message) => {
    const server = setupServer();
    const app = await open(label === 'Fertig' ? 5 : 2);
    await click(button(app.container, label));
    await until(() => app.path() === '/');
    expect(server.callsTo('PUT', '/api/setup').map((c) => c.body)).toEqual([{ state }]);
    expect(server.setupState).toBe(state);
    await until(() => status(app.container).includes(message));
  });

  it('"Fertig" with every step done says the setup is complete', async () => {
    const server = setupServer();
    server.settings.updated_at = '2026-11-25T10:00:00Z';
    const app = await open(5);
    await until(() => app.text().includes('Alles ist eingerichtet.'));
    await click(button(app.container, 'Fertig'));
    await until(() => status(app.container).includes('Die Einrichtung ist abgeschlossen.'));
    expect(app.text()).not.toContain('Es fehlt noch');
  });

  it('the message after "Später" stands on the empty cash book too', async () => {
    emptyServer();
    const app = await open(1);
    await click(button(app.container, 'Später'));
    await until(() => app.path() === '/');
    await until(() => status(app.container).includes('Gespeichert: Du kannst jederzeit unter „Einrichten“ weitermachen.'));
    expect(app.text()).toContain('Die Kasse ist noch nicht eingerichtet');
  });

  it('locks every button while a call runs', async () => {
    const server = setupServer();
    const app = await open(2);
    let release!: () => void;
    server.hold = new Promise((r) => (release = r));
    await click(button(app.container, 'Später'));
    const wizard = app.container.querySelector('[data-setup-wizard]')!;
    const buttons = [...wizard.querySelectorAll<HTMLButtonElement>('button[data-setup-action]')];
    expect(buttons.map((b) => b.dataset.setupAction)).toEqual(['back', 'next', 'later', 'notNow']);
    expect(buttons.every((b) => b.disabled)).toBe(true);
    server.hold = null;
    release();
    await until(() => app.path() === '/');
  });

  it('locks every button while the settings are saved', async () => {
    const server = setupServer();
    const app = await open(4);
    let release!: () => void;
    server.hold = new Promise((r) => (release = r));
    await click(button(app.container, 'Weiter'));
    const wizard = app.container.querySelector('[data-setup-wizard]')!;
    await until(() => [...wizard.querySelectorAll<HTMLButtonElement>('button[data-setup-action]')].every((b) => b.disabled));
    server.hold = null;
    release();
    await until(() => h1(app.container).textContent === 'Zusammenfassung');
  });

  it('a failed PUT stays on the step with a message', async () => {
    const server = setupServer();
    server.failNext('PUT', /^\/api\/setup$/, 500, 'internal');
    const app = await open(3);
    await click(button(app.container, 'Jetzt nicht'));
    await until(() => !!app.container.querySelector('[role="alert"]'));
    expect(app.path()).toBe('/setup?step=3');
    expect(button(app.container, 'Jetzt nicht')).not.toHaveProperty('disabled', true);
  });
});

describe('setup wizard steps', () => {
  it('step 1 opens the year of today and says so', async () => {
    const server = emptyServer();
    const app = await open(1);
    expect(app.text()).toContain('Noch ist kein Geschäftsjahr eröffnet.');
    await click(button(app.container, 'Geschäftsjahr eröffnen'));
    await click(button(openDialog(), 'Jahr 2026 eröffnen'));
    await until(() => app.text().includes('Das Geschäftsjahr 2026 ist eröffnet.'));
    expect(server.callsTo('POST', '/api/years').map((c) => c.body)).toEqual([{ year: 2026 }]);
    expect(status(app.container)).toContain('Geschäftsjahr 2026 eröffnet.');
    // The intro and help of the step stand above: no second visible heading, no next year to open.
    expect(app.container.querySelector('#years-title')!.className).toBe('sr-only');
    expect(queryButton(app.container, 'Jahr 2027 eröffnen')).toBeUndefined();
  });

  it('step 2 without an open year points back to step 1', async () => {
    emptyServer();
    const app = await open(2);
    await until(() => app.text().includes('Noch kein Geschäftsjahr'));
    expect(queryButton(app.container, 'Konto anlegen')).toBeUndefined();
    await click(button(app.container, 'Zu Schritt 1: Geschäftsjahr'));
    await until(() => h1(app.container).textContent === TITLES[0]);
    expect(app.path()).toBe('/setup?step=1');
  });

  it('step 2 creates an account; its opening balance shows in the list and the summary without a reload', async () => {
    const server = emptyServer();
    server.years = [{ year: 2026, state: 'OPEN', opened_at: '2026-01-01T10:00:00Z' }];
    const app = await open(2);
    await until(() => app.text().includes('Noch kein Konto'));
    await click(button(app.container, 'Konto anlegen'));
    let dialog = openDialog();
    await type(field(dialog, 'Kürzel'), 'K1');
    await type(field(dialog, 'Name'), 'Girokonto');
    await choose(dialog, 'Art', 'Girokonto');
    await submit(dialog, 'Anlegen');
    await until(() => app.text().includes('K1 · Girokonto'));
    expect(app.text()).toContain('Noch fehlt ein Konto oder bei einem Konto der Anfangsbestand für 2026.');
    await click(button(app.container, 'Anfangsbestand von K1 für 2026 setzen'));
    dialog = openDialog();
    await type(field(dialog, 'Betrag in Euro'), '0');
    await submit(dialog, 'Speichern');
    await until(() => app.text().includes('Jedes aktive Konto hat einen Anfangsbestand für 2026.'));
    expect(plain(app.text())).toContain('Anfangsbestand am 1.1.2026: 0,00 €');
    expect(server.callsTo('GET', '/api/setup').length).toBeGreaterThan(1);
    await click(button(app.container, 'Weiter'));
    await click(button(app.container, 'Weiter'));
    // Step 4 saves with "Weiter"; then the summary.
    await click(button(app.container, 'Weiter'));
    await until(() => h1(app.container).textContent === 'Zusammenfassung');
    expect(app.text()).toContain('jedes aktive Konto hat einen Anfangsbestand');
  });

  it('step 2: a booked account offers no opening balance', async () => {
    const server = setupServer();
    server.accounts[0]!.opening_cents = null;
    server.addEntry({ account_id: 'acc-bank', text: 'Beitrag' });
    const app = await open(2);
    await until(() => app.text().includes('gebucht, Anfangsbestand bleibt'));
    // For a screen reader the note names the account.
    expect([...app.container.querySelectorAll('.sr-only')].map((e) => e.textContent)).toContain('K1 ist 2026 schon gebucht, der Anfangsbestand bleibt.');
    expect(queryButton(app.container, 'Anfangsbestand von K1 für 2026 setzen')).toBeUndefined();
    expect(app.text()).toContain('Jedes aktive Konto hat einen Anfangsbestand für 2026.');
  });

  it('step 3 creates categories from a template; the cost centres fold open', async () => {
    const server = emptyServer();
    const app = await open(3);
    await until(() => app.text().includes('0 Kategorien sind aktiv.'));
    await choose(app.container, 'Welche Vorlage passt zum Verein?', 'Sportverein');
    await submit(app.container, 'Vorlage anwenden');
    await until(() => app.text().includes('3 Kategorien sind aktiv.'));
    expect(server.callsTo('POST', '/api/categories/template').map((c) => c.body)).toEqual([{ template: 'SPORT' }]);
    expect(button(app.container, 'Kategorien einzeln ansehen und ändern').getAttribute('href')).toBe('/categories?from=setup');
    expect(app.text()).toContain('Jede gehört zu einem Bereich');
    const details = app.container.querySelector('details')!;
    expect(details.open).toBe(false);
    const summary = details.querySelector('summary')!;
    expect(summary.textContent).toBe('Kostenstellen (optional)');
    // Folded or not shows by a chevron (turned when open), not only by the text.
    expect(summary.querySelector('svg[aria-hidden="true"]')!.getAttribute('class')).toContain('group-open:rotate-180');
    await click(details.querySelector('summary'));
    expect(details.open).toBe(true);
    await until(() => details.textContent!.includes('Sommerfest'));
    await click(button(details, 'Kostenstelle anlegen'));
    const dialog = openDialog();
    await type(field(dialog, 'Name'), 'Vereinsheim');
    await submit(dialog, 'Anlegen');
    await until(() => details.textContent!.includes('Vereinsheim'));
  });

  it('step 4 saves with "Weiter"; unknown_role stands at the field', async () => {
    const server = setupServer();
    const app = await open(4);
    const role = field(app.container, 'Funktion für Benachrichtigungen');
    await type(role, 'kasse');
    await click(button(app.container, 'Weiter'));
    await until(() => errorOf(role) !== '');
    expect(errorOf(role)).toContain('Diese Funktion gibt es im Verein nicht.');
    expect(h1(app.container).textContent).toBe('Einstellungen');
    await type(role, 'kassenwart');
    await click(button(app.container, 'Weiter'));
    await until(() => h1(app.container).textContent === 'Zusammenfassung');
    expect(server.callsTo('PUT', '/api/settings').map((c) => c.body)).toEqual([
      { small_business: true, notify_role: 'kasse' },
      { small_business: true, notify_role: 'kassenwart' },
    ]);
    expect(app.text()).toContain('Alles ist eingerichtet.');
  });

  it('the summary names the open steps and leads to them', async () => {
    emptyServer();
    const app = await open(5);
    await until(() => app.text().includes('Ein paar Schritte fehlen noch.'));
    expect(app.text()).toContain('Alles lässt sich auch danach unter „Einrichten“ einzeln ändern.');
    for (const text of ['noch kein Geschäftsjahr eröffnet', 'ein Konto oder ein Anfangsbestand fehlt noch', 'noch keine Kategorie', 'noch nicht gespeichert']) {
      expect(app.text()).toContain(text);
    }
    await click(button(app.container, 'Zum Schritt Kategorien'));
    await until(() => h1(app.container).textContent === 'Kategorien');
    expect(app.path()).toBe('/setup?step=3');
  });
});
