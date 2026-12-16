import { describe, expect, it } from 'vitest';
import { categoryErrors } from './components/category-dialog';
import { errorOf } from './test/book';
import { FakeServer } from './test/fake-server';
import { button, click, field, openDialog, plain, queryButton, renderApp, submit, type, until } from './test/helpers';
import { checkbox, choose, options, settle, status } from './test/setup-ui';
import { RIGHT_SETUP } from './types';

function server() {
  const s = new FakeServer();
  s.rights = [...s.rights, RIGHT_SETUP];
  return s;
}

async function openCategories(language: 'de' | 'en' = 'de') {
  const app = await renderApp({ path: '/categories', language });
  await until(() => app.text().includes(language === 'de' ? 'Mitgliedsbeiträge' : 'Membership fees') && app.text().includes('Sommerfest'));
  return app;
}

const ccPosts = (s: FakeServer) => s.callsTo('POST', '/api/cost-centers');

describe('coming from the setup wizard', () => {
  it('?from=setup leads back to step 3 of the wizard, otherwise no such link', async () => {
    server();
    let app = await openCategories();
    expect(queryButton(app.container, 'Zurück zum Assistenten')).toBeUndefined();
    app = await renderApp({ path: '/categories?from=setup' });
    await until(() => app.text().includes('Sommerfest'));
    expect(button(app.container, 'Zurück zum Assistenten').getAttribute('href')).toBe('/setup?step=3');
  });
});

describe('template', () => {
  it('without one: the four, then "<n> angelegt" and "Weitere Vorlage ergänzen"', async () => {
    const s = server();
    s.settings.template = null;
    const app = await openCategories();
    expect(options(app.container, 'Welche Vorlage passt zum Verein?')).toEqual(['Sportverein', 'Kultur- und Musikverein', 'Förderverein', 'Leer']);
    expect(app.text()).toContain('Nichts wird überschrieben oder gelöscht');
    expect(app.text()).toContain('Keine Kategorien: Du legst alle selbst an.');
    expect(queryButton(app.container, 'Weitere Vorlage ergänzen')).toBeUndefined();
    await submit(app.container, 'Vorlage anwenden');
    expect(app.text()).toContain('Bitte eine Vorlage wählen.');
    expect(s.callsTo('POST', '/api/categories/template')).toEqual([]);
    await choose(app.container, 'Welche Vorlage passt zum Verein?', 'Sportverein');
    await submit(app.container, 'Vorlage anwenden');
    await until(() => status(app.container).includes('2 Kategorien angelegt.'));
    expect(s.callsTo('POST', '/api/categories/template').map((c) => c.body)).toEqual([{ template: 'SPORT' }]);
    await until(() => app.text().includes('Angewandte Vorlage: Sportverein'));
    await click(button(app.container, 'Weitere Vorlage ergänzen'));
    await choose(app.container, 'Welche Vorlage passt zum Verein?', 'Förderverein');
    await submit(app.container, 'Vorlage anwenden');
    await until(() => status(app.container).includes('1 Kategorien angelegt.'));
    await until(() => app.text().includes('Angewandte Vorlage: Förderverein'));
  });
});

