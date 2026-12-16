import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { action, apiary, BUILTIN_PRODUCTS, FakeServer, feedType, hive, stockItem, treatmentProduct } from './test/fake-server';
import { button, click, controls, field, flush, renderApp, submit, type } from './test/helpers';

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

const VARROMED = BUILTIN_PRODUCTS[0]!.id;

/** The open <dialog>; a closed one is not there for a person. */
function dialog(): HTMLDialogElement {
  const d = document.querySelector<HTMLDialogElement>('dialog[open]');
  if (!d) throw new Error('no open dialog');
  return d;
}

/** The text a control points at with aria-describedby. */
function reason(el: Element) {
  const id = el.getAttribute('aria-describedby');
  return id ? id.split(' ').map((x) => document.getElementById(x)?.textContent ?? '').join(' ') : '';
}

/** The labels of a dialog with exactly this text. */
function labels(root: ParentNode, text: string) {
  return [...root.querySelectorAll('label')].filter((l) => l.textContent?.trim() === text);
}

/** The words of the page in both languages. */
const WORDS = {
  de: { edit: 'bearbeiten', amount: 'Menge', dose: 'Menge (optional)', density: 'Dichte in g/ml (optional)', save: 'Speichern' },
  en: { edit: 'Edit', amount: 'Amount', dose: 'Amount (optional)', density: 'Density in g/ml (optional)', save: 'Save' },
} as const;

/** The control that edits the one entry whose name has this word. */
function editOf(root: ParentNode, language: keyof typeof WORDS, word: string) {
  const name = controls(root).find((c) => c.includes(word) && c.includes(WORDS[language].edit));
  if (!name) throw new Error(`no control to edit "${word}"`);
  return button(root, name);
}

describe.each([
  { language: 'de' as const, feeding: '2,5', treatment: '2,5', feedDensity: '1,2345', productDensity: '1,22' },
  { language: 'en' as const, feeding: '2.5', treatment: '2.5', feedDensity: '1.2345', productDensity: '1.22' },
])('quantities in the fields in $language', ({ language, feeding, treatment, feedDensity, productDensity }) => {
  const w = WORDS[language];

  it('a feeding of 2.5 kg and a treatment of 2.5 ml show unrounded; saved unchanged they go back as they were', async () => {
    const server = new FakeServer().install();
    const feedingDetails = {
      type: 'FEEDING',
      feedType: 'Fondant',
      feedTypeId: 'FONDANT',
      amount: 2.5,
      unit: 'kg',
      enteredAmount: 2.5,
      enteredUnit: 'kg',
    };
    const treatmentDetails = {
      type: 'TREATMENT',
      product: 'VarroMed',
      productId: VARROMED,
      quantity: 3,
      unit: 'ml',
      enteredQuantity: 2.5,
      enteredUnit: 'ml',
      lotNumber: 'L1',
    };
    server.apiaries = [apiary()];
    server.hives = [hive()];
    server.actions = [
      action({ id: 'x1', type: 'FEEDING', details: { ...feedingDetails } }),
      action({ id: 'x2', type: 'TREATMENT', details: { ...treatmentDetails } }),
    ];
    const app = await renderApp({ path: '/hives/h1', language });

    await click(editOf(app.container, language, 'Fondant'));
    expect(field(dialog(), w.amount).value).toBe(feeding);
    await submit(dialog(), w.save);
    expect(server.lastBody('PUT', '/api/actions/x1').details).toEqual(feedingDetails);

    await click(editOf(app.container, language, 'VarroMed'));
    expect(field(dialog(), w.dose).value).toBe(treatment);
    await submit(dialog(), w.save);
    // As before: the quantity as stored (entered), never the 3 ml the module rounds it to.
    expect(server.lastBody('PUT', '/api/actions/x2').details).toEqual({ ...treatmentDetails, quantity: 2.5 });
  });

  it('a feed type of density 1.2345 shows it unrounded and sends it back unchanged', async () => {
    const server = new FakeServer().install();
    server.apiaries = [apiary()];
    server.feedTypes = [feedType({ density: 1.2345 })];
    const app = await renderApp({ path: '/feed-types', language });
    await click(editOf(app.container, language, 'Mein Sirup'));
    expect(field(dialog(), w.density).value).toBe(feedDensity);
    await submit(dialog(), w.save);
    expect(server.lastBody('PUT', '/api/users/feed-types/11111111-2222-4333-8444-555555555555')).toMatchObject({ density: 1.2345 });
  });

  it('a treatment product of density 1.22 shows it unrounded and sends it back unchanged', async () => {
    const server = new FakeServer().install();
    server.apiaries = [apiary()];
    const mine = treatmentProduct({ density: 1.22 });
    server.treatmentProducts = [mine];
    const app = await renderApp({ path: '/treatment-products', language });
    await click(editOf(app.container, language, mine.name));
    expect(field(dialog(), w.density).value).toBe(productDensity);
    await submit(dialog(), w.save);
    expect(server.lastBody('PUT', `/api/treatment-products/${mine.id}`)).toMatchObject({ density: 1.22 });
  });
});

