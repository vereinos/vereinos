import { describe, expect, it } from 'vitest';
import { createI18n } from './i18n';
import { ERIKA_ADDRESS, fill } from './test/data';
import { FakeServer } from './test/fake-server';
import { button, click, eventually, field, openDialog, queryButton, renderApp, submit, type, until } from './test/helpers';
import { RIGHT_CONFIRM, RIGHT_MANAGE, RIGHT_READ } from './types';

const de = createI18n('de').t;

async function createDialog() {
  const app = await renderApp({ path: '/donors' });
  await click(await eventually(() => button(app.container, 'Spender anlegen')));
  const d = openDialog();
  await until(() => d.querySelector('option[value="m-anna"]') !== null);
  return { app, d };
}

async function external(d: HTMLElement, name: string, street: string, postcode: string, city: string) {
  await click(d.querySelectorAll('input[type="radio"]')[1]);
  await type(field(d, 'Name'), name);
  await type(field(d, 'Straße und Hausnummer'), street);
  await type(field(d, 'Postleitzahl'), postcode);
  await type(field(d, 'Ort'), city);
}

describe('donors', () => {
  it('lists kind, name, place and count; members by name with spenden.verwalten; a search in the page', async () => {
    const server = new FakeServer();
    fill(server);
    server.addDonor({ id: 'donor-gone', kind: 'member', member: 'm-gone', blocked: true });
    const app = await renderApp({ path: '/donors' });
    await until(() => app.text().includes('Anna Ahorn') && app.text().includes('Erika Muster'));
    expect(app.text()).toContain('09111 Chemnitz');
    expect(app.text()).not.toContain('Lindenweg');
    expect(app.text()).toContain('gelöschter Spender');
    expect(app.text()).toContain('1 Zuwendung');
    await type(field(app.container, 'Suche nach Name oder Ort'), 'erika');
    expect(app.text()).not.toContain('Anna Ahorn');
    expect(app.text()).toContain('Erika Muster');
  });

  it('a member who is a donor already opens that donor', async () => {
    const server = new FakeServer();
    fill(server);
    const { app, d } = await createDialog();
    await type(field<HTMLSelectElement>(d, 'Mitglied wählen'), 'm-anna');
    await submit(d, 'Anlegen');
    await until(() => app.path() === '/donor?id=donor-anna');
    await until(() => app.text().includes(de('donors.exists')));
    expect(server.donors.filter((x) => x.member === 'm-anna')).toHaveLength(1);
  });

  it('a new external with possible duplicates gets the hint with links', async () => {
    const server = new FakeServer();
    fill(server);
    const { app, d } = await createDialog();
    await external(d, 'Erika Muster', 'Neuer Weg 2', '09111', 'Chemnitz');
    await submit(d, 'Anlegen');
    await until(() => app.text().includes('Es gibt schon einen Spender mit diesem Namen'));
    const links = [...app.container.querySelectorAll('main a')].map((a) => [a.textContent, a.getAttribute('href')]);
    expect(links).toContainEqual(['Vorhandener Spender 1', '/donor?id=donor-erika']);
    expect(links.find((l) => l[0] === 'Neu angelegter Spender')?.[1]).toMatch(/^\/donor\?id=donor-\d+$/);
    expect(server.callsTo('POST', '/api/donors')[0]!.body).toEqual({ name: 'Erika Muster', address: { street: 'Neuer Weg 2', postcode: '09111', city: 'Chemnitz', country: null } });
    // The address typed in does not stay in the mutation cache.
    await until(() => !JSON.stringify(app.client.getMutationCache().getAll().map((m) => m.state.variables)).includes('Neuer Weg 2'));
  });

  it('sends no incomplete address; an empty one is no address', async () => {
    const server = new FakeServer();
    fill(server);
    const { d } = await createDialog();
    await external(d, 'Hans Neu', 'Weg 1', '', 'Chemnitz');
    await submit(d, 'Anlegen');
    expect(field(d, 'Postleitzahl').getAttribute('aria-invalid')).toBe('true');
    expect(server.callsTo('POST', '/api/donors')).toHaveLength(0);
    await type(field(d, 'Straße und Hausnummer'), '');
    await type(field(d, 'Ort'), '');
    await submit(d, 'Anlegen');
    await until(() => server.callsTo('POST', '/api/donors').length === 1);
    expect(server.callsTo('POST', '/api/donors')[0]!.body).toEqual({ name: 'Hans Neu', address: null });
  });

  it.each([
    ['key_unavailable', 503],
    ['key_changed', 409],
  ] as const)('%s keeps externals out with its text', async (state, status) => {
    const server = new FakeServer();
    fill(server);
    server.settings.key_state = state;
    const { app, d } = await createDialog();
    expect(app.text()).toContain(de(`banner.key.${state}`));
    await external(d, 'Hans Neu', '', '', '');
    await submit(d, 'Anlegen');
    await until(() => d.textContent?.includes(de(`error.code.${state}`)) ?? false);
    expect(server.callsTo('POST', '/api/donors')).toHaveLength(1);
    expect(status).toBeGreaterThan(0);
  });

  it('donor_blocked, is_member and in_use show their texts', async () => {
    const server = new FakeServer();
    fill(server);
    server.donors[0]!.blocked = true;
    const { d } = await createDialog();
    await type(field<HTMLSelectElement>(d, 'Mitglied wählen'), 'm-anna');
    await submit(d, 'Anlegen');
    await until(() => d.textContent?.includes('Der Spender ist gesperrt (Mitglied gelöscht).') ?? false);

    const erika = await renderApp({ path: '/donor?id=donor-erika' });
    await click(await eventually(() => button(erika.container, 'Ändern')));
    const edit = openDialog(erika.container);
    await type(field(edit, 'Straße und Hausnummer'), 'Lindenweg 7');
    server.failNext('PUT', /donors/, 409, 'is_member');
    await submit(edit, 'Speichern');
    await until(() => edit.textContent?.includes(de('error.code.is_member')) ?? false);

    server.addDonor({ id: 'donor-empty', kind: 'external', name: 'Leer Mann' });
    const empty = await renderApp({ path: '/donor?id=donor-empty' });
    await click(await eventually(() => button(empty.container, 'Löschen')));
    server.failNext('DELETE', /donors/, 409, 'in_use');
    await click(button(openDialog(empty.container), 'Löschen'));
    await until(() => openDialog(empty.container).textContent?.includes('Der Spender hat Zuwendungen und lässt sich nicht löschen.') ?? false);
  });

  it('changes an external with the address entered anew; deletes one without donations', async () => {
    const server = new FakeServer();
    fill(server);
    const app = await renderApp({ path: '/donor?id=donor-erika' });
    await click(await eventually(() => button(app.container, 'Ändern')));
    const d = openDialog();
    expect(field(d, 'Name').value).toBe('Erika Muster');
    expect(field(d, 'Straße und Hausnummer').value).toBe('');
    expect(field(d, 'Postleitzahl').value).toBe('09111');
    await submit(d, 'Speichern');
    expect(server.callsTo('PUT', /donors/)).toHaveLength(0);
    await type(field(d, 'Straße und Hausnummer'), 'Neuer Weg 3');
    await submit(d, 'Speichern');
    await until(() => app.text().includes('Spender geändert.'));
    await until(() => !JSON.stringify(app.client.getMutationCache().getAll().map((m) => m.state.variables)).includes('Neuer Weg 3'));
    expect(server.callsTo('PUT', '/api/donors/donor-erika')[0]!.body).toEqual({ name: 'Erika Muster', address: { street: 'Neuer Weg 3', postcode: '09111', city: 'Chemnitz', country: null } });
    expect(queryButton(app.container, 'Löschen')).toBeUndefined();

    server.addDonor({ id: 'donor-empty', kind: 'external', name: 'Leer Mann' });
    const empty = await renderApp({ path: '/donor?id=donor-empty' });
    await click(await eventually(() => button(empty.container, 'Löschen')));
    await click(button(openDialog(), 'Löschen'));
    await until(() => empty.path() === '/donors');
    await until(() => empty.text().includes('Spender gelöscht.'));
  });
});

