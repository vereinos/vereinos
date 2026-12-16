import { describe, expect, it } from 'vitest';
import { FakeServer } from './test/fake-server';
import { fill } from './test/data';
import { button, click, field, renderApp, submit, type, until } from './test/helpers';

async function openRates(server: FakeServer) {
  fill(server);
  const app = await renderApp({ path: '/rates' });
  await until(() => app.text().includes('Erwachsene'));
  await click(button(app.container, 'Satz anlegen für Jugend'));
  return app;
}

async function fillRate(root: ParentNode, amount: string) {
  await type(field(root, 'Betrag in Euro'), amount);
  await type(field<HTMLSelectElement>(root, 'Rhythmus'), 'QUARTER');
  await type(field(root, 'Gilt ab'), '2027-04');
  await type(field(root, 'Fällig nach Tagen'), '14');
}

describe('fee rate form', () => {
  it('takes euros with a comma and sends cents', async () => {
    const server = new FakeServer();
    const app = await openRates(server);
    await fillRate(app.container, '12,5');
    await submit(app.container, 'Speichern');
    await until(() => server.callsTo('POST', '/api/fee-rates').length === 1);
    expect(server.callsTo('POST', '/api/fee-rates')[0]!.body).toEqual({
      fee_type_id: 'ft-jug',
      amount_cents: 1250,
      period_kind: 'QUARTER',
      valid_from: '2027-04-01',
      due_offset_days: 14,
    });
    await until(() => !app.container.querySelector('dialog[open]'));
    await until(() => app.text().replace(/\s/g, ' ').includes('ab April 2027: 12,50 € vierteljährlich, fällig nach 14 Tagen'));
  });

  it.each(['0,005', 'zwölf', '100000,01'])('refuses %j at the field and sends nothing', async (amount) => {
    const server = new FakeServer();
    const app = await openRates(server);
    await fillRate(app.container, amount);
    await submit(app.container, 'Speichern');
    expect(app.text()).toContain('Gib einen Betrag in Euro ein, höchstens mit Cent');
    expect(field(app.container, 'Betrag in Euro').getAttribute('aria-invalid')).toBe('true');
    expect(server.callsTo('POST', '/api/fee-rates')).toHaveLength(0);
  });

  it('refuses a due offset beyond the period', async () => {
    const server = new FakeServer();
    const app = await openRates(server);
    await fillRate(app.container, '10');
    await type(field(app.container, 'Fällig nach Tagen'), '90');
    await submit(app.container, 'Speichern');
    expect(app.text()).toContain('Gib eine ganze Zahl von 0 bis 89 ein.');
    expect(server.callsTo('POST', '/api/fee-rates')).toHaveLength(0);
  });

  it.each([
    [409, 'conflict', 'Für diese Beitragsart gibt es ab diesem Monat schon einen Satz.'],
    [422, 'unknown_fee_type', 'Diese Beitragsart gibt es im Verein nicht mehr.'],
    [503, 'core_unavailable', 'Der Verein ist gerade nicht erreichbar'],
    [400, 'invalid', 'Eine Angabe passt nicht.'],
  ])('shows %d %s in the dialog and keeps it open', async (status, code, text) => {
    const server = new FakeServer();
    const app = await openRates(server);
    server.failNext('POST', /^\/api\/fee-rates$/, status, code);
    await fillRate(app.container, '12,5');
    await submit(app.container, 'Speichern');
    await until(() => app.text().includes(text));
    const dialog = app.container.querySelector('dialog[open]')!;
    expect(dialog.textContent).toContain(text);
    expect(field(dialog, 'Betrag in Euro').value).toBe('12,5');
  });
});

