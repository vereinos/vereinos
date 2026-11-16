import { describe, expect, it } from 'vitest';
import { click, flush, jsonResponse, rightsOnly } from '@/test/render';
import { byText, renderMembersApp, type } from '@/test/members';
import { dept, stubDepartmentsApi, writes } from '@/test/departments';
import { feeNames } from './departments-wizard';

const WIZARD = '/verwaltung/abteilungen/einrichten';

function main(root: HTMLElement) {
  return root.querySelector('main')!;
}

function heading(root: HTMLElement) {
  return main(root).querySelector('h1')?.textContent;
}

async function next(root: HTMLElement) {
  await click(main(root).querySelector('button[type="submit"]'));
  await flush();
}

describe('reminder on the start page of the administration', () => {
  it('shows on an empty club while the assistant is open, and "Not now" hides it', async () => {
    const { mock } = stubDepartmentsApi({ wizard: 'later' });
    const app = await renderMembersApp({ path: '/verwaltung' });
    await flush();
    const card = main(app.container).querySelector('[data-structure-reminder]')!;
    expect(card.querySelector('h2')?.textContent).toBe('Hat euer Verein Abteilungen?');
    expect(card.querySelector('a')?.getAttribute('href')).toBe(WIZARD);
    await click(byText(card, 'button', 'Jetzt nicht'));
    await flush();
    expect(main(app.container).querySelector('[data-structure-reminder]')).toBeNull();
    expect(writes(mock)).toEqual(['PUT /api/v1/departments/wizard {"state":"dismissed"}']);
  });

  it('stays away with departments, after "Not now", or without the right', async () => {
    for (const setup of [
      { departments: [dept(1, 'Fußball')] },
      { wizard: 'dismissed' },
      { wizard: 'done' },
      { rights: rightsOnly('core.members.read') },
    ]) {
      stubDepartmentsApi(setup);
      const app = await renderMembersApp({ path: '/verwaltung' });
      await flush();
      expect(main(app.container).querySelector('[data-structure-reminder]'), JSON.stringify(setup)).toBeNull();
      app.root.unmount();
    }
  });
});

