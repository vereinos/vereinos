import { describe, expect, it } from 'vitest';
import { accountHeader, apiary, FakeServer, feedType, hive } from './test/fake-server';
import { button, click, controls, field, queryButton, renderApp, submit, type } from './test/helpers';
import { setOnline } from './test/setup';
import { type ApiaryRole, RIGHT_READ } from './types';

/** The open <dialog>; a closed one is not there for a person. */
function dialog(): HTMLDialogElement {
  const d = document.querySelector<HTMLDialogElement>('dialog[open]');
  if (!d) throw new Error('no open dialog');
  return d;
}

/** The text a control points at with aria-describedby. */
function reason(el: Element) {
  const id = el.getAttribute('aria-describedby');
  return id ? id.split(' ').map((x) => document.getElementById(x)?.textContent ?? '').join(' ') : undefined;
}

/** The section of the page with this heading. */
function section(root: ParentNode, heading: string): HTMLElement {
  const h = [...root.querySelectorAll('h2')].find((e) => e.textContent?.trim() === heading);
  if (!h) throw new Error(`no section "${heading}"`);
  return h.closest('section')!;
}

const SIRUP = feedType();
const TEIG = feedType({ id: '22222222-2222-4333-8444-555555555555', label: 'Teig vom Nachbarn', form: 'FONDANT', density: null, sugarContent: 88 });

