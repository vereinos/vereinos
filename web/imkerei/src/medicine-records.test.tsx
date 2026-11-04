import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { database, listCommands } from './lib/queue';
import { recordYears } from './pages/medicine-records';
import { FakeServer } from './test/fake-server';
import { button, click, field, flush, queryButton, renderApp, submit, type } from './test/helpers';
import { setOnline } from './test/setup';
import { RIGHT_PRINT, RIGHT_READ, RIGHT_WRITE } from './types';

// Node without @types/node in this package.
declare const process: { env: Record<string, string | undefined> };
process.env.TZ = 'Europe/Berlin';

const NOW = new Date('2026-11-02T09:00:00.000Z');
beforeEach(() => {
  vi.useFakeTimers({ toFake: ['Date'] });
  vi.setSystemTime(NOW);
});
afterEach(() => {
  vi.useRealTimers();
});

const KEEPER = '/api/users/keeper-profile';
const NAME = 'Anna Imkerin';
const ADDRESS = 'Am Bienenhang 3\n09111 Chemnitz';
const REG = 'DE-14-522-00123';

function server(rights = [RIGHT_READ, RIGHT_WRITE, RIGHT_PRINT]) {
  const s = new FakeServer().install();
  s.me = { ...s.me, rights };
  return s;
}

const yearSelect = (root: ParentNode) => field<HTMLSelectElement>(root, 'Jahr');
const printLink = (root: ParentNode) => button(root, 'Druckansicht öffnen') as HTMLAnchorElement;
const csvLink = (root: ParentNode) => button(root, 'CSV herunterladen') as HTMLAnchorElement;
const years = (root: ParentNode) => [...yearSelect(root).options].map((o) => Number(o.value));

/** The text a control points at with aria-describedby. */
function reason(el: Element) {
  const id = el.getAttribute('aria-describedby');
  return id ? id.split(' ').map((x) => document.getElementById(x)?.textContent ?? '').join(' ') : undefined;
}

function saveButton(root: ParentNode): HTMLButtonElement {
  const b = [...root.querySelectorAll<HTMLButtonElement>('button[type="submit"]')].find((x) => x.textContent?.trim() === 'Speichern');
  if (!b) throw new Error('no submit "Speichern"');
  return b;
}

/** Everything the app keeps in IndexedDB and localStorage, as one string. */
async function stored(): Promise<string> {
  const parts: unknown[] = [];
  const db = await database();
  if (db) {
    for (const name of [...db.objectStoreNames]) {
      const all = await new Promise<unknown[]>((resolve, reject) => {
        const r = db.transaction(name, 'readonly').objectStore(name).getAll();
        r.onsuccess = () => resolve(r.result as unknown[]);
        r.onerror = () => reject(r.error);
      });
      parts.push(all);
    }
  }
  for (let i = 0; i < window.localStorage.length; i++) {
    const key = window.localStorage.key(i)!;
    parts.push(key, window.localStorage.getItem(key));
  }
  return JSON.stringify(parts);
}

describe('recordYears', () => {
  it.each([
    ['the current local year and six before', '2026-06-01T12:00:00Z', [2026, 2025, 2024, 2023, 2022, 2021, 2020]],
    ['already the new year in Berlin, not yet in UTC', '2026-12-31T23:30:00Z', [2027, 2026, 2025, 2024, 2023, 2022, 2021]],
    ['still the old year in Berlin', '2026-12-31T22:30:00Z', [2026, 2025, 2024, 2023, 2022, 2021, 2020]],
    ['never before 2000', '2003-03-01T00:00:00Z', [2003, 2002, 2001, 2000]],
  ])('%s', (_, now, want) => {
    expect(recordYears(new Date(now))).toEqual(want);
  });
});

