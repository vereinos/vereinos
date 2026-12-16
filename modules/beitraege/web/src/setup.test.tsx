import { describe, expect, it } from 'vitest';
import { FakeServer } from './test/fake-server';
import { button, click, eventually, field, queryButton, renderApp, type, until } from './test/helpers';
import { RIGHT_MANAGE, RIGHT_READ, RIGHT_SETUP } from './types';
import { stepOf, suggestPrefix, validIBAN, validPrefix } from './lib/setup';

const TITLES = ['Einstellungen', 'Beitragssätze prüfen', 'Gläubiger', 'Mandatsreferenz', 'Zusammenfassung'];

function setupServer(): FakeServer {
  const server = new FakeServer();
  server.rights = [RIGHT_READ, RIGHT_MANAGE, RIGHT_SETUP];
  return server;
}

async function open(step: number) {
  const app = await renderApp({ path: `/einrichten?step=${step}` });
  await until(() => app.container.querySelector('h1')?.textContent === TITLES[step - 1]);
  return app;
}

/** The error text tied to a field with aria-describedby. */
function errorOf(el: HTMLElement): string {
  return (el.getAttribute('aria-describedby') ?? '')
    .split(' ')
    .map((id) => document.getElementById(id))
    .filter((e) => e?.className.includes('text-error'))
    .map((e) => e!.textContent)
    .join(' ');
}