describe('feed types', () => {
  function seed(server: FakeServer) {
    server.apiaries = [apiary()];
    server.hives = [hive()];
    // Copies: the fake server changes what it stores.
    server.feedTypes = [{ ...SIRUP }, { ...TEIG }];
  }

  it('lists the own feed types without apiaryId, with form, sugar and density or "fest"', async () => {
    const server = new FakeServer().install();
    seed(server);
    let app = await renderApp({ path: '/apiaries' });
    await click(button(app.container, 'Futtersorten'));
    expect(app.path()).toBe('/feed-types');
    expect(server.calls()).toContain('GET /api/users/feed-types');
    const items = [...app.container.querySelectorAll('ul[aria-label="Eigene Futtersorten"] > li')].map((l) => l.textContent);
    expect(items).toEqual(['Mein SirupInvertsirup · 70 % Zucker · 1,3 g/ml', 'Teig vom NachbarnFutterteig (Fondant) · 88 % Zucker · fest']);

    server.feedTypes = [];
    app = await renderApp({ path: '/feed-types' });
    expect(app.text()).toContain('Noch keine eigenen Futtersorten – die 10 eingebauten stehen immer zur Wahl.');
    await click(button(app.container, 'Sorte anlegen'));
    expect(dialog().querySelector('h2')?.textContent).toBe('Futtersorte anlegen');
    // The focus starts on the first field.
    expect(document.activeElement).toBe(field(dialog(), 'Name'));
  });

  it('creates a solid feed type with density null and never sends archived', async () => {
    const server = new FakeServer().install();
    seed(server);
    const app = await renderApp({ path: '/feed-types' });
    await click(button(app.container, 'Sorte anlegen'));
    const d = dialog();
    await type(field(d, 'Name'), '  Mein Teig  ');
    await type(field<HTMLSelectElement>(d, 'Form'), 'FONDANT');
    // Solid forms have no density.
    expect(() => field(d, 'Dichte in g/ml (optional)')).toThrow();
    await type(field(d, 'Zuckergehalt (%)'), '75');
    await submit(d, 'Speichern');
    expect(server.lastBody('POST', '/api/users/feed-types')).toEqual({
      label: 'Mein Teig',
      form: 'FONDANT',
      sugarContent: 75,
      density: null,
    });
    expect(document.querySelector('dialog[open]')).toBeNull();
    expect(app.text()).toContain('Mein Teig');
  });

  it('takes a comma in density and sugar of a syrup', async () => {
    const server = new FakeServer().install();
    seed(server);
    const app = await renderApp({ path: '/feed-types' });
    await click(button(app.container, 'Sorte anlegen'));
    const d = dialog();
    await type(field(d, 'Name'), 'Sirup 3:2 selbst');
    await type(field<HTMLSelectElement>(d, 'Form'), 'SYRUP');
    await type(field(d, 'Zuckergehalt (%)'), '61,5');
    await type(field(d, 'Dichte in g/ml (optional)'), '1,3');
    await submit(d, 'Speichern');
    expect(server.lastBody('POST', '/api/users/feed-types')).toEqual({
      label: 'Sirup 3:2 selbst',
      form: 'SYRUP',
      sugarContent: 61.5,
      density: 1.3,
    });
  });

  it('checks the fields like the server and sends nothing then', async () => {
    const server = new FakeServer().install();
    seed(server);
    const app = await renderApp({ path: '/feed-types' });
    await click(button(app.container, 'Sorte anlegen'));
    const d = dialog();
    await type(field(d, 'Name'), '   ');
    await type(field(d, 'Zuckergehalt (%)'), '101');
    await type(field(d, 'Dichte in g/ml (optional)'), '2,5');
    await submit(d, 'Speichern');
    expect(d.textContent).toContain('Bitte ausfüllen.');
    expect(d.textContent).toContain('Bitte eine Zahl von 0 bis 100 angeben, z. B. 61,5.');
    expect(d.textContent).toContain('Bitte eine Zahl über 0 bis höchstens 2 angeben');
    expect(server.sent).toEqual([]);
  });

  it('edits with PUT and the four fields; a solid form drops the density', async () => {
    const server = new FakeServer().install();
    seed(server);
    const app = await renderApp({ path: '/feed-types' });
    await click(button(app.container, 'Mein Sirup bearbeiten'));
    const d = dialog();
    expect(d.querySelector('h2')?.textContent).toBe('Futtersorte bearbeiten');
    expect(field(d, 'Dichte in g/ml (optional)').value).toBe('1,3');
    expect(field(d, 'Zuckergehalt (%)').value).toBe('70');
    await type(field(d, 'Name'), 'Mein Sirup neu');
    await submit(d, 'Speichern');
    expect(server.lastBody('PUT', `/api/users/feed-types/${SIRUP.id}`)).toEqual({
      label: 'Mein Sirup neu',
      form: 'INVERT_SYRUP',
      sugarContent: 70,
      density: 1.3,
    });

    await click(button(app.container, 'Mein Sirup neu bearbeiten'));
    await type(field<HTMLSelectElement>(dialog(), 'Form'), 'CANDY');
    await submit(dialog(), 'Speichern');
    expect(server.lastBody('PUT', `/api/users/feed-types/${SIRUP.id}`)).toEqual({
      label: 'Mein Sirup neu',
      form: 'CANDY',
      sugarContent: 70,
      density: null,
    });
  });

  it('archives with PUT {archived}, lists it under "Archiviert" and restores it', async () => {
    const server = new FakeServer().install();
    seed(server);
    const app = await renderApp({ path: '/feed-types' });
    expect(() => section(app.container, 'Archiviert')).toThrow();
    await click(button(app.container, 'Mein Sirup archivieren'));
    expect(server.lastBody('PUT', `/api/users/feed-types/${SIRUP.id}`)).toEqual({ archived: true });
    expect(section(app.container, 'Archiviert').textContent).toContain('Mein Sirup');
    expect(app.container.querySelector('ul[aria-label="Eigene Futtersorten"]')?.textContent).not.toContain('Mein Sirup');

    await click(button(app.container, 'Mein Sirup wiederherstellen'));
    expect(server.lastBody('PUT', `/api/users/feed-types/${SIRUP.id}`)).toEqual({ archived: false });
    expect(() => section(app.container, 'Archiviert')).toThrow();
  });

  it('deletes after a confirmation that names what feedings keep', async () => {
    const server = new FakeServer().install();
    seed(server);
    const app = await renderApp({ path: '/feed-types' });
    await click(button(app.container, 'Teig vom Nachbarn löschen'));
    const d = dialog();
    expect(d.textContent).toContain('„Teig vom Nachbarn“ löschen?');
    expect(d.textContent).toContain('Fütterungen damit behalten Name, Dichte und Zuckergehalt.');
    expect(document.activeElement?.textContent).toBe('Abbrechen');
    await click(button(d, 'Löschen'));
    expect(server.calls()).toContain(`DELETE /api/users/feed-types/${TEIG.id}`);
    expect(app.text()).not.toContain('Teig vom Nachbarn');
  });

  it('shows a 409 at the field "Name", never the text of the server', async () => {
    const server = new FakeServer().install();
    seed(server);
    const app = await renderApp({ path: '/feed-types' });
    await click(button(app.container, 'Sorte anlegen'));
    const d = dialog();
    await type(field(d, 'Name'), 'mein sirup');
    await type(field(d, 'Zuckergehalt (%)'), '50');
    await submit(d, 'Speichern');
    expect(server.calls()).toContain('POST /api/users/feed-types');
    const name = field(d, 'Name');
    expect(name.getAttribute('aria-invalid')).toBe('true');
    expect(reason(name)).toBe('Diese Sorte gibt es schon.');
    expect(d.textContent).not.toContain('server text');
    expect(d.querySelector('[role="alert"]')).toBeNull();
  });

  it('a change makes the feeding dialog load the feed types of the apiary anew', async () => {
    const server = new FakeServer().install();
    seed(server);
    const app = await renderApp({ path: '/hives/h1' });
    // The page's own reads; those for the snapshot feed: carry the account (lib/offline.ts).
    const atApiary = () =>
      server.fetch.mock.calls.filter(([input, init]) => String(input) === '/api/users/feed-types?apiaryId=a1' && accountHeader(init) === undefined).length;
    expect(atApiary()).toBe(1);
    await click(button(app.container, 'Stände'));
    await click(button(app.container, 'Futtersorten'));
    await click(button(app.container, 'Mein Sirup archivieren'));
    await click(button(app.container, 'Stände'));
    await click(button(app.container, 'Garten am Bach'));
    await click(button(app.container, 'Volk 1'));
    expect(app.path()).toBe('/hives/h1');
    expect(atApiary()).toBe(2);
    // The archived one is no longer offered for a feeding.
    await click(button(app.container, 'Aktion erfassen'));
    const feed = [...dialog().querySelectorAll<HTMLSelectElement>('select')].find((s) => s.querySelector('optgroup'))!;
    expect([...feed.options].map((o) => o.textContent)).not.toContain('Mein Sirup');
  });

  it('without the right to write shows the list without buttons to change', async () => {
    const server = new FakeServer().install();
    seed(server);
    server.me = { ...server.me, rights: [RIGHT_READ] };
    let app = await renderApp({ path: '/feed-types' });
    expect(app.text()).toContain('Mein Sirup');
    expect(controls(app.container)).toEqual(['Zum Inhalt springen', 'Stände']);
    server.feedTypes = [];
    app = await renderApp({ path: '/feed-types' });
    expect(app.text()).toContain('Noch keine eigenen Futtersorten');
    expect(queryButton(app.container, 'Sorte anlegen')).toBeUndefined();
  });

  it('without network archiving, deleting and saving are off and say why', async () => {
    const server = new FakeServer().install();
    seed(server);
    const app = await renderApp({ path: '/feed-types' });
    setOnline(false);
    await click(document.body);
    for (const name of ['Mein Sirup archivieren', 'Mein Sirup löschen']) {
      const b = button(app.container, name);
      expect(b, name).toHaveProperty('disabled', true);
      expect(reason(b), name).toBe('Ohne Netz geht Speichern und Löschen nicht.');
    }
    await click(button(app.container, 'Mein Sirup bearbeiten'));
    const save = button(dialog(), 'Speichern');
    expect(save).toHaveProperty('disabled', true);
    expect(reason(save)).toBe('Ohne Netz geht Speichern und Löschen nicht.');
    expect(server.sent).toEqual([]);
  });
});