describe('deleting a donor', () => {
  it('goes to the list although the page of the donor turns into "not found" before the list is loaded again', async () => {
    const server = new FakeServer();
    fill(server);
    server.addDonor({ id: 'donor-empty', kind: 'external', name: 'Leer Mann' });
    const app = await renderApp({ path: '/donor?id=donor-empty' });
    await click(await eventually(() => button(app.container, 'Löschen')));
    const release = server.holdOnly('GET', /^\/api\/donors$/);
    await click(button(openDialog(), 'Löschen'));
    await until(() => server.callsTo('GET', '/api/donors/donor-empty').length >= 2 && !app.text().includes('Leer Mann'));
    release();
    await until(() => app.path() === '/donors');
    await until(() => app.text().includes('Spender gelöscht.'));
  });
});

describe('showing the full address', () => {
  it('fetches it only after the confirmation; after closing it is neither in the DOM nor in the cache', async () => {
    const server = new FakeServer();
    server.rights = [RIGHT_READ, RIGHT_CONFIRM];
    fill(server);
    const app = await renderApp({ path: '/donor?id=donor-erika' });
    await click(await eventually(() => button(app.container, 'Anschrift anzeigen')));
    const d = openDialog();
    expect(d.textContent).toContain(de('donor.addressLogged'));
    expect(server.callsTo('GET', /address/)).toHaveLength(0);
    await click(button(d, 'Anzeigen'));
    await until(() => d.textContent?.includes(ERIKA_ADDRESS.street) ?? false);
    expect(server.callsTo('GET', '/api/donors/donor-erika/address')).toHaveLength(1);
    expect(app.text().replace(d.textContent ?? '', '')).not.toContain(ERIKA_ADDRESS.street);
    await click(button(d, 'Schließen'));
    expect(document.body.textContent).not.toContain(ERIKA_ADDRESS.street);
    const cached = JSON.stringify([...app.client.getQueryCache().getAll().map((q) => q.state.data), ...app.client.getMutationCache().getAll().map((m) => m.state.data)]);
    expect(cached).not.toContain(ERIKA_ADDRESS.street);
    expect(app.path()).toBe('/donor?id=donor-erika');
    // Again: the notice first, a new call.
    await click(button(app.container, 'Anschrift anzeigen'));
    expect(openDialog().textContent).not.toContain(ERIKA_ADDRESS.street);
    expect(server.callsTo('GET', /address/)).toHaveLength(1);
  });

  it('members have no address button; without spenden.bestaetigen nobody has one', async () => {
    const server = new FakeServer();
    server.rights = [RIGHT_READ, RIGHT_MANAGE];
    fill(server);
    const app = await renderApp({ path: '/donor?id=donor-erika' });
    await until(() => app.text().includes('Jugendarbeit'));
    expect(queryButton(app.container, 'Anschrift anzeigen')).toBeUndefined();
    server.rights = [RIGHT_READ, RIGHT_CONFIRM];
    const anna = await renderApp({ path: '/donor?id=donor-anna' });
    await until(() => anna.text().includes('50,00'));
    expect(queryButton(anna.container, 'Anschrift anzeigen')).toBeUndefined();
  });
});