describe('setup wizard', () => {
  it('shows "Später" and "Jetzt nicht" on every step and the step as text', async () => {
    setupServer();
    for (let step = 1; step <= 5; step++) {
      const app = await open(step);
      expect(queryButton(app.container, 'Später'), `step ${step}`).toBeDefined();
      expect(queryButton(app.container, 'Jetzt nicht'), `step ${step}`).toBeDefined();
      expect(app.text()).toContain(`Schritt ${step} von 5`);
      expect(app.text()).toContain('Jederzeit fortsetzen unter Beiträge → Einrichtung oder Verwaltung → Module.');
      expect(queryButton(app.container, step === 5 ? 'Fertig' : 'Weiter'), `step ${step}`).toBeDefined();
    }
  });

  it.each([
    ['Später', 'later', 'Die Einrichtung ist gemerkt.'],
    ['Jetzt nicht', 'dismissed', 'Die Einrichtung ist ausgeblendet.'],
    ['Fertig', 'done', 'Die Einrichtung ist als fertig gemerkt. Es fehlt noch: Einstellungen, Beitragssätze, Gläubiger und Kürzel der Mandatsreferenz.'],
  ])('"%s" sends %s and goes to the Sollliste with a message', async (label, state, message) => {
    const server = setupServer();
    const app = await open(label === 'Fertig' ? 5 : 2);
    await click(button(app.container, label));
    await until(() => app.path() === '/');
    expect(server.callsTo('PUT', '/api/setup').map((c) => c.body)).toEqual([{ state }]);
    expect(server.setupState).toBe(state);
    await until(() => app.text().includes(message));
    expect(app.container.querySelector('[role="status"]')?.textContent).toContain(message);
    expect(app.text()).toContain('Ohne Gläubiger und Kürzel der Mandatsreferenz gehen keine Lastschriften.');
  });

  it('"Fertig" with every step done says the setup is complete, without a word on direct debits', async () => {
    const server = setupServer();
    server.settingsSaved = true;
    server.rates = [{ id: 'r1', fee_type_id: 'ft-erw', valid_from: '2020-01-01', amount_cents: 12000, period_kind: 'YEAR', due_offset_days: 30 }];
    server.settings.creditor = { name: 'TSV Beispielstadt e. V.', address: 'Am Sportplatz 1', creditor_id: 'DE98ZZZ09999999999', iban: 'DE02 •••• 2051', changed_at: '2026-11-01T10:00:00.000Z' };
    server.settings.mandate_prefix = 'TSV';
    const app = await open(5);
    await until(() => app.text().includes('Alles ist eingerichtet.'));
    await click(button(app.container, 'Fertig'));
    await until(() => app.text().includes('Die Einrichtung ist abgeschlossen.'));
    expect(app.text()).not.toContain('Lastschriften');
  });

  it('"Fertig" names only what is still missing', async () => {
    const server = setupServer();
    server.settingsSaved = true;
    server.rates = [{ id: 'r1', fee_type_id: 'ft-erw', valid_from: '2020-01-01', amount_cents: 12000, period_kind: 'YEAR', due_offset_days: 30 }];
    server.settings.mandate_prefix = 'TSV';
    const app = await open(5);
    await click(button(app.container, 'Fertig'));
    await until(() => app.text().includes('Es fehlt noch: Gläubiger.'));
    expect(app.text()).toContain('Ohne Gläubiger und Kürzel der Mandatsreferenz gehen keine Lastschriften.');
  });

  it('shows the help link of the setup', async () => {
    setupServer();
    const app = await open(1);
    await eventually(() => expect(app.container.querySelector('a[href$="/hilfe/beitraege#einrichtung"]')).not.toBeNull());
  });

  it('locks every button while a call runs', async () => {
    const server = setupServer();
    const app = await open(1);
    let release!: () => void;
    server.hold = new Promise((r) => (release = r));
    await click(button(app.container, 'Später'));
    const wizard = app.container.querySelector('[data-setup-wizard]')!;
    const buttons = [...wizard.querySelectorAll<HTMLButtonElement>('button[data-setup-action]')];
    expect(buttons.map((b) => b.dataset.setupAction)).toEqual(['next', 'later', 'notNow']);
    expect(buttons.every((b) => b.disabled)).toBe(true);
    server.hold = null;
    release();
    await until(() => app.path() === '/');
  });

  it('step 1 saves the form with "Weiter" and moves the focus to the heading', async () => {
    const server = setupServer();
    const app = await open(1);
    await click(app.container.querySelector<HTMLInputElement>('input[type="radio"][value="FULL"]'));
    await type(field(app.container, 'Vorlauf bei der Lastschrift (Bankarbeitstage)'), '5');
    await type(field(app.container, 'Ankündigung vor dem Einzug (Kalendertage)'), '10');
    expect(app.text()).toContain('Weniger als 14 Tage gehen nur, wenn Satzung, Beitragsordnung oder das Mandat das vorsehen.');
    await click(button(app.container, 'Weiter'));
    await until(() => app.container.querySelector('h1')?.textContent === 'Beitragssätze prüfen');
    expect(server.callsTo('PUT', '/api/settings').map((c) => c.body)).toEqual([
      { proration: 'FULL', lead_days: 5, prenotice_days: 10, mandate_prefix: null },
    ]);
    expect(app.path()).toBe('/einrichten?step=2');
    expect(document.activeElement).toBe(app.container.querySelector('h1'));
  });

  it('step 1 keeps a 400 at the field and stays', async () => {
    const server = setupServer();
    const app = await open(1);
    server.failNext('PUT', /^\/api\/settings$/, 400, 'invalid');
    await click(button(app.container, 'Weiter'));
    const prenotice = field(app.container, 'Ankündigung vor dem Einzug (Kalendertage)');
    await eventually(() => expect(errorOf(prenotice)).toContain('Der Verein nimmt die Einstellungen so nicht an.'));
    expect(prenotice.getAttribute('aria-invalid')).toBe('true');
    expect(app.container.querySelector('h1')?.textContent).toBe('Einstellungen');
    expect(document.activeElement).toBe(prenotice);
  });

  it('step 1 refuses numbers out of range before sending', async () => {
    const server = setupServer();
    const app = await open(1);
    await type(field(app.container, 'Vorlauf bei der Lastschrift (Bankarbeitstage)'), '11');
    await type(field(app.container, 'Ankündigung vor dem Einzug (Kalendertage)'), 'zwei');
    await click(button(app.container, 'Weiter'));
    expect(errorOf(field(app.container, 'Vorlauf bei der Lastschrift (Bankarbeitstage)'))).toBe('Gib eine ganze Zahl von 1 bis 10 ein.');
    expect(errorOf(field(app.container, 'Ankündigung vor dem Einzug (Kalendertage)'))).toBe('Gib eine ganze Zahl von 1 bis 60 ein.');
    expect(server.callsTo('PUT', '/api/settings')).toHaveLength(0);
    expect(document.activeElement).toBe(field(app.container, 'Vorlauf bei der Lastschrift (Bankarbeitstage)'));
  });

  it('step 2 lists the fee types with their rate or none and links to the rates', async () => {
    const server = setupServer();
    server.rates = [{ id: 'r1', fee_type_id: 'ft-erw', valid_from: '2020-01-01', amount_cents: 12000, period_kind: 'YEAR', due_offset_days: 30 }];
    const app = await open(2);
    await until(() => app.text().includes('Erwachsene (Hauptverein)'));
    expect(app.text().replace(/\s/g, ' ')).toContain('120,00 € jährlich');
    expect(app.text()).toContain('Tennis (Tennis)kein Beitragssatz hinterlegt');
    expect(button(app.container, 'Beitragssätze bearbeiten').getAttribute('href')).toBe('/rates');
  });

  it('step 3 shows the hint of the Bundesbank and goes on without a creditor', async () => {
    const server = setupServer();
    const app = await open(3);
    expect(app.text()).toContain('Die Gläubiger-Identifikationsnummer (Gläubiger-ID) vergibt in Deutschland die Deutsche Bundesbank');
    await click(button(app.container, 'Weiter'));
    await until(() => app.container.querySelector('h1')?.textContent === 'Mandatsreferenz');
    expect(server.callsTo('PUT', '/api/settings/creditor')).toHaveLength(0);
  });

  it('step 3 shows a saved creditor with the IBAN masked and "Ändern"', async () => {
    const server = setupServer();
    server.settings.creditor = { name: 'TSV Beispielstadt e. V.', address: 'Am Sportplatz 1', creditor_id: 'DE98ZZZ09999999999', iban: 'DE02 •••• 2051', changed_at: '2026-11-01T10:00:00.000Z' };
    const app = await open(3);
    expect(app.text()).toContain('DE02 •••• 2051');
    expect(app.text()).toContain('DE98ZZZ09999999999');
    expect(app.container.querySelector('input')).toBeNull();
    await click(button(app.container, 'Ändern'));
    expect(field(app.container, 'Name des Vereins').value).toBe('TSV Beispielstadt e. V.');
    expect(field(app.container, 'IBAN des Vereinskontos').value).toBe('');
    await click(button(app.container, 'Gespeicherten Gläubiger behalten'));
    expect(app.text()).toContain('DE02 •••• 2051');
  });

  it('step 3 saves a creditor and keeps a refused creditor ID at its field', async () => {
    const server = setupServer();
    const app = await open(3);
    await type(field(app.container, 'Name des Vereins'), 'TSV Beispielstadt e. V.');
    await type(field<HTMLTextAreaElement>(app.container, 'Anschrift'), 'Am Sportplatz 1\n09111 Beispielstadt');
    await type(field(app.container, 'Gläubiger-ID'), 'DE97ZZZ09999999999');
    await type(field(app.container, 'IBAN des Vereinskontos'), 'DE02 1203 0000 0000 2020 51');
    server.failNext('PUT', /^\/api\/settings\/creditor$/, 400, 'invalid');
    await click(button(app.container, 'Weiter'));
    const id = field(app.container, 'Gläubiger-ID');
    await eventually(() => expect(errorOf(id)).toContain('Diese Gläubiger-ID stimmt nicht.'));
    expect(app.container.querySelector('h1')?.textContent).toBe('Gläubiger');

    await type(id, 'DE98ZZZ09999999999');
    await click(button(app.container, 'Weiter'));
    await until(() => app.container.querySelector('h1')?.textContent === 'Mandatsreferenz');
    expect(server.callsTo('PUT', '/api/settings/creditor').at(-1)?.body).toEqual({
      name: 'TSV Beispielstadt e. V.',
      address: 'Am Sportplatz 1\n09111 Beispielstadt',
      creditor_id: 'DE98ZZZ09999999999',
      iban: 'DE02120300000000202051',
    });
  });

  it('step 3 says why a missing data key stops the creditor', async () => {
    const server = setupServer();
    const app = await open(3);
    await type(field(app.container, 'Name des Vereins'), 'TSV');
    await type(field<HTMLTextAreaElement>(app.container, 'Anschrift'), 'Weg 1');
    await type(field(app.container, 'Gläubiger-ID'), 'DE98ZZZ09999999999');
    await type(field(app.container, 'IBAN des Vereinskontos'), 'DE02 1203 0000 0000 2020 51');
    server.failNext('PUT', /^\/api\/settings\/creditor$/, 503, 'key_unavailable');
    await click(button(app.container, 'Weiter'));
    await until(() => app.text().includes('Kontodaten lassen sich gerade nicht speichern'));
    expect(app.container.querySelector('[role="status"]')?.textContent).toContain('Kontodaten lassen sich gerade nicht speichern');
  });

  it('step 3 checks the IBAN before sending', async () => {
    const server = setupServer();
    const app = await open(3);
    await type(field(app.container, 'Name des Vereins'), 'TSV');
    await type(field<HTMLTextAreaElement>(app.container, 'Anschrift'), 'Weg 1');
    await type(field(app.container, 'Gläubiger-ID'), 'DE98ZZZ09999999999');
    await type(field(app.container, 'IBAN des Vereinskontos'), 'DE02 1203 0000 0000 2020 52');
    await click(button(app.container, 'Weiter'));
    expect(errorOf(field(app.container, 'IBAN des Vereinskontos'))).toBe('Diese IBAN stimmt nicht. Prüfe sie Zeichen für Zeichen.');
    expect(server.callsTo('PUT', '/api/settings/creditor')).toHaveLength(0);
  });

  it.each(['tsv', 'TS-V', 'TSV 1', 'ABCDEFGHIJK'])('step 4 refuses the prefix %j at the field before sending', async (prefix) => {
    const server = setupServer();
    const app = await open(4);
    const input = field(app.container, 'Kürzel');
    await type(input, prefix);
    await click(button(app.container, 'Weiter'));
    expect(errorOf(input)).toBe('Nur Großbuchstaben A bis Z und Ziffern 0 bis 9, 1 bis 10 Zeichen, ohne Leerzeichen.');
    expect(server.callsTo('PUT', '/api/settings')).toHaveLength(0);
    expect(app.container.querySelector('h1')?.textContent).toBe('Mandatsreferenz');
  });

  it('step 4 suggests a prefix from the saved creditor and says that it lasts', async () => {
    const server = setupServer();
    server.settings.creditor = { name: 'Turn- und Sportverein Beispielstadt e. V.', address: 'Am Sportplatz 1', creditor_id: 'DE98ZZZ09999999999', iban: 'DE02 •••• 2051', changed_at: '2026-11-01T10:00:00.000Z' };
    const app = await open(4);
    expect(field(app.container, 'Kürzel').value).toBe('TSB');
    expect(app.text()).toContain('Vorschlag aus dem Namen des Vereins');
    expect(app.text()).toContain('Es steht auf jedem Mandatsformular und auf den Kontoauszügen der Zahlenden.');
    expect(app.text()).toContain('So sieht die erste Mandatsreferenz aus: TSB-1');
    await click(button(app.container, 'Weiter'));
    await until(() => app.container.querySelector('h1')?.textContent === 'Zusammenfassung');
    expect(server.callsTo('PUT', '/api/settings').at(-1)?.body).toMatchObject({ mandate_prefix: 'TSB' });
  });

  it('step 4 suggests a prefix from the creditor saved in step 3', async () => {
    setupServer();
    const app = await open(3);
    await type(field(app.container, 'Name des Vereins'), 'SV Grün-Weiß 1890 e. V.');
    await type(field<HTMLTextAreaElement>(app.container, 'Anschrift'), 'Weg 1');
    await type(field(app.container, 'Gläubiger-ID'), 'DE98ZZZ09999999999');
    await type(field(app.container, 'IBAN des Vereinskontos'), 'DE02 1203 0000 0000 2020 51');
    await click(button(app.container, 'Weiter'));
    await until(() => app.container.querySelector('h1')?.textContent === 'Mandatsreferenz');
    expect(field(app.container, 'Kürzel').value).toBe('SV');
  });

  it('step 4 leaves the prefix empty without a creditor', async () => {
    setupServer();
    const app = await open(4);
    expect(field(app.container, 'Kürzel').value).toBe('');
    expect(app.text()).toContain('zum Beispiel TSV');
  });

  it('step 4 shows the first reference and saves the prefix with the saved settings', async () => {
    const server = setupServer();
    server.settings = { ...server.settings, proration: 'NEXT', lead_days: 4 };
    const app = await open(4);
    expect(app.text()).toContain('So sieht die erste Mandatsreferenz aus: TSV-1');
    await type(field(app.container, 'Kürzel'), 'VFL2');
    expect(app.text()).toContain('So sieht die erste Mandatsreferenz aus: VFL2-1');
    await click(button(app.container, 'Weiter'));
    await until(() => app.container.querySelector('h1')?.textContent === 'Zusammenfassung');
    expect(server.callsTo('PUT', '/api/settings').map((c) => c.body)).toEqual([
      { proration: 'NEXT', lead_days: 4, prenotice_days: 14, mandate_prefix: 'VFL2' },
    ]);
  });

  it('the summary names what is missing and jumps to the step', async () => {
    const server = setupServer();
    server.settingsSaved = true;
    server.settings.mandate_prefix = 'TSV';
    const app = await open(5);
    await until(() => app.text().includes('Ein paar Schritte fehlen noch.'));
    expect(app.text()).toContain('fehlt noch, ohne Gläubiger-ID keine Lastschrift');
    expect(app.text()).toContain('noch kein Beitragssatz');
    expect(app.text()).toContain('festgelegt');
    await click(button(app.container, 'Zum Schritt Gläubiger'));
    await until(() => app.container.querySelector('h1')?.textContent === 'Gläubiger');
    expect(app.path()).toBe('/einrichten?step=3');
  });

  it('"Zurück" goes one step back', async () => {
    setupServer();
    const app = await open(2);
    await click(button(app.container, 'Zurück'));
    await until(() => app.container.querySelector('h1')?.textContent === 'Einstellungen');
  });
});