describe('archived hives at the apiary', () => {
  function seed(server: FakeServer, role: ApiaryRole = 'OWNER') {
    server.apiaries = [apiary({ role })];
    server.hives = [
      hive({ id: 'h1', name: 'Volk 1' }),
      hive({ id: 'h2', name: 'Volk 2', status: 'DEAD' }),
      hive({ id: 'h3', name: 'Volk 3', status: 'ARCHIVED' }),
    ];
  }

  it('shows dead hives on top with their badge and archived ones folded below', async () => {
    const server = new FakeServer().install();
    seed(server);
    const app = await renderApp({ path: '/apiaries/a1' });
    expect(server.calls()).toContain('GET /api/hives?apiaryId=a1&includeInactive=true');
    const top = [...app.container.querySelectorAll('section ul.grid > li')].map((l) => l.textContent);
    expect(top).toHaveLength(2);
    expect(top[0]).toContain('Volk 1');
    expect(top[1]).toContain('Volk 2');
    expect(top[1]).toContain('Tot');
    const details = app.container.querySelector('details')!;
    expect(details.open).toBe(false);
    expect(details.querySelector('summary')?.textContent).toBe('Archivierte Völker (1)');
    expect(button(details, 'Volk 3').getAttribute('href')).toBe('/hives/h3');
  });

  it('restores with PATCH {status: ACTIVE}; the hive moves up', async () => {
    const server = new FakeServer().install();
    seed(server);
    const app = await renderApp({ path: '/apiaries/a1' });
    const restore = button(app.container.querySelector('details')!, 'Wiederherstellen');
    expect(restore.getAttribute('aria-label')).toBe('Volk 3 wiederherstellen');
    await click(restore);
    expect(server.lastBody('PATCH', '/api/hives/h3')).toEqual({ status: 'ACTIVE' });
    expect(app.container.querySelector('details')).toBeNull();
    const top = [...app.container.querySelectorAll('section ul.grid > li')].map((l) => l.textContent);
    expect(top).toHaveLength(3);
    expect(top[2]).toContain('Volk 3');
  });

  it('viewers see archived hives without "Wiederherstellen"', async () => {
    const server = new FakeServer().install();
    seed(server, 'VIEWER');
    const app = await renderApp({ path: '/apiaries/a1' });
    const details = app.container.querySelector('details')!;
    expect(queryButton(details, 'Volk 3')).toBeDefined();
    expect(queryButton(details, 'Wiederherstellen')).toBeUndefined();
  });

  it('without network "Wiederherstellen" is off and says why', async () => {
    const server = new FakeServer().install();
    seed(server);
    const app = await renderApp({ path: '/apiaries/a1' });
    setOnline(false);
    await click(document.body);
    const restore = button(app.container.querySelector('details')!, 'Wiederherstellen');
    expect(restore).toHaveProperty('disabled', true);
    expect(reason(restore)).toBe('Ohne Netz geht Speichern und Löschen nicht.');
  });
});