describe('categories', () => {
  it('by direction, in the language of the page; deactivated ones only with the filter', async () => {
    server();
    let app = await openCategories();
    const headings = [...app.container.querySelectorAll('h3')].map((h) => h.textContent);
    expect(headings).toEqual(['Einnahmen', 'Ausgaben', 'Einnahmen und Ausgaben']);
    expect(app.text()).toContain('Umsatz § 19 UStG');
    expect(app.text()).not.toContain('Alte Kategorie');
    await click(checkbox(app.container, 'Auch deaktivierte zeigen (1)'));
    expect(app.text()).toContain('Alte Kategorie');
    expect(app.text()).toContain('deaktiviert');
    app = await openCategories('en');
    expect(app.text()).toContain('Drinks sold');
    expect(app.text()).toContain('Hallenmiete');
  });

  it('creating: the marks only for income; key and name are checked; an empty English name is null', async () => {
    const s = server();
    const app = await openCategories();
    const create = button(app.container, 'Kategorie anlegen');
    await click(create);
    const dialog = openDialog();
    await submit(dialog, 'Anlegen');
    await settle();
    expect(errorOf(field(dialog, 'Name'))).toBe('Bitte einen Namen mit 1 bis 60 Zeichen eingeben.');
    expect(errorOf(field(dialog, 'Schlüssel'))).toContain('vorn ein Kleinbuchstabe');
    expect(dialog.textContent).toContain('Bitte wählen: Einnahme, Ausgabe oder beides.');
    expect(errorOf(field(dialog, 'Vorschlag für den Bereich'))).toBe('Bitte einen Bereich wählen.');
    expect(document.activeElement).toBe(field(dialog, 'Name'));
    expect(() => checkbox(dialog, 'Sportliche Veranstaltung (§ 67a AO)')).toThrow();
    await choose(dialog, 'Richtung', 'Einnahme');
    await click(checkbox(dialog, 'Sportliche Veranstaltung (§ 67a AO)'));
    await click(checkbox(dialog, 'Zählt zum Umsatz für die Grenze der Kleinunternehmer (§ 19 UStG)'));
    await choose(dialog, 'Richtung', 'Ausgabe');
    expect(() => checkbox(dialog, 'Sportliche Veranstaltung (§ 67a AO)')).toThrow();
    for (const key of ['K', 'kurs-gebuehren', '1kurs', 'kurs gebühr']) {
      await type(field(dialog, 'Schlüssel'), key);
      await submit(dialog, 'Anlegen');
      expect(errorOf(field(dialog, 'Schlüssel')), key).toContain('vorn ein Kleinbuchstabe');
    }
    await type(field(dialog, 'Schlüssel'), 'Kursgebuehren');
    expect(field(dialog, 'Schlüssel').value).toBe('kursgebuehren');
    await type(field(dialog, 'Name'), '  Kursgebühren  ');
    await type(field(dialog, 'Sachkonto (optional)'), '12');
    await type(field<HTMLSelectElement>(dialog, 'Vorschlag für den Bereich'), 'ZB');
    await submit(dialog, 'Anlegen');
    expect(errorOf(field(dialog, 'Sachkonto (optional)'))).toBe('Bitte 4 bis 8 Ziffern, oder das Feld leer lassen.');
    await type(field(dialog, 'Sachkonto (optional)'), '');
    await submit(dialog, 'Anlegen');
    await until(() => status(app.container).includes('Kategorie Kursgebühren angelegt.'));
    expect(s.callsTo('POST', '/api/categories').map((c) => c.body)).toEqual([
      { key: 'kursgebuehren', name_de: 'Kursgebühren', name_en: null, direction: 'OUT', default_area: 'ZB', taxable_turnover: false, sport_event: false, chart_account: null },
    ]);
    await settle();
    expect(document.activeElement).toBe(create);
  });

  it('income keeps its marks', async () => {
    const s = server();
    const app = await openCategories();
    await click(button(app.container, 'Kategorie anlegen'));
    const dialog = openDialog();
    await type(field(dialog, 'Schlüssel'), 'turnier');
    await type(field(dialog, 'Name'), 'Turnier');
    await type(field(dialog, 'Name auf Englisch (optional)'), 'Tournament');
    await choose(dialog, 'Richtung', 'Einnahme');
    await click(checkbox(dialog, 'Sportliche Veranstaltung (§ 67a AO)'));
    await type(field<HTMLSelectElement>(dialog, 'Vorschlag für den Bereich'), 'ZB');
    await type(field(dialog, 'Sachkonto (optional)'), '8400');
    await submit(dialog, 'Anlegen');
    await until(() => s.callsTo('POST', '/api/categories').length === 1);
    expect(s.callsTo('POST', '/api/categories')[0]!.body).toEqual({
      key: 'turnier',
      name_de: 'Turnier',
      name_en: 'Tournament',
      direction: 'IN',
      default_area: 'ZB',
      taxable_turnover: false,
      sport_event: true,
      chart_account: '8400',
    });
  });

  it('changing keeps key and direction and says it acts on future entries only', async () => {
    const s = server();
    const app = await openCategories();
    await click(button(app.container, 'Kategorie Getränkeverkauf ändern'));
    const dialog = openDialog();
    expect(dialog.textContent).toContain('wirkt nur auf künftige Buchungen');
    expect(() => field(dialog, 'Schlüssel')).toThrow();
    expect(dialog.querySelectorAll('input[type="radio"]')).toHaveLength(0);
    expect(dialog.textContent).toContain('bar');
    expect(checkbox(dialog, 'Zählt zum Umsatz für die Grenze der Kleinunternehmer (§ 19 UStG)').checked).toBe(true);
    await type(field(dialog, 'Name auf Englisch (optional)'), '');
    await click(checkbox(dialog, 'Zählt zum Umsatz für die Grenze der Kleinunternehmer (§ 19 UStG)'));
    await submit(dialog, 'Speichern');
    await until(() => status(app.container).includes('Kategorie Getränkeverkauf gespeichert.'));
    expect(s.callsTo('PATCH', /^\/api\/categories\//).map((c) => [c.path, c.body])).toEqual([['/api/categories/cat-bar', { name_en: null, taxable_turnover: false }]]);
  });

  it('deactivates after a question; it then shows only with the filter', async () => {
    const s = server();
    const app = await openCategories();
    await click(button(app.container, 'Kategorie Hallenmiete ändern'));
    await click(button(openDialog(), 'Deaktivieren'));
    expect(openDialog().textContent).toContain('Kategorie Hallenmiete deaktivieren?');
    await click(button(openDialog(), 'Deaktivieren'));
    await until(() => status(app.container).includes('Kategorie Hallenmiete deaktiviert.'));
    expect(s.callsTo('PATCH', '/api/categories/cat-rent').map((c) => c.body)).toEqual([{ active: false }]);
    await until(() => !app.text().includes('Hallenmiete ändern') && !plain(app.text()).includes('ZweckbetriebHallenmiete'));
    expect(queryButton(app.container, 'Kategorie Hallenmiete ändern')).toBeUndefined();
    await click(checkbox(app.container, 'Auch deaktivierte zeigen (2)'));
    await click(button(app.container, 'Kategorie Hallenmiete ändern'));
    await click(button(openDialog(), 'Wieder aktivieren'));
    await click(button(openDialog(), 'Wieder aktivieren'));
    await until(() => s.callsTo('PATCH', '/api/categories/cat-rent').length === 2);
    expect(s.callsTo('PATCH', '/api/categories/cat-rent')[1]!.body).toEqual({ active: true });
  });

  for (const [code, text] of [
    ['key_exists', 'Diesen Schlüssel hat schon eine Kategorie'],
    ['too_many_categories', 'Es gibt schon 200 Kategorien'],
  ] as const) {
    it(`${code} shows its text`, async () => {
      const s = server();
      s.failNext('POST', /^\/api\/categories$/, 409, code);
      const app = await openCategories();
      await click(button(app.container, 'Kategorie anlegen'));
      const dialog = openDialog();
      await type(field(dialog, 'Schlüssel'), 'fees');
      await type(field(dialog, 'Name'), 'Beiträge');
      await choose(dialog, 'Richtung', 'Einnahme');
      await type(field<HTMLSelectElement>(dialog, 'Vorschlag für den Bereich'), 'IDEELL');
      await submit(dialog, 'Anlegen');
      await until(() => dialog.textContent!.includes(text));
    });
  }
});

describe('cost centres', () => {
  it('the departments come from /api/departments; "keine" sends null', async () => {
    const s = server();
    s.costCenters.push({ id: 'cc-chor', name: 'Chor', department_id: 'dep-chor', active: true });
    const app = await openCategories();
    await until(() => app.text().includes('Abteilung Chor'));
    expect(app.text()).toContain('Vorhaben');
    await click(button(app.container, 'Kostenstelle anlegen'));
    let dialog = openDialog();
    const dep = field<HTMLSelectElement>(dialog, 'Abteilung');
    expect([...dep.options].map((o) => [o.value, o.textContent, o.disabled])).toEqual([
      ['', 'keine (Vorhaben)', false],
      ['dep-ball', 'Fußball', false],
      ['dep-chor', 'Chor (hat schon eine Kostenstelle)', true],
    ]);
    expect(s.callsTo('GET', '/api/departments').length).toBeGreaterThan(0);
    await type(field(dialog, 'Name'), 'Vereinsheim');
    await submit(dialog, 'Anlegen');
    await until(() => status(app.container).includes('Kostenstelle Vereinsheim angelegt.'));
    expect(ccPosts(s).map((c) => c.body)).toEqual([{ name: 'Vereinsheim', department_id: null, active: true }]);
    await click(button(app.container, 'Kostenstelle anlegen'));
    dialog = openDialog();
    await type(field(dialog, 'Name'), 'Fußball');
    await type(field<HTMLSelectElement>(dialog, 'Abteilung'), 'dep-ball');
    await click(checkbox(dialog, 'Aktiv – steht beim Buchen zur Wahl'));
    await submit(dialog, 'Anlegen');
    await until(() => ccPosts(s).length === 2);
    expect(ccPosts(s)[1]!.body).toEqual({ name: 'Fußball', department_id: 'dep-ball', active: false });
  });

  it('without the core only "keine" stays, with a note, and a project still saves', async () => {
    const s = server();
    s.coreDown = true;
    const app = await openCategories();
    await until(() => app.text().includes('VereinOS antwortet gerade nicht, deshalb fehlen die Abteilungen.'));
    await click(button(app.container, 'Kostenstelle anlegen'));
    const dialog = openDialog();
    await until(() => dialog.textContent!.includes('deshalb fehlen die Abteilungen'));
    const dep = field<HTMLSelectElement>(dialog, 'Abteilung');
    expect([...dep.options].map((o) => o.textContent)).toEqual(['keine (Vorhaben)']);
    await type(field(dialog, 'Name'), 'Jugendfreizeit');
    await submit(dialog, 'Anlegen');
    await until(() => status(app.container).includes('Kostenstelle Jugendfreizeit angelegt.'));
    expect(ccPosts(s).map((c) => c.body)).toEqual([{ name: 'Jugendfreizeit', department_id: null, active: true }]);
  });

  it('changing sends only what changed; a department back to none is null', async () => {
    const s = server();
    s.costCenters.push({ id: 'cc-chor', name: 'Chor', department_id: 'dep-chor', active: true });
    const app = await openCategories();
    await click(button(app.container, 'Kostenstelle Chor ändern'));
    const dialog = openDialog();
    await until(() => field<HTMLSelectElement>(dialog, 'Abteilung').value === 'dep-chor');
    expect(() => checkbox(dialog, 'Aktiv – steht beim Buchen zur Wahl')).toThrow();
    await type(field<HTMLSelectElement>(dialog, 'Abteilung'), '');
    await submit(dialog, 'Speichern');
    await until(() => status(app.container).includes('Kostenstelle Chor gespeichert.'));
    expect(s.callsTo('PATCH', /^\/api\/cost-centers\//).map((c) => [c.path, c.body])).toEqual([['/api/cost-centers/cc-chor', { department_id: null }]]);
  });

  for (const [status_, code, text] of [
    [409, 'name_exists', 'Diesen Namen hat schon eine Kostenstelle'],
    [409, 'department_taken', 'Für diese Abteilung gibt es schon eine Kostenstelle.'],
    [422, 'unknown_department', 'Diese Abteilung gibt es im Verein nicht (mehr).'],
    [409, 'too_many_cost_centers', 'Es gibt schon 200 Kostenstellen'],
    [503, 'core_unavailable', 'VereinOS antwortet gerade nicht. Gespeichert ist nichts'],
  ] as const) {
    it(`${code} shows its text`, async () => {
      const s = server();
      s.failNext('POST', /^\/api\/cost-centers$/, status_, code);
      const app = await openCategories();
      await click(button(app.container, 'Kostenstelle anlegen'));
      const dialog = openDialog();
      await until(() => field<HTMLSelectElement>(dialog, 'Abteilung').options.length === 3);
      await type(field(dialog, 'Name'), 'Fußball');
      await type(field<HTMLSelectElement>(dialog, 'Abteilung'), 'dep-ball');
      await submit(dialog, 'Anlegen');
      await until(() => dialog.textContent!.includes(text));
      expect(openDialog()).toBe(dialog);
    });
  }

  it('links its help', async () => {
    server();
    const app = await openCategories();
    const links = [...app.container.querySelectorAll('a')].map((a) => a.getAttribute('href'));
    expect(links).toContain('https://verein.example/hilfe/finanzen-einrichten#kategorien');
    expect(links).toContain('https://verein.example/hilfe/finanzen-einrichten#kostenstellen');
  });
});

describe('the checks of a category', () => {
  it('an area that is none of the four stands at the field', () => {
    const draft = { key: 'fees', nameDe: 'Beiträge', nameEn: '', direction: 'IN' as const, taxable: false, sport: false, chart: '' };
    for (const area of ['', 'XX', 'ideell']) {
      expect(categoryErrors({ ...draft, area: area as never }, true), area).toEqual({ area: 'form.areaMissing' });
    }
    expect(categoryErrors({ ...draft, area: 'IDEELL' }, true)).toEqual({});
  });
});
