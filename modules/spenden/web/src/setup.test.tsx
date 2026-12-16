import { describe, expect, it } from 'vitest';
import { createI18n } from './i18n';
import { stepOf } from './lib/setup';
import { fill } from './test/data';
import { FakeServer } from './test/fake-server';
import { answer, button, click, eventually, field, openDialog, queryButton, renderApp, type, until } from './test/helpers';
import { RIGHT_READ, RIGHT_SETUP } from './types';

const de = createI18n('de').t;
const TITLES = ['Vereinsdaten', 'Mitgliedsbeitrag', 'Sicherung', 'Bescheid des Finanzamts', 'Zusammenfassung'];

function setupServer(): FakeServer {
  const server = new FakeServer();
  server.rights = [RIGHT_READ, RIGHT_SETUP];
  return server;
}

async function open(step: number) {
  const app = await renderApp({ path: `/setup?step=${step}` });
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

async function fillClub(root: HTMLElement) {
  await type(field(root, 'Name des Vereins'), 'TSV Musterstadt e. V.');
  await type(field(root, 'Straße und Hausnummer'), 'Sportweg 1');
  await type(field(root, 'Postleitzahl'), '09111');
  await type(field(root, 'Ort'), 'Chemnitz');
  await type(field(root, 'Finanzamt'), 'Chemnitz-Süd');
  await type(field(root, 'Steuernummer'), '215/123/45678');
}

describe('setup wizard', () => {
  it('shows "Später" and "Jetzt nicht" on every step, the step as text and the hint', async () => {
    setupServer();
    for (let step = 1; step <= 5; step++) {
      const app = await open(step);
      expect(queryButton(app.container, 'Später'), `step ${step}`).toBeDefined();
      expect(queryButton(app.container, 'Jetzt nicht'), `step ${step}`).toBeDefined();
      expect(app.text()).toContain(`Schritt ${step} von 5`);
      expect(app.text()).toContain('Jederzeit fortsetzen unter Spenden → Einrichtung oder Verwaltung → Module.');
      expect(queryButton(app.container, step === 5 ? 'Fertig' : 'Weiter'), `step ${step}`).toBeDefined();
    }
  });

  it('reads the step from ?step=n, anything else is the first', () => {
    expect([null, '0', '6', 'x', '2.5', '3'].map(stepOf)).toEqual([1, 1, 1, 1, 1, 3]);
  });

  it.each([
    ['Später', 'later', 'Die Einrichtung ist gemerkt.'],
    ['Jetzt nicht', 'dismissed', 'Die Einrichtung ist ausgeblendet.'],
    [
      'Fertig',
      'done',
      'Die Einrichtung ist als fertig gemerkt. Es fehlt noch: Vereinsdaten, die Frage zum Mitgliedsbeitrag, die Sicherung und ein gültiger Bescheid.',
    ],
  ])('"%s" sends %s and goes to the donations with a message', async (label, state, message) => {
    const server = setupServer();
    const app = await open(label === 'Fertig' ? 5 : 2);
    await click(button(app.container, label));
    await until(() => app.path() === '/');
    expect(server.callsTo('PUT', '/api/setup').map((c) => c.body)).toEqual([{ state }]);
    expect(server.setupState).toBe(state);
    await until(() => app.text().includes(message));
    expect([...app.container.querySelectorAll('[role="status"]')].some((e) => e.textContent?.includes(message))).toBe(true);
  });

  it('"Fertig" with every step done says the setup is complete', async () => {
    const server = setupServer();
    fill(server);
    const app = await open(5);
    await until(() => app.text().includes('Alles ist eingerichtet.'));
    await click(button(app.container, 'Fertig'));
    await until(() => app.text().includes('Die Einrichtung ist abgeschlossen.'));
    expect(app.text()).not.toContain('Es fehlt noch');
  });

  it('shows the help link of the setup', async () => {
    setupServer();
    const app = await open(1);
    await eventually(() => expect(app.container.querySelector('a[href="https://verein.example/hilfe/spenden#einrichtung"]')).not.toBeNull());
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
    expect([...wizard.querySelectorAll<HTMLInputElement>('input[type="radio"]')].every((r) => r.disabled)).toBe(true);
    server.hold = null;
    release();
    await until(() => app.path() === '/');
  });

  it('step 1 saves every field with "Weiter", then step 2 has the focus on its heading', async () => {
    const server = setupServer();
    const app = await open(1);
    await fillClub(app.container);
    await click(button(app.container, 'Weiter'));
    await until(() => app.container.querySelector('h1')?.textContent === 'Mitgliedsbeitrag');
    expect(server.callsTo('PUT', '/api/settings').map((c) => c.body)).toEqual([
      {
        club_name: 'TSV Musterstadt e. V.',
        club_address: { street: 'Sportweg 1', postcode: '09111', city: 'Chemnitz' },
        tax_office: 'Chemnitz-Süd',
        tax_number: '215/123/45678',
        signer_name: null,
        notify_role: null,
        fee_clause: null,
        member_mail: false,
      },
    ]);
    expect(app.path()).toBe('/setup?step=2');
    expect(document.activeElement).toBe(app.container.querySelector('h1'));
  });

  it('step 1 refuses missing fields before sending', async () => {
    const server = setupServer();
    const app = await open(1);
    await click(button(app.container, 'Weiter'));
    const name = field(app.container, 'Name des Vereins');
    await eventually(() => expect(errorOf(name)).toBe('Bitte ausfüllen.'));
    expect(server.callsTo('PUT', '/api/settings')).toEqual([]);
    expect(app.container.querySelector('h1')?.textContent).toBe('Vereinsdaten');
  });

  it.each([undefined, 'unknown'])('step 1 shows a 400 naming field %s as a general hint, blaming no field', async (f) => {
    const server = setupServer();
    const app = await open(1);
    await fillClub(app.container);
    server.failNext('PUT', /^\/api\/settings$/, 400, 'invalid', f === undefined ? undefined : { field: f });
    await click(button(app.container, 'Weiter'));
    const alerts = () => [...app.container.querySelectorAll('[role="alert"]')].map((a) => a.textContent);
    await eventually(() => expect(alerts()).toContain(de('setup.club.refusedAll')));
    expect(app.container.querySelector('[aria-invalid="true"]')).toBeNull();
    expect(errorOf(field(app.container, 'Name des Vereins'))).toBe('');
    expect(app.container.querySelector('h1')?.textContent).toBe('Vereinsdaten');
    expect(app.path()).toBe('/setup?step=1');
  });

  it('step 1 shows a 400 at the field it names, not at the name', async () => {
    const server = setupServer();
    const app = await open(1);
    await fillClub(app.container);
    server.failNext('PUT', /^\/api\/settings$/, 400, 'invalid', { field: 'tax_office' });
    await click(button(app.container, 'Weiter'));
    const office = field(app.container, 'Finanzamt');
    await eventually(() => expect(errorOf(office)).toBe(de('setup.club.refused')));
    expect(office.getAttribute('aria-invalid')).toBe('true');
    const name = field(app.container, 'Name des Vereins');
    expect(name.getAttribute('aria-invalid')).not.toBe('true');
    expect(errorOf(name)).toBe('');
    await eventually(() => expect(document.activeElement).toBe(office));
    expect(app.path()).toBe('/setup?step=1');
  });

  it('step 2 opened without club data shows the refusal with a way to the club data', async () => {
    const server = setupServer();
    const app = await open(2);
    await answer(app.container, de('question.fee_clause'), true);
    server.failNext('PUT', /^\/api\/settings$/, 400, 'invalid', { field: 'club_name' });
    await click(button(app.container, 'Weiter'));
    const alert = await eventually(() => {
      const found = [...app.container.querySelectorAll<HTMLElement>('[role="alert"]')].find((e) => e.textContent?.includes(de('setup.club.needed')));
      if (!found) throw new Error('no alert');
      return found;
    });
    expect(alert.textContent).toContain('Erst die Vereinsdaten vollständig ausfüllen');
    expect(app.path()).toBe('/setup?step=2');
    await click(button(alert, 'Zu den Vereinsdaten'));
    await until(() => app.container.querySelector('h1')?.textContent === 'Vereinsdaten');
    expect(app.path()).toBe('/setup?step=1');
    expect(app.text()).not.toContain(de('setup.club.needed'));
    expect(queryButton(app.container, 'Später')).toBeDefined();
    expect(queryButton(app.container, 'Jetzt nicht')).toBeDefined();
  });

  it('step 1 shows unknown_role at the role', async () => {
    const server = setupServer();
    const app = await open(1);
    await fillClub(app.container);
    await type(field(app.container, 'Funktion für Hinweise zum Bescheid'), 'gibtsnicht');
    await click(button(app.container, 'Weiter'));
    const role = field(app.container, 'Funktion für Hinweise zum Bescheid');
    await eventually(() => expect(errorOf(role)).toBe(de('error.code.unknown_role')));
    expect(server.callsTo('PUT', '/api/settings')[0]!.body).toMatchObject({ notify_role: 'gibtsnicht' });
    expect(app.path()).toBe('/setup?step=1');
  });

  it('step 2 goes on without an answer and the summary shows it open; an answer is saved with the club data', async () => {
    const server = setupServer();
    fill(server);
    server.settings.fee_clause = null;
    const app = await open(2);
    expect(app.text()).toContain(de('settings.club.feeClauseHint'));
    expect(app.container.querySelector('a[href="https://verein.example/hilfe/spenden#mitgliedsbeitrag"]')).not.toBeNull();
    await click(button(app.container, 'Weiter'));
    await until(() => app.container.querySelector('h1')?.textContent === 'Sicherung');
    expect(server.callsTo('PUT', '/api/settings')).toEqual([]);
    const summary = await open(5);
    await until(() => summary.text().includes('noch nicht beantwortet'));
    expect(summary.text()).toContain('Ein paar Schritte fehlen noch.');
    await click(button(summary.container, 'Zum Schritt Mitgliedsbeitrag'));
    await until(() => summary.container.querySelector('h1')?.textContent === 'Mitgliedsbeitrag');
    await answer(summary.container, de('question.fee_clause'), true);
    await click(button(summary.container, 'Weiter'));
    await until(() => summary.container.querySelector('h1')?.textContent === 'Sicherung');
    expect(server.callsTo('PUT', '/api/settings').map((c) => c.body)).toEqual([
      {
        club_name: 'TSV Musterstadt e. V.',
        club_address: { street: 'Sportweg 1', postcode: '09111', city: 'Chemnitz' },
        tax_office: 'Chemnitz-Süd',
        tax_number: '215/123/45678',
        signer_name: 'Kassenwartin Muster',
        notify_role: null,
        fee_clause: true,
        member_mail: false,
      },
    ]);
  });

  it('step 3 sends backup-confirmed only after the tick', async () => {
    const server = setupServer();
    const app = await open(3);
    expect(app.text()).toContain(de('settings.backup.hint'));
    await click(button(app.container, 'Weiter'));
    await until(() => app.container.querySelector('h1')?.textContent === 'Bescheid des Finanzamts');
    expect(server.callsTo('POST', '/api/settings/backup-confirmed')).toEqual([]);
    const again = await open(3);
    await click(again.container.querySelector('input[type="checkbox"]'));
    await until(() => again.text().includes('Sicherung von VereinOS samt Schlüsseldatei bestätigt am 24.11.2026'));
    expect(server.callsTo('POST', '/api/settings/backup-confirmed').map((c) => c.body)).toEqual([{ confirm: true }]);
  });

  it('step 4 shows the notice R14, a valid notice as done and enters one without deleting', async () => {
    const server = setupServer();
    fill(server);
    const app = await open(4);
    await until(() => app.text().includes('Ein gültiger Bescheid ist eingetragen.'));
    expect(app.text()).toContain(de('issue.liabilityPlain'));
    expect(app.text()).toContain(de('issue.liability'));
    expect(queryButton(app.container, 'Löschen')).toBeUndefined();
    expect(queryButton(app.container, 'Bescheid eintragen')).toBeDefined();
  });

  it('step 4 enters a notice and counts it done', async () => {
    const server = setupServer();
    const app = await open(4);
    await until(() => app.text().includes('Noch kein gültiger Bescheid eingetragen.'));
    await click(button(app.container, 'Bescheid eintragen'));
    const d = openDialog();
    await type(field<HTMLSelectElement>(d, 'Art'), 'FREISTELLUNG');
    await type(field(d, 'Finanzamt'), 'Chemnitz-Süd');
    await type(field(d, 'Datum des Bescheids'), '2025-03-01');
    await type(field(d, 'Letzter Veranlagungszeitraum'), '2023');
    await type(field<HTMLTextAreaElement>(d, 'Zwecke'), 'des Sports');
    await click(button(d, 'Eintragen'));
    await until(() => app.text().includes('Ein gültiger Bescheid ist eingetragen.'));
    expect(server.callsTo('POST', '/api/exemptions')).toHaveLength(1);
  });
});