describe('an archived hive', () => {
  function seed(server: FakeServer, role: ApiaryRole, status: 'ACTIVE' | 'ARCHIVED' = 'ARCHIVED') {
    server.apiaries = [apiary({ role })];
    server.hives = [hive({ status })];
  }
  const WRITE = /Bearbeiten|Archivieren|Wiederherstellen|Endgültig löschen|erfassen|einrichten/;

  it.each([
    ['OWNER', ['Wiederherstellen', 'Endgültig löschen']],
    ['EDITOR', ['Wiederherstellen']],
    ['VIEWER', []],
  ] as const)('as %s shows %j', async (role, want) => {
    const server = new FakeServer().install();
    seed(server, role);
    const app = await renderApp({ path: '/hives/h1' });
    expect(controls(app.container).filter((c) => WRITE.test(c))).toEqual(want);
  });

  it('an active hive never offers "Endgültig löschen"', async () => {
    const server = new FakeServer().install();
    seed(server, 'OWNER', 'ACTIVE');
    const app = await renderApp({ path: '/hives/h1' });
    expect(queryButton(app.container, 'Endgültig löschen')).toBeUndefined();
    expect(queryButton(app.container, 'Wiederherstellen')).toBeUndefined();
  });

  it('restores with PATCH {status: ACTIVE} and stays on the hive', async () => {
    const server = new FakeServer().install();
    seed(server, 'EDITOR');
    const app = await renderApp({ path: '/hives/h1' });
    expect(app.text()).toContain('Dieses Volk ist archiviert.');
    await click(button(app.container, 'Wiederherstellen'));
    expect(server.lastBody('PATCH', '/api/hives/h1')).toEqual({ status: 'ACTIVE' });
    expect(app.path()).toBe('/hives/h1');
    expect(controls(app.container)).toContain('Archivieren');
  });

  it('deletes for good after a confirmation and goes to the apiary', async () => {
    const server = new FakeServer().install();
    seed(server, 'OWNER');
    const app = await renderApp({ path: '/hives/h1' });
    await click(button(app.container, 'Endgültig löschen'));
    const d = dialog();
    expect(d.textContent).toContain('„Volk 1“ endgültig löschen?');
    for (const word of ['Zargen', 'Durchsichten', 'Aktionen', 'Schnellkontrollen', 'Behandlungen bleiben für das Bestandsbuch gesperrt']) {
      expect(d.textContent).toContain(word);
    }
    expect(document.activeElement?.textContent).toBe('Abbrechen');
    await click(button(d, 'Endgültig löschen'));
    expect(server.calls()).toContain('DELETE /api/hives/h1/permanent');
    expect(app.path()).toBe('/apiaries/a1');
    expect(app.text()).toContain('An diesem Stand gibt es noch keine Völker.');
    expect(app.container.querySelector('details')).toBeNull();
  });

  it('a 403 says "no permission", never the text of the server', async () => {
    const server = new FakeServer().install();
    seed(server, 'OWNER');
    server.fail['DELETE /api/hives/h1/permanent'] = 403;
    const app = await renderApp({ path: '/hives/h1' });
    await click(button(app.container, 'Endgültig löschen'));
    await click(button(dialog(), 'Endgültig löschen'));
    expect(app.path()).toBe('/hives/h1');
    expect(app.container.querySelector('[role="alert"]')?.textContent).toBe('Dafür fehlt dir die Berechtigung.');
    expect(app.text()).not.toContain('server text');
  });

  it('without network restoring and deleting for good are off and say why', async () => {
    const server = new FakeServer().install();
    seed(server, 'OWNER');
    const app = await renderApp({ path: '/hives/h1' });
    setOnline(false);
    await click(document.body);
    for (const name of ['Wiederherstellen', 'Endgültig löschen']) {
      const b = button(app.container, name);
      expect(b, name).toHaveProperty('disabled', true);
      expect(reason(b), name).toBe('Ohne Netz geht Speichern und Löschen nicht.');
    }
  });
});

