import { describe, expect, it } from 'vitest';
import { createI18n } from './i18n';
import { fill } from './test/data';
import { FakeServer } from './test/fake-server';
import { answer, button, click, eventually, field, openDialog, question, renderApp, submit, type, until } from './test/helpers';

const de = createI18n('de').t;
const KEYS = ['club_name', 'club_address', 'tax_office', 'tax_number', 'signer_name', 'notify_role', 'fee_clause', 'member_mail'];
const en = createI18n('en').t;

async function settingsPage() {
  const app = await renderApp({ path: '/settings' });
  await eventually(() => field(app.container, 'Name des Vereins'));
  await until(() => !app.text().includes('Wird geladen'));
  return app;
}

describe('club data', () => {
  it('a PUT always holds every field, fee_clause too after another field changed', async () => {
    const server = new FakeServer();
    fill(server);
    const app = await settingsPage();
    expect(field(app.container, 'Funktion für Hinweise zum Bescheid').value).toBe('');
    expect(field(app.container, 'Funktion für Hinweise zum Bescheid').placeholder).toBe('vorstand');
    await type(field(app.container, 'Name des Vereins'), 'TSV Musterstadt 1890 e. V.');
    await click(button(app.container, 'Speichern'));
    await until(() => app.text().includes('Vereinsdaten gespeichert.'));
    const body = server.callsTo('PUT', '/api/settings')[0]!.body as Record<string, unknown>;
    expect(Object.keys(body).sort()).toEqual([...KEYS].sort());
    expect(body).toEqual({
      club_name: 'TSV Musterstadt 1890 e. V.',
      club_address: { street: 'Sportweg 1', postcode: '09111', city: 'Chemnitz' },
      tax_office: 'Chemnitz-Süd',
      tax_number: '215/123/45678',
      signer_name: 'Kassenwartin Muster',
      notify_role: null,
      fee_clause: true,
      member_mail: false,
    });
  });

  it('the switch for the mail "receipt ready" is off, says what it does and is saved with the club data', async () => {
    const server = new FakeServer();
    fill(server);
    const app = await settingsPage();
    const toggle = app.container.querySelector<HTMLInputElement>('input[role="switch"]')!;
    expect(toggle.checked).toBe(false);
    expect(toggle.closest('label')?.textContent).toBe(de('settings.memberMail.label'));
    const hint = document.getElementById(toggle.getAttribute('aria-describedby')!)?.textContent ?? '';
    for (const key of ['settings.memberMail.hint', 'settings.memberMail.requires', 'settings.memberMail.save']) expect(hint).toContain(de(key));
    expect(de('settings.memberMail.hint')).toContain('ohne Betrag');
    expect(de('settings.memberMail.hint')).toContain('Mitglieder ohne Zugang bekommen keine');
    expect(de('settings.memberMail.requires')).toContain('E-Mail-Versand von VereinOS eingerichtet');
    expect(app.container.querySelector('a[href="https://verein.example/hilfe/spenden-mail"]')?.textContent).toBe(de('settings.memberMail.help'));
    expect(app.container.querySelector('a[href="https://verein.example/hilfe/e-mail"]')?.textContent).toBe(de('settings.memberMail.mailHelp'));
    // No mail so far: no counts.
    expect(app.text()).not.toContain('E-Mails bisher');
    await click(toggle);
    expect(server.callsTo('PUT', '/api/settings')).toHaveLength(0);
    await click(button(app.container, 'Speichern'));
    await until(() => server.callsTo('PUT', '/api/settings').length === 1);
    expect(server.callsTo('PUT', '/api/settings')[0]!.body).toMatchObject({ member_mail: true });
    await until(() => app.text().includes('Vereinsdaten gespeichert.'));
    expect(app.container.querySelector<HTMLInputElement>('input[role="switch"]')!.checked).toBe(true);
  });

  it('says "saved" although the form is mounted anew with the fresh settings before the counts of the mails come back', async () => {
    const server = new FakeServer();
    fill(server);
    const app = await settingsPage();
    await until(() => server.callsTo('GET', '/api/settings/mail').length === 1);
    const release = server.holdOnly('GET', /^\/api\/settings\/mail$/);
    await click(button(app.container, 'Speichern'));
    // The fresh settings (with updated_at) are shown, the counts still wait.
    await until(() => app.text().includes('Zuletzt gespeichert'));
    expect(server.callsTo('GET', '/api/settings/mail')).toHaveLength(2);
    release();
    await until(() => app.text().includes('Vereinsdaten gespeichert.'));
  });

  it('the switch has its texts in English; without spenden.einrichten it shows the state as text', async () => {
    const server = new FakeServer();
    fill(server);
    const app = await renderApp({ path: '/settings', language: 'en' });
    await eventually(() => app.container.querySelector<HTMLInputElement>('input[role="switch"]')!);
    for (const key of ['settings.memberMail.label', 'settings.memberMail.hint', 'settings.memberMail.requires', 'settings.memberMail.save', 'settings.memberMail.help',
      'settings.memberMail.mailHelp', 'settings.memberMail.counts', 'settings.memberMail.countsHint', 'settings.memberMail.on', 'settings.memberMail.off']) {
      expect(en(key)).not.toBe(key);
      expect(en(key)).not.toBe(de(key));
    }
    for (const key of ['settings.memberMail.label', 'settings.memberMail.hint', 'settings.memberMail.requires', 'settings.memberMail.help']) expect(app.text()).toContain(en(key));
    const reader = new FakeServer();
    fill(reader);
    reader.settings.member_mail = true;
    reader.rights = reader.rights.filter((r) => r !== 'spenden.einrichten');
    const read = await settingsPage();
    expect(read.container.querySelector('input[role="switch"]')).toBeNull();
    expect(read.text()).toContain(de('settings.memberMail.on'));
    expect(read.text()).toContain(de('settings.memberMail.requires'));
    expect(read.text()).not.toContain(de('settings.memberMail.save'));
    expect(reader.callsTo('GET', '/api/settings/mail')).toHaveLength(0);
  });

  it('shows how many mails wait, went to VereinOS, were left out or failed', async () => {
    const server = new FakeServer();
    fill(server);
    server.settings.member_mail = true;
    server.mailCounts = { pending: 3, queued: 12, skipped: 2, failed: 1 };
    const app = await settingsPage();
    await until(() => app.text().includes('E-Mails bisher'));
    expect(app.text()).toContain('E-Mails bisher: 3 vorgemerkt · 12 an VereinOS übergeben · 2 entfallen · 1 fehlgeschlagen');
    expect(app.text()).toContain(de('settings.memberMail.countsHint'));
  });

  it('asks the fee question without an answer while it is null, and refuses missing fields before sending', async () => {
    const server = new FakeServer();
    const app = await settingsPage();
    const q = question(app.container, de('question.fee_clause'));
    expect(q.querySelectorAll('input:checked')).toHaveLength(0);
    // What "Ja" means stands at the question, with the help beside it.
    expect(q.textContent).toContain(de('settings.club.feeClauseHint'));
    expect(app.container.querySelector('a[href="https://verein.example/hilfe/spenden#mitgliedsbeitrag"]')?.textContent).toBe(de('settings.club.feeClauseHelp'));
    expect(app.text()).toContain('Normalerweise leer lassen');
    await click(button(app.container, 'Speichern'));
    expect(server.callsTo('PUT', '/api/settings')).toHaveLength(0);
    expect(field(app.container, 'Name des Vereins').getAttribute('aria-invalid')).toBe('true');
    await type(field(app.container, 'Name des Vereins'), 'TSV');
    await type(field(app.container, 'Straße und Hausnummer'), 'Weg 1');
    await type(field(app.container, 'Postleitzahl'), '09111');
    await type(field(app.container, 'Ort'), 'Chemnitz');
    await type(field(app.container, 'Finanzamt'), 'Chemnitz-Süd');
    await click(button(app.container, 'Speichern'));
    await until(() => server.callsTo('PUT', '/api/settings').length === 1);
    expect(server.callsTo('PUT', '/api/settings')[0]!.body).toMatchObject({ fee_clause: null, tax_number: null });
    await until(() => app.text().includes('Vereinsdaten gespeichert.'));
    await answer(app.container, de('question.fee_clause'), false);
    await click(button(app.container, 'Speichern'));
    await until(() => server.callsTo('PUT', '/api/settings').length === 2);
    expect(server.callsTo('PUT', '/api/settings')[1]!.body).toMatchObject({ fee_clause: false });
  });

  it('unknown_role stands at the field', async () => {
    const server = new FakeServer();
    fill(server);
    const app = await settingsPage();
    const role = field(app.container, 'Funktion für Hinweise zum Bescheid');
    await type(role, 'gibtsnicht');
    await click(button(app.container, 'Speichern'));
    await until(() => role.getAttribute('aria-invalid') === 'true');
    expect(document.getElementById(role.getAttribute('aria-describedby')!.split(' ').pop()!)?.textContent).toBe(de('error.code.unknown_role'));
    expect(server.callsTo('PUT', '/api/settings')[0]!.body).toMatchObject({ notify_role: 'gibtsnicht' });
  });

  it('the backup box sends {"confirm": true} and shows the date then', async () => {
    const server = new FakeServer();
    const app = await settingsPage();
    expect(app.text()).toContain(de('settings.backup.hint'));
    const box = app.container.querySelector<HTMLInputElement>('input[type="checkbox"]:not([role="switch"])')!;
    expect(box.checked).toBe(false);
    await click(box);
    await until(() => app.text().includes('Sicherung von VereinOS samt Schlüsseldatei bestätigt am 24.11.2026'));
    expect(server.callsTo('POST', '/api/settings/backup-confirmed')[0]!.body).toEqual({ confirm: true });
    expect(app.container.querySelector('input[type="checkbox"]:not([role="switch"])')).toBeNull();
  });
});

