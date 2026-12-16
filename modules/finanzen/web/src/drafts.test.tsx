import { describe, expect, it } from 'vitest';
import { book, chip, kindRadio, openBook } from './test/book';
import { FakeServer } from './test/fake-server';
import { button, click, field, openDialog, plain, queryButton, renderApp, type, until } from './test/helpers';

describe('drafts', () => {
  it('saves an empty form, then updates the same draft', async () => {
    const server = new FakeServer();
    const app = await openBook();
    await click(button(app.container, 'Als Entwurf speichern'));
    await until(() => app.text().includes('Entwurf gespeichert'));
    const [post] = server.callsTo('POST', '/api/drafts');
    expect(post!.body).toEqual({
      account_id: 'acc-bank',
      payload: { kind: 'IN', account_id: 'acc-bank', booked_on: '2026-11-25', text: '', lines: [{ area: 'IDEELL', category_id: '', cost_center_id: null }] },
    });
    expect(plain(app.text())).toContain('Er bleibt bis 04.12.2026.');
    const id = server.drafts[0]!.id;
    expect(app.path()).toBe(`/book?draft=${id}`);
    await type(field(app.container, 'Text'), 'Rechnung 4');
    await click(button(app.container, 'Als Entwurf speichern'));
    await until(() => server.callsTo('PUT', `/api/drafts/${id}`).length === 1);
    expect(server.callsTo('POST', '/api/drafts')).toHaveLength(1);
    expect(server.drafts[0]!.payload.text).toBe('Rechnung 4');
  });

  it('a draft without an area leaves the field out', async () => {
    const server = new FakeServer();
    const app = await openBook('/book?account=acc-cash');
    expect(chip(app.container).value).toBe('');
    await click(button(app.container, 'Als Entwurf speichern'));
    await until(() => server.callsTo('POST', '/api/drafts').length === 1);
    expect(server.callsTo('POST', '/api/drafts')[0]!.body).toMatchObject({
      payload: { kind: 'IN', account_id: 'acc-cash', lines: [{ category_id: '', cost_center_id: null }] },
    });
    expect((server.callsTo('POST', '/api/drafts')[0]!.body as { payload: { lines: object[] } }).payload.lines[0]).not.toHaveProperty('area');
  });

  it('the cash book lists the drafts of the account with expiry and reminder; "Fortsetzen" fills the form and booking sends draft_id', async () => {
    const server = new FakeServer();
    const d = server.addDraft({
      reminder: true,
      payload: { kind: 'OUT', account_id: 'acc-bank', booked_on: '2026-11-20', text: 'Hallenmiete Mai', lines: [{ area: 'IDEELL', category_id: 'cat-rent', cost_center_id: 'cc-fest', amount_cents: 4550 }] },
    });
    server.addDraft({ account_id: 'acc-cash', payload: { kind: 'IN', account_id: 'acc-cash', text: 'Kaffeekasse' } });
    const app = await renderApp();
    await until(() => app.text().includes('Hallenmiete Mai'));
    const text = plain(app.text());
    expect(text).toContain('Offene Entwürfe');
    expect(text).toContain('bleibt bis 04.12.2026');
    expect(text).toContain('Bitte bald buchen');
    expect(text).toContain('45,50 €');
    expect(text).not.toContain('Kaffeekasse');
    await click(button(app.container, 'Entwurf „Hallenmiete Mai“ fortsetzen'));
    await until(() => !!app.container.querySelector('form'));
    expect(app.path()).toBe(`/book?draft=${d.id}`);
    expect(kindRadio(app.container, 'Ausgabe').checked).toBe(true);
    expect(field(app.container, 'Text').value).toBe('Hallenmiete Mai');
    expect(field(app.container, 'Betrag in Euro').value).toBe('45,50');
    expect(field(app.container, 'Tag').value).toBe('2026-11-20');
    expect(field<HTMLSelectElement>(app.container, 'Kategorie').value).toBe('cat-rent');
    expect(field<HTMLSelectElement>(app.container, 'Kostenstelle (optional)').value).toBe('cc-fest');
    // IDEELL differs from what the category suggests (ZB): it was chosen by hand and stays.
    expect(chip(app.container).value).toBe('IDEELL');
    await book(app.container, 'Entwurf buchen');
    await until(() => app.text().includes('Gebucht'));
    expect(server.callsTo('POST', '/api/entries')[0]!.body).toMatchObject({ draft_id: d.id, kind: 'OUT', lines: [{ area: 'IDEELL', category_id: 'cat-rent', cost_center_id: 'cc-fest', amount_cents: 4550 }] });
    expect(server.drafts.map((x) => x.id)).not.toContain(d.id);
    // The draft just booked is never asked for again.
    expect(server.callsTo('GET', `/api/drafts/${d.id}`)).toHaveLength(1);
  });

  it('draft_not_found shows its text and the draft leaves the list', async () => {
    const server = new FakeServer();
    const d = server.addDraft({ payload: { kind: 'IN', account_id: 'acc-bank', text: 'Weg' } });
    const app = await renderApp();
    await until(() => app.text().includes('Weg'));
    server.drafts = [];
    await click(button(app.container, 'Entwurf „Weg“ verwerfen'));
    await click(button(openDialog(), 'Verwerfen'));
    await until(() => app.text().includes('Der Entwurf ist abgelaufen oder schon gebucht.'));
    expect(queryButton(app.container, 'Entwurf „Weg“ fortsetzen')).toBeUndefined();
    expect(server.callsTo('DELETE', `/api/drafts/${d.id}`)).toHaveLength(1);
  });

  it('booking a draft that is gone shows the text and drops it', async () => {
    const server = new FakeServer();
    const d = server.addDraft({ payload: { kind: 'IN', account_id: 'acc-bank', text: 'Spende Kasse', lines: [{ area: 'IDEELL', category_id: 'cat-fee', cost_center_id: null, amount_cents: 100 }] } });
    const app = await openBook(`/book?draft=${d.id}`);
    server.failNext('POST', /^\/api\/entries$/, 404, 'draft_not_found');
    await book(app.container, 'Entwurf buchen');
    await until(() => app.text().includes('Der Entwurf ist abgelaufen oder schon gebucht.'));
    expect(app.path()).toBe('/book?account=acc-bank');
    expect(button(app.container, 'Buchen')).toBeDefined();
  });

  it('a draft that is gone on opening says so', async () => {
    new FakeServer();
    const app = await renderApp({ path: '/book?draft=d-weg' });
    await until(() => app.text().includes('Der Entwurf ist abgelaufen oder schon gebucht.'));
    expect(field(app.container, 'Text').value).toBe('');
  });

  it('discarding asks first and sends DELETE', async () => {
    const server = new FakeServer();
    const d = server.addDraft({ payload: { kind: 'IN', account_id: 'acc-bank', text: 'Verworfen' } });
    const app = await renderApp();
    await until(() => app.text().includes('Verworfen'));
    await click(button(app.container, 'Entwurf „Verworfen“ verwerfen'));
    const dialog = openDialog();
    expect(dialog.textContent).toContain('Entwurf verwerfen?');
    expect(server.callsTo('DELETE', /^\/api\/drafts\//)).toEqual([]);
    await click(button(dialog, 'Abbrechen'));
    expect(server.callsTo('DELETE', /^\/api\/drafts\//)).toEqual([]);
    await click(button(app.container, 'Entwurf „Verworfen“ verwerfen'));
    await click(button(openDialog(), 'Verwerfen'));
    await until(() => app.text().includes('Entwurf verworfen.'));
    expect(server.callsTo('DELETE', `/api/drafts/${d.id}`)).toHaveLength(1);
    expect(server.drafts).toEqual([]);
  });

  it('a transfer draft keeps target and amount', async () => {
    const server = new FakeServer();
    const app = await openBook();
    await click(kindRadio(app.container, 'Umbuchung'));
    await type(field<HTMLSelectElement>(app.container, 'Auf Konto'), 'acc-cash');
    await type(field(app.container, 'Betrag in Euro'), '7');
    await click(button(app.container, 'Als Entwurf speichern'));
    await until(() => server.drafts.length === 1);
    expect(server.drafts[0]!.payload).toEqual({ kind: 'TRANSFER', account_id: 'acc-bank', booked_on: '2026-11-25', text: '', to_account_id: 'acc-cash', amount_cents: 700 });
  });
});
