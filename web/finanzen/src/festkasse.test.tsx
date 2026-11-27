import { beforeEach, describe, expect, it } from 'vitest';
import de from './locales/de.json';
import { errorOf } from './test/book';
import { forgetCount } from './lib/count';
import { FakeServer } from './test/fake-server';
import { button, click, field, openDialog, plain, queryButton, renderApp, submit, type, until } from './test/helpers';
import { settle } from './test/setup-ui';
import { RIGHT_BOOK, RIGHT_READ, RIGHT_SETUP } from './types';

let server: FakeServer;
beforeEach(() => {
  forgetCount();
  server = new FakeServer();
  server.rights = [RIGHT_READ, RIGHT_BOOK, RIGHT_SETUP];
});

const opens = () => server.callsTo('POST', '/api/festkassen');
const closes = () => server.callsTo('POST', /\/close$/);

async function openAccounts() {
  const app = await renderApp({ path: '/accounts' });
  await until(() => app.text().includes('Girokonto'));
  return app;
}

describe('Festkasse öffnen', () => {
  it('is there only with finanzen.einrichten and finanzen.buchen', async () => {
    server.rights = [RIGHT_READ, RIGHT_SETUP];
    const app = await openAccounts();
    expect(queryButton(app.container, de.festkasse.open)).toBeUndefined();
    expect(queryButton(app.container, de.accounts.create)).toBeDefined();
  });

  it('suggests F1 and WGB, sends one call, names the document and offers the sub cash box', async () => {
    server.accounts.push({ ...server.accounts[1]!, id: 'acc-f1', code: 'F1', name: 'Altes Fest', active: false });
    const app = await openAccounts();
    await click(button(app.container, de.festkasse.open));
    const dialog = openDialog();
    expect(field(dialog, 'Kürzel').value).toBe('F2');
    expect(field<HTMLSelectElement>(dialog, de.festkasse.area).value).toBe('WGB');
    expect(field<HTMLSelectElement>(dialog, de.festkasse.from).value).toBe('acc-bank');
    expect(field(dialog, de.festkasse.day).value).toBe('2026-11-25');
    await submit(dialog, de.festkasse.submit);
    await settle();
    expect(errorOf(field(dialog, de.festkasse.name))).toBe(de.accounts.form.nameInvalid);
    expect(opens()).toEqual([]);
    await type(field(dialog, de.festkasse.name), 'Sommerfest');
    await type(field(dialog, de.festkasse.amount), '150');
    await submit(dialog, de.festkasse.submit);
    await until(() => opens().length === 1);
    expect(opens()[0]!.body).toEqual({ code: 'F2', name: 'Sommerfest', default_area: 'WGB', from_account_id: 'acc-bank', amount_cents: 15000, booked_on: '2026-11-25' });
    await until(() => plain(app.text()).includes('Festkasse F2 geöffnet, 150,00 € Wechselgeld umgebucht (Beleg F2-2026-0001).'));
    expect(app.text()).toContain(de.festkasse.whoKeeps);
    await click(button(app.container, de.festkasse.assign));
    await until(() => openDialog().textContent?.includes('Teilkasse F2: Rollen zuordnen') ?? false);
  });

  it('says what the server refused and stays open', async () => {
    const app = await openAccounts();
    await click(button(app.container, de.festkasse.open));
    const dialog = openDialog();
    await type(field(dialog, de.festkasse.name), 'Sommerfest');
    await type(field<HTMLSelectElement>(dialog, de.festkasse.from), 'acc-cash');
    await type(field(dialog, de.festkasse.amount), '999');
    await submit(dialog, de.festkasse.submit);
    await until(() => plain(dialog.textContent ?? '').includes('Die Barkasse wäre am 25.11.2026 im Minus.'));
    server.failNext('POST', /\/api\/festkassen$/, 409, 'code_exists');
    await submit(dialog, de.festkasse.submit);
    await until(() => (dialog.textContent ?? '').includes(de.error.code.code_exists));
    expect(openDialog()).toBe(dialog);
  });
});

describe('Kasse schließen', () => {
  async function counted() {
    const till = server.addTill({ opening_cents: 0 });
    server.addEntry({ account_id: 'acc-cash', booked_on: '2026-11-25', kind: 'TRANSFER_IN', amount_cents: 500, transfer_pair_id: 'p0', lines: [] });
    server.addEntry({ account_id: 'acc-bank', booked_on: '2026-11-25', kind: 'TRANSFER_OUT', amount_cents: 2000, transfer_pair_id: 'p1', lines: [] });
    server.addEntry({ account_id: till.id, booked_on: '2026-11-25', kind: 'TRANSFER_IN', amount_cents: 2000, transfer_pair_id: 'p1', lines: [] });
    const app = await renderApp({ path: `/count?account=${till.id}` });
    await until(() => !!app.container.querySelector('#count-50000') && !!app.container.querySelector('details'));
    await type(app.container.querySelector<HTMLInputElement>('#count-1000')!, '2');
    await submit(app.container, 'Speichern');
    await until(() => app.text().includes(de.count.noEntry));
    return app;
  }

  it('is offered after a count only with finanzen.einrichten and finanzen.buchen', async () => {
    server.rights = [RIGHT_READ, RIGHT_BOOK];
    const app = await counted();
    expect(queryButton(app.container, de.closeBox.button)).toBeUndefined();
  });

  it('suggests the source of the change money, names what follows and closes in one call', async () => {
    const app = await counted();
    await click(button(app.container, de.closeBox.button));
    const dialog = openDialog();
    expect(field<HTMLSelectElement>(dialog, de.closeBox.target).value).toBe('acc-bank');
    expect(plain(dialog.textContent ?? '')).toContain('Das bucht 20,00 € auf K1 · Girokonto zurück und deaktiviert die Kasse.');
    await type(field<HTMLSelectElement>(dialog, de.closeBox.target), 'acc-cash');
    expect(plain(dialog.textContent ?? '')).toContain('auf B1 · Barkasse zurück');
    await click(button(dialog, de.closeBox.confirm));
    await until(() => closes().length === 1);
    expect(closes()[0]!.body).toEqual({ to_account_id: 'acc-cash', day: '2026-11-25' });
    await until(() => plain(app.text()).includes('Kasse T1 geschlossen: 20,00 € auf B1 · Barkasse zurückgebucht, die Kasse ist deaktiviert.'));
    expect(queryButton(app.container, de.closeBox.button)).toBeUndefined();
    expect(server.accounts.find((a) => a.id === 'acc-till')!.active).toBe(false);
  });

  it('shows each refusal with its own text and stays open', async () => {
    const app = await counted();
    await click(button(app.container, de.closeBox.button));
    const dialog = openDialog();
    for (const code of ['not_counted', 'count_stale'] as const) {
      server.failNext('POST', /\/close$/, 409, code);
      await click(button(dialog, de.closeBox.confirm));
      await until(() => (dialog.textContent ?? '').includes(de.error.code[code]));
    }
    server.failNext('POST', /\/close$/, 400, 'invalid');
    await click(button(dialog, de.closeBox.confirm));
    await until(() => (dialog.textContent ?? '').includes(de.error.code.invalid_close));
    expect(openDialog()).toBe(dialog);
  });
});
