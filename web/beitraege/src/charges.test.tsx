import { describe, expect, it } from 'vitest';
import { FakeServer } from './test/fake-server';
import { button, click, field, queryButton, renderApp, submit, type, until } from './test/helpers';
import { setWide } from './test/setup';
import { RIGHT_READ, type OpenItem } from './types';

const plain = (s: string) => s.replace(/\s/g, ' ');

function item(i: number, member = 'm-anna'): OpenItem {
  return {
    member,
    fee_type_id: 'ft-erw',
    period: '2027',
    department_id: 'dep-haupt',
    due_on: '2027-01-31',
    charged_cents: 12000,
    paid_cents: i,
    balance_cents: 12000 - i,
    current_charge_id: `c-${i}`,
  };
}

describe('Sollliste', () => {
  it('shows name, fee type, department, period, amounts and due day; unknown members as deleted', async () => {
    const server = new FakeServer();
    server.openItems = [item(2000), { ...item(0, 'm-gone'), fee_type_id: 'ft-tennis', department_id: 'dep-tennis', period: '2027-Q2', due_on: '2027-04-30' }];
    const app = await renderApp({ path: '/?period=2027' });
    await until(() => app.text().includes('Anna Ahorn'));
    const text = plain(app.text());
    expect(text).toContain('Erwachsene · Hauptverein · 2027');
    expect(text).toContain('Soll120,00 €Ist20,00 €Saldo100,00 €Fällig am31.01.2027');
    expect(text).toContain('gelöschtes Mitglied');
    expect(text).toContain('Tennis · Tennis · 2. Quartal 2027');
    expect(server.callsTo('GET', /^\/api\/open-items/)[0]!.path).toBe('/api/open-items?state=all&within=2027');
  });

  it('loads more rows with the cursor', async () => {
    const server = new FakeServer();
    server.openItems = Array.from({ length: 150 }, (_, i) => item(i));
    const app = await renderApp({ path: '/?period=2027' });
    await until(() => app.text().includes('100 Posten geladen, es gibt weitere'));
    expect(app.container.querySelectorAll('li h2')).toHaveLength(100);
    await click(button(app.container, 'Mehr laden'));
    await until(() => app.text().includes('150 Posten'));
    expect(app.container.querySelectorAll('li h2')).toHaveLength(150);
    expect(queryButton(app.container, 'Mehr laden')).toBeUndefined();
    expect(server.callsTo('GET', /^\/api\/open-items/).at(-1)!.path).toBe('/api/open-items?state=all&within=2027&after=100');
  });

  it('filters by period, department, fee type and state', async () => {
    const server = new FakeServer();
    const app = await renderApp({ path: '/?period=2027' });
    await until(() => app.text().includes('Keine Posten für 2027'));
    await type(field<HTMLSelectElement>(app.container, 'Zeitraum'), 'QUARTER');
    await type(field<HTMLSelectElement>(app.container, 'Quartal'), '3');
    await type(field<HTMLSelectElement>(app.container, 'Abteilung'), 'dep-tennis');
    await type(field<HTMLSelectElement>(app.container, 'Beitragsart'), 'ft-tennis');
    await type(field<HTMLSelectElement>(app.container, 'Stand'), 'open');
    await until(() => app.text().includes('Keine Posten für 3. Quartal 2027'));
    expect(server.callsTo('GET', /^\/api\/open-items/).at(-1)!.path).toBe('/api/open-items?state=open&within=2027-Q3&department=dep-tennis&fee_type_id=ft-tennis');
    expect(app.path()).toBe('/?period=2027-Q3&department=dep-tennis&fee_type=ft-tennis&state=open');
  });

  it('is a table on a wide screen', async () => {
    setWide(true);
    const server = new FakeServer();
    server.openItems = [item(0)];
    const app = await renderApp({ path: '/?period=2027' });
    await until(() => app.container.querySelector('table') !== null);
    const heads = [...app.container.querySelectorAll('thead th')].map((th) => th.textContent);
    expect(heads).toEqual(['Name', 'Beitragsart', 'Abteilung', 'Zeitraum', 'Soll', 'Ist', 'Saldo', 'Fällig am', 'Aktionen']);
    expect(app.container.querySelector('tbody th')?.textContent).toBe('Anna Ahorn');
    expect(app.container.querySelector('tbody th a')?.getAttribute('href')).toBe('/item?member=m-anna&fee_type=ft-erw&period=2027');
  });

  it('links its section of the help at the core', async () => {
    new FakeServer();
    const app = await renderApp({ path: '/' });
    await until(() => app.container.querySelector('a[target="_blank"]') !== null);
    expect(app.container.querySelector('a[target="_blank"]')?.getAttribute('href')).toBe('https://verein.example/hilfe/beitraege#sollstellung');
  });

  it('names the filter "Stand" Offene Posten, Guthaben, Alle', async () => {
    new FakeServer();
    const app = await renderApp({ path: '/?period=2027' });
    await until(() => app.text().includes('Keine Posten'));
    expect([...field<HTMLSelectElement>(app.container, 'Stand').options].map((o) => o.textContent)).toEqual(['Offene Posten', 'Guthaben', 'Alle']);
  });

  it('links every row to the page of its item', async () => {
    const server = new FakeServer();
    server.openItems = [item(2000), { ...item(0, 'm-gone'), period: '2027-Q2' }];
    const app = await renderApp({ path: '/?period=2027' });
    await until(() => app.text().includes('Anna Ahorn'));
    const links = [...app.container.querySelectorAll('li h2 a')].map((a) => [a.textContent, a.getAttribute('href')]);
    expect(links).toEqual([
      ['Anna Ahorn', '/item?member=m-anna&fee_type=ft-erw&period=2027'],
      ['gelöschtes Mitglied', '/item?member=m-gone&fee_type=ft-erw&period=2027-Q2'],
    ]);
    await click(app.container.querySelector('li h2 a'));
    await until(() => app.path() === '/item?member=m-anna&fee_type=ft-erw&period=2027');
  });

  it('filters by member with member=', async () => {
    const server = new FakeServer();
    const app = await renderApp({ path: '/?period=2027' });
    await until(() => app.text().includes('Keine Posten'));
    await type(field(app.container, 'Mitglied suchen'), 'Birke');
    await type(field<HTMLSelectElement>(app.container, 'Mitglied'), 'm-bernd');
    await until(() => server.callsTo('GET', /member=m-bernd/).length > 0);
    expect(server.callsTo('GET', /^\/api\/open-items/).at(-1)!.path).toBe('/api/open-items?state=all&within=2027&member=m-bernd');
    expect(app.path()).toBe('/?period=2027&member=m-bernd');
  });

  it('a quick button opens the payment dialog, only on an open row', async () => {
    const server = new FakeServer();
    server.openItems = [item(2000), { ...item(12000, 'm-bernd') }, { ...item(14000, 'm-clara'), balance_cents: -2000 }];
    const app = await renderApp({ path: '/?period=2027' });
    await until(() => app.text().includes('Clara Ceder'));
    const quick = [...app.container.querySelectorAll('button')].filter((b) => b.textContent === 'Zahlung erfassen');
    expect(quick.map((b) => b.getAttribute('aria-label'))).toEqual(['Zahlung erfassen für Anna Ahorn, Erwachsene 2027']);
    await click(quick[0]);
    const d = app.container.querySelector('dialog[open]')!;
    expect(field(d, 'Betrag in Euro').value).toBe('100,00');
    await submit(d, 'Weiter');
    await click(button(app.container.querySelector('dialog[open]')!, 'Erfassen'));
    await until(() => server.callsTo('POST', '/api/payments').length === 1);
    expect(server.callsTo('POST', '/api/payments')[0]!.body).toMatchObject({ charge_id: 'c-2000', amount_cents: 10000, paid_on: '2026-11-23', method: 'TRANSFER', note: null });
  });

  it('with only beitraege.lesen has no quick button and no actions column', async () => {
    setWide(true);
    const server = new FakeServer();
    server.rights = [RIGHT_READ];
    server.openItems = [item(2000)];
    const app = await renderApp({ path: '/?period=2027' });
    await until(() => app.container.querySelector('table') !== null);
    expect(queryButton(app.container, 'Zahlung erfassen')).toBeUndefined();
    expect([...app.container.querySelectorAll('thead th')].map((th) => th.textContent)).not.toContain('Aktionen');
    expect(app.container.querySelector('tbody th a')?.getAttribute('href')).toBe('/item?member=m-anna&fee_type=ft-erw&period=2027');
  });
});