describe('medicine record page', () => {
  it('links print view and CSV of the chosen year', async () => {
    server();
    const app = await renderApp({ path: '/medicine-records' });
    expect(document.title).toBe('Bestandsbuch über Tierarzneimittel – Imkerei');
    expect(yearSelect(app.container).value).toBe('2026');
    expect(years(app.container)).toEqual([2026, 2025, 2024, 2023, 2022, 2021, 2020]);

    const print = printLink(app.container);
    expect(print.localName).toBe('a');
    expect(print.getAttribute('href')).toBe('/api/inventory/medicine-records/2026/print');
    expect(print.getAttribute('target')).toBe('_blank');
    expect(print.getAttribute('rel')).toContain('noopener');
    const csv = csvLink(app.container);
    expect(csv.getAttribute('href')).toBe('/api/inventory/medicine-records/2026/csv');
    expect(csv.hasAttribute('download')).toBe(true);
    expect(app.text()).toContain('über das Druckmenü des Browsers');

    await type(yearSelect(app.container), '2024');
    expect(printLink(app.container).getAttribute('href')).toBe('/api/inventory/medicine-records/2024/print');
    expect(csvLink(app.container).getAttribute('href')).toBe('/api/inventory/medicine-records/2024/csv');
  });

  it('fetches nothing of the record itself, only the keeper data', async () => {
    const s = server();
    await renderApp({ path: '/medicine-records' });
    expect(s.calls().filter((c) => c.includes('medicine-records'))).toEqual([]);
    expect(s.calls()).toContain(`GET ${KEEPER}`);
  });

  it('takes the local year: shortly after midnight on New Year in Berlin it is 2027', async () => {
    // 2027-01-01T00:30+01:00 on the device, still 2026 in UTC.
    vi.setSystemTime(new Date('2026-12-31T23:30:00.000Z'));
    server();
    const app = await renderApp({ path: '/medicine-records' });
    expect(new Date().getUTCFullYear()).toBe(2026);
    expect(yearSelect(app.container).value).toBe('2027');
    expect(Math.max(...years(app.container))).toBe(2027);
    expect(printLink(app.container).getAttribute('href')).toBe('/api/inventory/medicine-records/2027/print');
  });

  it('says that missing keeper data become lines to fill in', async () => {
    server();
    const app = await renderApp({ path: '/medicine-records' });
    expect(app.text()).toContain('Fehlt etwas, steht im Ausdruck eine Linie zum Ausfüllen von Hand.');
    expect(app.container.querySelector('dl')).toBeNull();
    expect(button(app.container, 'Betriebsdaten bearbeiten').getAttribute('href')).toBe('/medicine-records/keeper-profile');
  });

  it('shows the keeper data, the address on its lines', async () => {
    const s = server();
    s.keeperProfile = { name: NAME, address: ADDRESS, registrationNumber: REG, updatedAt: '2026-10-01T10:00:00.000Z' };
    const app = await renderApp({ path: '/medicine-records' });
    const values = [...app.container.querySelectorAll('dd')];
    expect(values.map((d) => d.textContent)).toEqual([NAME, ADDRESS, REG]);
    expect(values[1]!.className).toContain('whitespace-pre-line');
    expect(app.text()).not.toContain('Fehlt etwas');
  });

  it('marks a single missing value', async () => {
    const s = server();
    s.keeperProfile = { name: NAME, address: null, registrationNumber: null, updatedAt: '2026-10-01T10:00:00.000Z' };
    const app = await renderApp({ path: '/medicine-records' });
    const values = [...app.container.querySelectorAll('dd')].map((d) => d.textContent);
    expect(values[0]).toBe(NAME);
    expect(values[1]).toContain('nicht angegeben');
  });

  it('speaks English', async () => {
    server();
    const app = await renderApp({ path: '/medicine-records', language: 'en' });
    expect(app.text()).toContain('Veterinary medicine record');
    expect(button(app.container, 'Open print view')).toBeTruthy();
    expect(button(app.container, 'Download CSV')).toBeTruthy();
    expect(button(app.container, 'Edit keeper details')).toBeTruthy();
  });
});