describe('setup rights', () => {
  it('the menu entry and the page need beitraege.einrichten', async () => {
    const server = new FakeServer();
    server.rights = [RIGHT_READ, RIGHT_MANAGE];
    let app = await renderApp({ path: '/einrichten' });
    await until(() => app.text().includes('Kein Zugriff'));
    expect(app.text()).toContain('nur mit dem Recht „Beiträge einrichten“');
    const entries = () => [...(app.container.querySelector('vos-nav')?.children ?? [])].map((a) => a.textContent);
    expect(entries()).not.toContain('Einrichtung');
    expect(server.calls.filter((c) => c.path === '/api/setup' || c.path === '/api/settings')).toEqual([]);

    server.rights = [RIGHT_READ, RIGHT_SETUP];
    app = await renderApp({ path: '/einrichten' });
    await until(() => app.container.querySelector('h1')?.textContent === 'Einstellungen');
    expect(entries()).toContain('Einrichtung');
    expect(app.container.querySelector('vos-nav a[href="/einrichten"]')?.getAttribute('aria-current')).toBe('page');
  });
});

describe('setup rules', () => {
  it.each([
    [null, 1],
    ['3', 3],
    ['5', 5],
    ['0', 1],
    ['6', 1],
    ['2.5', 1],
    ['x', 1],
  ])('?step=%s is step %i', (param, want) => {
    expect(stepOf(param)).toBe(want);
  });

  it('checks prefixes and IBANs', () => {
    expect(['TSV', 'A', '0123456789'].every(validPrefix)).toBe(true);
    expect(['', 'tsv', 'T S', 'Ä', '01234567890'].some(validPrefix)).toBe(false);
    expect(validIBAN('DE02120300000000202051')).toBe(true);
    expect(validIBAN('DE02120300000000202052')).toBe(false);
    expect(validIBAN('DE0212')).toBe(false);
  });

  it.each([
    ['TSV Beispielstadt e. V.', 'TSV'],
    ['Turn- und Sportverein Beispielstadt e.V.', 'TSB'],
    ['Ökumenischer Chor Übersee', 'OCU'],
    ['SV 1890 Musterdorf', 'SV'],
    ['verein', ''],
    ['', ''],
    ['Aa Bb Cc Dd Ee Ff Gg Hh Ii Jj Kk', 'ABCDEFGHIJ'],
  ])('suggests %j as %j', (name, want) => {
    expect(suggestPrefix(name)).toBe(want);
  });
});