describe('hints of the treatment dialog', () => {
  async function newTreatment(server: FakeServer) {
    server.apiaries = [apiary()];
    server.hives = [hive()];
    server.treatmentProducts = [treatmentProduct({ withdrawalPeriodDays: 3 })];
    const app = await renderApp({ path: '/hives/h1' });
    await click(button(app.container, 'Aktion erfassen'));
    const d = dialog();
    await type(field<HTMLSelectElement>(d, 'Art'), 'TREATMENT');
    await flush();
    return d;
  }

  it('"Anderes Mittel" says the withdrawal period is unknown; a product with one does not', async () => {
    const server = new FakeServer().install();
    const d = await newTreatment(server);
    const product = field<HTMLSelectElement>(d, 'Mittel');
    await type(product, '__OTHER__');
    expect(reason(product)).toContain('Wartezeit unbekannt – bitte aus der Packungsbeilage.');
    await type(product, '33333333-2222-4333-8444-555555555555');
    expect(reason(product)).toContain('Wartezeit: 3 Tage');
    expect(reason(product)).not.toContain('Wartezeit unbekannt');
  });

  it('a chosen product without lot says the medicine record misses it; saving works with and without', async () => {
    const server = new FakeServer().install();
    const d = await newTreatment(server);
    const lot = field(d, 'Charge des Mittels (optional)');
    expect(reason(lot)).not.toContain('Ohne Charge des Mittels');
    await type(field<HTMLSelectElement>(d, 'Mittel'), VARROMED);
    expect(reason(lot)).toContain('Ohne Charge des Mittels fehlt sie im Bestandsbuch.');
    await submit(d, 'Speichern');
    expect(server.lastBody('POST', '/api/actions').details).toEqual({ type: 'TREATMENT', product: 'VarroMed', productId: VARROMED, quantity: null, unit: 'ml' });

    const app = document.body;
    await click(button(app, 'Aktion erfassen'));
    const again = dialog();
    await type(field<HTMLSelectElement>(again, 'Art'), 'TREATMENT');
    await type(field<HTMLSelectElement>(again, 'Mittel'), VARROMED);
    await type(field(again, 'Charge des Mittels (optional)'), 'AB12');
    expect(reason(field(again, 'Charge des Mittels (optional)'))).not.toContain('Ohne Charge des Mittels');
    await submit(again, 'Speichern');
    expect(server.lastBody('POST', '/api/actions').details).toMatchObject({ lotNumber: 'AB12' });
  });
});

describe('the stock', () => {
  it('"Vorhandenes Mittel" labels the unit of the item and the one of the minimum apart', async () => {
    const server = new FakeServer().install();
    server.treatmentProducts = [treatmentProduct()];
    const app = await renderApp({ path: '/inventory' });
    await click(button(app.container, 'Posten anlegen'));
    const d = dialog();
    await type(field<HTMLSelectElement>(d, 'Kategorie'), 'TREATMENT');
    await click(field(d, 'Vorhandenes Mittel'));
    expect(labels(d, 'Einheit')).toHaveLength(1);
    expect(labels(d, 'Einheit des Mindestbestands')).toHaveLength(1);
    expect(field<HTMLSelectElement>(d, 'Einheit des Mindestbestands').tagName).toBe('SELECT');
  });

  it('a purchase of 1000000 kg is taken, 1000000,001 kg is too large', async () => {
    const server = new FakeServer().install();
    const powder = stockItem({ id: 'si-g', name: 'Varroxal', unit: 'g', treatmentProductId: BUILTIN_PRODUCTS[1]!.id });
    server.stockItems = [powder];
    const app = await renderApp({ path: '/inventory' });
    await click(button(app.container, 'Buchen für Varroxal'));
    const d = dialog();
    await type(field(d, 'Lieferant'), 'Apotheke');
    await type(field(d, 'Charge des Mittels'), 'AB12');
    await type(field<HTMLSelectElement>(d, 'Einheit'), 'kg');
    await type(field(d, 'Menge'), '1000000,001');
    await submit(d, 'Buchen');
    expect(d.textContent).toContain('Diese Menge ist zu groß.');
    expect(server.sent).toEqual([]);
    await type(field(d, 'Menge'), '1000000');
    await submit(d, 'Buchen');
    expect(server.lastBody('POST', '/api/inventory/items/si-g/movements')).toMatchObject({ type: 'PURCHASE', quantity: 1e9 });
  });
});