describe('keeper data form', () => {
  it('saves name, address on two lines and registration number, then shows them', async () => {
    const s = server();
    const app = await renderApp({ path: '/medicine-records' });
    await click(button(app.container, 'Betriebsdaten bearbeiten'));
    expect(app.path()).toBe('/medicine-records/keeper-profile');
    expect(app.text()).toContain('Bleiben alle leer, werden die Betriebsdaten gelöscht');

    await type(field(app.container, 'Name'), `  ${NAME} `);
    await type(field<HTMLTextAreaElement>(app.container, 'Anschrift'), 'Am Bienenhang 3\r\n09111 Chemnitz\n');
    await type(field(app.container, 'Registriernummer'), REG);
    await submit(app.container, 'Speichern');

    expect(s.sent.filter((x) => x.path === KEEPER)).toHaveLength(1);
    expect(s.lastBody('PUT', KEEPER)).toEqual({ name: NAME, address: ADDRESS, registrationNumber: REG });
    expect(app.path()).toBe('/medicine-records');
    expect([...app.container.querySelectorAll('dd')].map((d) => d.textContent)).toEqual([NAME, ADDRESS, REG]);
  });

  it('starts from the stored data and sends empty fields as null', async () => {
    const s = server();
    s.keeperProfile = { name: NAME, address: ADDRESS, registrationNumber: REG, updatedAt: '2026-10-01T10:00:00.000Z' };
    const app = await renderApp({ path: '/medicine-records/keeper-profile' });
    expect(field(app.container, 'Name').value).toBe(NAME);
    expect(field<HTMLTextAreaElement>(app.container, 'Anschrift').value).toBe(ADDRESS);

    await type(field<HTMLTextAreaElement>(app.container, 'Anschrift'), '  ');
    await type(field(app.container, 'Registriernummer'), '');
    await submit(app.container, 'Speichern');
    expect(s.lastBody('PUT', KEEPER)).toEqual({ name: NAME, address: null, registrationNumber: null });
  });

  it('saves all fields empty, which deletes the data', async () => {
    const s = server();
    s.keeperProfile = { name: NAME, address: ADDRESS, registrationNumber: REG, updatedAt: '2026-10-01T10:00:00.000Z' };
    const app = await renderApp({ path: '/medicine-records/keeper-profile' });
    for (const label of ['Name', 'Registriernummer']) await type(field(app.container, label), '');
    await type(field<HTMLTextAreaElement>(app.container, 'Anschrift'), '');
    await submit(app.container, 'Speichern');
    expect(s.lastBody('PUT', KEEPER)).toEqual({ name: null, address: null, registrationNumber: null });
    expect(app.path()).toBe('/medicine-records');
    expect(app.text()).toContain('Fehlt etwas, steht im Ausdruck eine Linie zum Ausfüllen von Hand.');
  });

  it.each([
    ['a name of 201 characters', 'Name', 'x'.repeat(201), 'Bitte höchstens 200 Zeichen angeben.'],
    ['an address of 501 characters', 'Anschrift', 'x'.repeat(501), 'Bitte höchstens 500 Zeichen angeben.'],
    ['a registration number of 51 characters', 'Registriernummer', '1'.repeat(51), 'Bitte höchstens 50 Zeichen angeben.'],
    ['a tab in the name', 'Name', 'Anna\tImkerin', 'Bitte keine Tabulatoren oder anderen Steuerzeichen verwenden.'],
    ['a C1 control character in the registration number', 'Registriernummer', 'DE\u008514', 'Bitte keine Tabulatoren oder anderen Steuerzeichen verwenden.'],
    ['a tab in the address', 'Anschrift', 'Am Hang\t3', 'Bitte keine Tabulatoren oder anderen Steuerzeichen verwenden.'],
  ])('refuses %s and sends nothing', async (_, label, value, message) => {
    const s = server();
    const app = await renderApp({ path: '/medicine-records/keeper-profile' });
    const el = field<HTMLInputElement | HTMLTextAreaElement>(app.container, label);
    await type(el, value);
    await submit(app.container, 'Speichern');
    expect(app.text()).toContain(message);
    expect(el.getAttribute('aria-invalid')).toBe('true');
    expect(s.sent).toEqual([]);
    expect(app.path()).toBe('/medicine-records/keeper-profile');
  });

  it('counts code points, not UTF-16 units, after trimming', async () => {
    const s = server();
    const app = await renderApp({ path: '/medicine-records/keeper-profile' });
    // 200 bees are 400 UTF-16 units; the spaces around go.
    await type(field(app.container, 'Name'), ` ${'🐝'.repeat(200)}  `);
    await submit(app.container, 'Speichern');
    expect(s.lastBody('PUT', KEEPER)).toEqual({ name: '🐝'.repeat(200), address: null, registrationNumber: null });
  });

  it('shows a 400 of the server without its text and stays', async () => {
    const s = server();
    s.fail[`PUT ${KEEPER}`] = 400;
    const app = await renderApp({ path: '/medicine-records/keeper-profile' });
    await type(field(app.container, 'Name'), NAME);
    await submit(app.container, 'Speichern');
    expect(app.container.querySelector('[role="alert"]')?.textContent).toContain('Die Angaben passen so nicht.');
    expect(app.text()).not.toContain('server text that must not show');
    expect(app.text()).not.toContain(NAME);
    expect(app.path()).toBe('/medicine-records/keeper-profile');
  });

  it('goes back without saving on cancel', async () => {
    const s = server();
    const app = await renderApp({ path: '/medicine-records/keeper-profile' });
    await type(field(app.container, 'Name'), NAME);
    await click(button(app.container, 'Abbrechen'));
    expect(app.path()).toBe('/medicine-records');
    expect(s.sent).toEqual([]);
  });
});