describe('notices', () => {
  async function openCreate() {
    const server = new FakeServer();
    const app = await settingsPage();
    await click(button(app.container, 'Bescheid eintragen'));
    const d = openDialog();
    await type(field<HTMLSelectElement>(d, 'Art'), 'FREISTELLUNG');
    await type(field(d, 'Finanzamt'), 'Chemnitz-Süd');
    await type(field(d, 'Letzter Veranlagungszeitraum'), '2023');
    return { server, app, d };
  }

  it('sends no date in the future and neither 0 nor 21 purposes', async () => {
    const { server, app, d } = await openCreate();
    await type(field(d, 'Datum des Bescheids'), '2026-11-25');
    await type(field<HTMLTextAreaElement>(d, 'Zwecke'), 'des Sports');
    await submit(d, 'Eintragen');
    expect(field(d, 'Datum des Bescheids').getAttribute('aria-invalid')).toBe('true');
    await type(field(d, 'Datum des Bescheids'), '2025-03-01');
    for (const purposes of ['', Array.from({ length: 21 }, (_, i) => `Zweck ${i}`).join('\n')]) {
      await type(field<HTMLTextAreaElement>(d, 'Zwecke'), purposes);
      await submit(d, 'Eintragen');
      expect(field(d, 'Zwecke').getAttribute('aria-invalid')).toBe('true');
    }
    expect(server.callsTo('POST', '/api/exemptions')).toHaveLength(0);
    await type(field<HTMLTextAreaElement>(d, 'Zwecke'), 'des Sports\n\nder Jugendhilfe\n');
    await submit(d, 'Eintragen');
    await until(() => app.text().includes('Bescheid eingetragen.'));
    expect(server.callsTo('POST', '/api/exemptions')[0]!.body).toEqual({
      kind: 'FREISTELLUNG',
      office: 'Chemnitz-Süd',
      issued_on: '2025-03-01',
      period_to: 2023,
      purposes: ['des Sports', 'der Jugendhilfe'],
    });
    // The banner "missing" goes, the term shows.
    await until(() => !app.text().includes(de('banner.exemption.missing')) && app.text().includes('Bestätigungen gehen bis 01.03.2031.'));
  });

  it('deleting asks first; in_use says why not', async () => {
    const server = new FakeServer();
    fill(server);
    const app = await settingsPage();
    await click(await eventually(() => button(app.container, 'Freistellungsbescheid vom 01.03.2025 löschen')));
    const d = openDialog();
    expect(d.textContent).toContain('Freistellungsbescheid vom 01.03.2025 löschen?');
    expect(server.callsTo('DELETE', /exemptions/)).toHaveLength(0);
    server.failNext('DELETE', /exemptions/, 409, 'in_use');
    await click(button(d, 'Löschen'));
    await until(() => d.textContent?.includes('Eine Bestätigung beruht auf diesem Bescheid; er lässt sich nicht löschen.') ?? false);
    await click(button(d, 'Löschen'));
    await until(() => app.text().includes('Bescheid gelöscht.'));
    expect(server.exemptions).toEqual([]);
  });

  it.each([
    ['missing', null, 'Noch kein Bescheid des Finanzamts eingetragen'],
    ['expiring', '2027-03-01', 'Der Bescheid des Finanzamts läuft ab: Bestätigungen gehen nur bis 01.03.2027.'],
    ['expired', '2026-03-01', 'Kein gültiger Bescheid – Bestätigungen gingen nur bis 01.03.2026.'],
  ] as const)('the banner for %s has its own text, on the settings and on the donations', async (state, until_, text) => {
    const server = new FakeServer();
    fill(server);
    server.status = { state, valid_until: until_, warn_from: null, basis_id: null };
    for (const path of ['/settings', '/']) {
      const app = await renderApp({ path });
      await until(() => app.text().includes(text));
    }
    server.status = { state: 'ok', valid_until: '2030-03-01', warn_from: null, basis_id: 'ex-1' };
    const ok = await renderApp({ path: '/' });
    await until(() => ok.text().includes('Erika Muster'));
    expect(ok.text()).not.toContain('Bescheid des Finanzamts');
  });
});

describe('banners of the data key and the restore', () => {
  it('say that externals are locked, and that the numbers wait after a restore', async () => {
    const server = new FakeServer();
    fill(server);
    server.settings.key_state = 'key_changed';
    server.settings.restore_pending = true;
    server.settings.restored_at = '2026-11-20T10:00:00Z';
    const app = await renderApp({ path: '/donors' });
    await until(() => app.text().includes(de('banner.key.key_changed')));
    expect(app.text()).toContain(de('restore.title'));
  });
});