describe('origin of a hive', () => {
  it('shows the mother and both offspring with links and status', async () => {
    const server = new FakeServer().install();
    server.apiaries = [apiary()];
    server.hives = [
      hive({
        parentHive: { id: 'h0', name: 'Mutter', status: 'SOLD' },
        offspring: [
          { id: 'h7', name: 'Ableger A', status: 'ACTIVE' },
          { id: 'h8', name: 'Ableger B', status: 'DEAD' },
        ],
      }),
    ];
    const app = await renderApp({ path: '/hives/h1' });
    const s = section(app.container, 'Herkunft');
    expect(s.querySelector('p')?.textContent).toBe('Ableger vonMutterVerkauft');
    expect(button(s, 'Mutter').getAttribute('href')).toBe('/hives/h0');
    expect([...s.querySelectorAll('li')].map((l) => l.textContent)).toEqual(['Ableger AAktiv', 'Ableger BTot']);
    expect(button(s, 'Ableger B').getAttribute('href')).toBe('/hives/h8');
  });

  it('is missing without mother and offspring', async () => {
    const server = new FakeServer().install();
    server.apiaries = [apiary()];
    server.hives = [hive({ parentHive: null, offspring: [] })];
    const app = await renderApp({ path: '/hives/h1' });
    expect(app.text()).not.toContain('Herkunft');
  });
});