describe('without the right to print', () => {
  it.each(['/medicine-records', '/medicine-records/keeper-profile'])('%s shows no access and asks nothing', async (path) => {
    const s = server([RIGHT_READ, RIGHT_WRITE]);
    const app = await renderApp({ path });
    expect(app.text()).toContain('Keine Berechtigung');
    expect(s.calls().filter((c) => c.includes('keeper-profile'))).toEqual([]);
    expect(queryButton(app.container, 'Druckansicht öffnen')).toBeUndefined();
    expect(app.container.querySelector('form')).toBeNull();
  });

  it.each(['/medicine-records/keeper-profile'])('%s shows no access on a 403 of the server', async (path) => {
    const s = server();
    s.fail[`GET ${KEEPER}`] = 403;
    const app = await renderApp({ path });
    expect(app.text()).toContain('Keine Berechtigung');
    expect(app.container.querySelector('form')).toBeNull();
  });
});

describe('without network', () => {
  it('turns the links into disabled buttons with the reason and loads no keeper data', async () => {
    const s = server();
    s.keeperProfile = { name: NAME, address: ADDRESS, registrationNumber: REG, updatedAt: '2026-10-01T10:00:00.000Z' };
    const app = await renderApp({ path: '/medicine-records' });
    expect(app.text()).toContain(NAME);

    s.fail['*'] = 0;
    setOnline(false);
    await flush();
    for (const link of [printLink(app.container), csvLink(app.container)]) {
      expect(link.hasAttribute('href')).toBe(false);
      expect(link.getAttribute('aria-disabled')).toBe('true');
      expect(reason(link)).toContain('Ohne Netz');
    }
    expect(app.text()).not.toContain(NAME);
    expect(app.text()).toContain('Die Betriebsdaten werden erst mit Netz geladen.');

    // Opened again without network: nothing is asked.
    const before = s.calls().length;
    await app.go('/apiaries');
    await app.go('/medicine-records');
    expect(s.calls().slice(before).filter((c) => c.includes('keeper-profile'))).toEqual([]);
    expect(printLink(app.container).hasAttribute('href')).toBe(false);

    s.fail = {};
    setOnline(true);
    await flush();
    expect(printLink(app.container).getAttribute('href')).toBe('/api/inventory/medicine-records/2026/print');
    expect(app.text()).toContain(NAME);
  });

  it('turns saving off and keeps nothing on the device', async () => {
    const s = server();
    const app = await renderApp({ path: '/medicine-records/keeper-profile' });
    await type(field(app.container, 'Name'), NAME);
    await type(field<HTMLTextAreaElement>(app.container, 'Anschrift'), ADDRESS);

    s.fail['*'] = 0;
    setOnline(false);
    await flush();
    const save = saveButton(app.container);
    expect(save.disabled).toBe(true);
    expect(reason(save)).toBe('Ohne Netz geht Speichern und Löschen nicht.');
    // A submit some other way still sends nothing.
    await submit(app.container, 'Speichern');
    expect(s.sent).toEqual([]);
    expect(await listCommands()).toEqual([]);
    const kept = await stored();
    expect(kept).not.toContain('Imkerin');
    expect(kept).not.toContain('Bienenhang');
  });

  it('opened without network: no form, the reason and the way back', async () => {
    const s = server();
    const app = await renderApp({ path: '/apiaries' });
    s.fail['*'] = 0;
    setOnline(false);
    await flush();
    await app.go('/medicine-records/keeper-profile');
    expect(s.calls().filter((c) => c.includes('keeper-profile'))).toEqual([]);
    expect(app.container.querySelector('form')).toBeNull();
    expect(app.text()).toContain('Ohne Netz lassen sich die Betriebsdaten weder laden noch speichern.');
    await click(button(app.container, 'Zurück zum Bestandsbuch'));
    expect(app.path()).toBe('/medicine-records');
  });
});