describe('reductions', () => {
  it('a reduction with a fixed amount sends cents', async () => {
    const server = new FakeServer();
    const app = await renderApp({ path: '/reductions' });
    await until(() => app.text().includes('Noch keine Ermäßigungen'));
    await click(button(app.container, 'Ermäßigung anlegen'));
    await type(field(app.container, 'Name'), 'Familienrabatt');
    await type(field<HTMLSelectElement>(app.container, 'Art'), 'FIXED');
    await type(field(app.container, 'Betrag in Euro'), '10,5');
    await submit(app.container, 'Speichern');
    await until(() => server.callsTo('POST', '/api/reductions').length === 1);
    expect(server.callsTo('POST', '/api/reductions')[0]!.body).toEqual({ name: 'Familienrabatt', kind: 'FIXED', value: 1050, needs_proof: false });
  });

  it('explains 409 in_use when deleting and keeps the dialog open', async () => {
    const server = new FakeServer();
    fill(server);
    server.failNext('DELETE', /^\/api\/reductions\//, 409, 'in_use');
    const app = await renderApp({ path: '/reductions' });
    await until(() => app.text().includes('Schüler'));
    await click(button(app.container, 'Ermäßigung Schüler löschen'));
    await click(button(app.container.querySelector('dialog[open]')!, 'Löschen'));
    await until(() => app.text().includes('Diese Ermäßigung hat noch mindestens ein Mitglied.'));
    expect(app.container.querySelector('dialog[open]')?.textContent).toContain('Entferne zuerst die Zuordnungen');
  });

  it('explains 409 in_use when switching the proof off', async () => {
    const server = new FakeServer();
    fill(server);
    server.failNext('PUT', /^\/api\/reductions\//, 409, 'in_use');
    const app = await renderApp({ path: '/reductions' });
    await until(() => app.text().includes('Schüler'));
    await click(button(app.container, 'Ermäßigung Schüler ändern'));
    await click(field(app.container, 'Nachweis nötig (z. B. Schülerausweis)'));
    await submit(app.container, 'Speichern');
    await until(() => app.text().includes('„Nachweis nötig“ lässt sich nicht abschalten'));
    expect(app.container.querySelector('dialog[open]')).not.toBeNull();
  });

  it('assigns a reduction to a member found by name, and explains 409 overlap at the dialog', async () => {
    const server = new FakeServer();
    fill(server);
    server.failNext('POST', /^\/api\/member-reductions$/, 409, 'overlap');
    const app = await renderApp({ path: '/reductions' });
    await until(() => app.text().includes('Anna Ahorn'));
    await click(button(app.container, 'Ermäßigung zuordnen'));
    const dialog = app.container.querySelector('dialog[open]')!;
    await type(field(dialog, 'Mitglied suchen'), 'birk');
    const options = [...field<HTMLSelectElement>(dialog, 'Mitglied').options].map((o) => o.textContent);
    expect(options).toEqual(['Bitte wählen', 'Bernd Birke (Nr. 2)']);
    await type(field<HTMLSelectElement>(dialog, 'Mitglied'), 'm-bernd');
    await type(field(dialog, 'Gültig ab'), '2027-01-01');
    await type(field(dialog, 'Nachweis geprüft am'), '2026-12-15');
    await submit(dialog, 'Speichern');
    await until(() => app.text().includes('Dieses Mitglied hat in diesem Zeitraum schon eine Ermäßigung.'));
    expect(app.container.querySelector('dialog[open]')).not.toBeNull();
    await submit(app.container.querySelector('dialog[open]')!, 'Speichern');
    await until(() => server.callsTo('POST', '/api/member-reductions').length === 2);
    expect(server.callsTo('POST', '/api/member-reductions')[1]!.body).toEqual({
      member: 'm-bernd',
      reduction_id: 'red-1',
      valid_from: '2027-01-01',
      valid_to: null,
      proof_checked_on: '2026-12-15',
    });
  });

  it('finds assignments by name', async () => {
    const server = new FakeServer();
    fill(server);
    const app = await renderApp({ path: '/reductions' });
    await until(() => app.text().includes('Anna Ahorn'));
    await type(field(app.container, 'Suche nach Namen'), 'ceder');
    expect(app.text()).not.toContain('Anna Ahorn');
    expect(app.text()).toContain('Kein Mitglied passt zur Suche.');
  });
});

describe('payers', () => {
  it('saves the payer and the method, and explains 409 payer_chain in the dialog', async () => {
    const server = new FakeServer();
    fill(server);
    server.failNext('PUT', /^\/api\/payers\//, 409, 'payer_chain');
    const app = await renderApp({ path: '/payers' });
    await until(() => app.text().includes('Clara Ceder'));
    expect(app.text()).toContain('Anna Ahorn, Lastschrift');
    expect(app.text()).toContain('noch kein Zahler eingetragen');
    await click(button(app.container, 'Zahler von Anna Ahorn ändern'));
    const dialog = app.container.querySelector('dialog[open]')!;
    await type(field<HTMLSelectElement>(dialog, 'Wer zahlt?'), 'm-clara');
    await submit(dialog, 'Speichern');
    await until(() => app.text().includes('Wer für andere zahlt, kann selbst keinen Zahler haben, und wer einen Zahler hat'));
    expect(app.container.querySelector('dialog[open]')).not.toBeNull();

    await type(field<HTMLSelectElement>(app.container.querySelector('dialog[open]')!, 'Wer zahlt?'), '');
    await type(field<HTMLSelectElement>(app.container.querySelector('dialog[open]')!, 'Zahlweg'), 'TRANSFER');
    await submit(app.container.querySelector('dialog[open]')!, 'Speichern');
    await until(() => server.callsTo('PUT', '/api/payers/m-anna').length === 2);
    expect(server.callsTo('PUT', '/api/payers/m-anna')[1]!.body).toEqual({ payer_member: null, method: 'TRANSFER' });
    await until(() => app.text().includes('zahlt selbst, Überweisung'));
  });

  it('finds members by name or number', async () => {
    const server = new FakeServer();
    fill(server);
    const app = await renderApp({ path: '/payers' });
    await until(() => app.text().includes('Clara Ceder'));
    await type(field(app.container, 'Suche nach Namen'), '2');
    expect(app.text()).toContain('Bernd Birke');
    expect(app.text()).not.toContain('Clara Ceder');
  });
});