describe('assistant "Set up departments"', () => {
  it('"Later" and "Not now" leave on every step and keep the choice', async () => {
    for (const [button, state] of [
      ['Später', 'later'],
      ['Jetzt nicht', 'dismissed'],
    ] as const) {
      const { mock } = stubDepartmentsApi();
      const app = await renderMembersApp({ path: WIZARD });
      await flush();
      expect(heading(app.container)).toBe('Hat euer Verein Abteilungen?');
      await next(app.container);
      expect(heading(app.container)).toBe('Abteilungen eintragen');
      await click(byText(main(app.container), 'button', button));
      await flush();
      expect(writes(mock)).toEqual([`PUT /api/v1/departments/wizard {"state":"${state}"}`]);
      expect(app.current().pathname).toBe('/verwaltung');
      app.root.unmount();
    }
  });

  it('creates the departments with their fee types and marks the assistant done', async () => {
    const { mock } = stubDepartmentsApi();
    const app = await renderMembersApp({ path: WIZARD });
    await flush();
    await next(app.container);
    // The suggestion takes the empty first row.
    await click(byText(main(app.container), 'button', '„Gesamtverein“ hinzufügen'));
    expect(main(app.container).textContent).not.toContain('Gibt es einen Grundbeitrag für alle?');
    await click(byText(main(app.container), 'button', 'Weitere Abteilung'));
    expect(document.activeElement).toBe(main(app.container).querySelector('input[name="department_2"]'));
    await type(main(app.container).querySelector('input[name="department_2"]'), 'Fußball');
    await next(app.container);
    expect(heading(app.container)).toBe('Beitragsarten');
    const fees = main(app.container).querySelectorAll('input');
    await type(fees[0]!, 'Erwachsene, Familie, erwachsene');
    await next(app.container);
    expect(heading(app.container)).toBe('Zusammenfassung');
    expect(main(app.container).textContent).toContain('Gesamtverein mit Erwachsene, Familie');
    expect(main(app.container).textContent).toContain('Fußball ohne Beitragsart');
    await next(app.container);
    expect(writes(mock).map((w) => w.replace(/[0-9a-f-]{36}/g, 'ID'))).toEqual([
      'POST /api/v1/departments {"name":"Gesamtverein","parent_id":null}',
      'POST /api/v1/departments/ID/fee-types {"name":"Erwachsene"}',
      'POST /api/v1/departments/ID/fee-types {"name":"Familie"}',
      'POST /api/v1/departments {"name":"Fußball","parent_id":null}',
      'PUT /api/v1/departments/wizard {"state":"done"}',
    ]);
    expect(app.current().pathname).toBe('/verwaltung/abteilungen');
    expect(app.text()).toContain('Die Abteilungen sind angelegt.');
  });

  it('checks the names before going on', async () => {
    stubDepartmentsApi();
    const app = await renderMembersApp({ path: WIZARD });
    await flush();
    await next(app.container);
    await next(app.container);
    expect(app.text()).toContain('Trag mindestens eine Abteilung ein.');
    await type(main(app.container).querySelector('input[name="department_1"]'), 'Tennis');
    await click(byText(main(app.container), 'button', 'Weitere Abteilung'));
    await type(main(app.container).querySelector('input[name="department_2"]'), 'tennis');
    await next(app.container);
    expect(heading(app.container)).toBe('Abteilungen eintragen');
    expect(app.text()).toContain('Dieser Name steht schon weiter oben.');
    expect(document.activeElement).toBe(main(app.container).querySelector('input[name="department_2"]'));
  });

  it('says what exists after a failure and creates only the rest on the next try', async () => {
    let refuse = true;
    const { mock } = stubDepartmentsApi({
      fail: (method, path, body) =>
        refuse && method === 'POST' && path === '/api/v1/departments' && body.name === 'Turnen'
          ? jsonResponse({ error: 'invalid', fields: { name: 'invalid_chars' } }, 400)
          : undefined,
    });
    const app = await renderMembersApp({ path: WIZARD });
    await flush();
    await next(app.container);
    await type(main(app.container).querySelector('input[name="department_1"]'), 'Fußball');
    await click(byText(main(app.container), 'button', 'Weitere Abteilung'));
    await type(main(app.container).querySelector('input[name="department_2"]'), 'Turnen');
    await next(app.container);
    await type(main(app.container).querySelectorAll('input')[0]!, 'Kinder');
    await next(app.container);
    await next(app.container);
    expect(app.text()).toContain(
      'Nicht alles wurde angelegt. Schon angelegt: Fußball mit Kinder. Bei Turnen ging es nicht weiter: Enthält unzulässige Zeichen.',
    );
    expect(app.text()).toContain('Fußball mit Kinder (schon angelegt)');
    refuse = false;
    await next(app.container);
    expect(writes(mock).filter((w) => w.startsWith('POST')).map((w) => w.replace(/[0-9a-f-]{36}/g, 'ID'))).toEqual([
      'POST /api/v1/departments {"name":"Fußball","parent_id":null}',
      'POST /api/v1/departments/ID/fee-types {"name":"Kinder"}',
      'POST /api/v1/departments {"name":"Turnen","parent_id":null}',
      'POST /api/v1/departments {"name":"Turnen","parent_id":null}',
    ]);
    expect(app.current().pathname).toBe('/verwaltung/abteilungen');
  });

  it('can skip the fee types', async () => {
    const { mock } = stubDepartmentsApi();
    const app = await renderMembersApp({ path: WIZARD });
    await flush();
    await next(app.container);
    await type(main(app.container).querySelector('input[name="department_1"]'), 'Schach');
    await next(app.container);
    await type(main(app.container).querySelectorAll('input')[0]!, 'Erwachsene');
    await click(byText(main(app.container), 'button', 'Überspringen'));
    expect(main(app.container).textContent).toContain('Schach ohne Beitragsart');
    await next(app.container);
    expect(writes(mock).filter((w) => w.includes('fee-types'))).toEqual([]);
  });
});

describe('feeNames', () => {
  it('splits at commas, trims and keeps each name once', () => {
    expect(feeNames(' Erwachsene,Kinder ,, erwachsene,Familie ')).toEqual(['Erwachsene', 'Kinder', 'Familie']);
    expect(feeNames('')).toEqual([]);
  });
});
