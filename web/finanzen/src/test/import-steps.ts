import { act } from 'react';
import { vi } from 'vitest';
import { PREVIEW_DELAY_MS } from '@/lib/import';
import { centsText } from '@/lib/money';
import { RIGHT_BOOK, RIGHT_READ } from '@/types';
import { FakeServer } from './fake-server';
import { button, click, field, flush, renderApp, type Rendered, type } from './helpers';
import { ImportFake } from './import-fake';
import sample from './kassenbuch-2025.csv?raw';

export { sample };

/** The old categories of the sample and where they go (made up, as the fake server's categories). */
export const SAMPLE_TARGETS: [string, string][] = [
  ['Mitgliedsbeiträge', 'cat:cat-fee'],
  ['Spenden', 'cat:cat-misc'],
  ['Zuschüsse', 'cat:cat-misc'],
  ['Sommerfest Einnahmen', 'cat:cat-bar'],
  ['Miete', 'cat:cat-rent'],
  ['Bürobedarf', 'cat:cat-misc'],
  ['Kontoführung', 'cat:cat-misc'],
  ['Versicherung', 'cat:cat-misc'],
  ['Sommerfest Ausgaben', 'cat:cat-misc'],
  ['Übungsleiter', 'cat:cat-misc'],
  ['Veranstaltungen', 'cat:cat-misc'],
  ['Umbuchung', 'transfer'],
];

/** A text of the file as a label shows it: isolated. */
export const iso = (s: string) => `⁨${s}⁩`;

/** Lets the debounced previews run: the delay, then the promises, a few times over. */
export async function settle(rounds = 3) {
  for (let i = 0; i < rounds; i++) {
    await act(async () => {
      await vi.advanceTimersByTimeAsync(PREVIEW_DELAY_MS);
    });
    await flush();
  }
}

/** The module with finanzen.lesen and finanzen.buchen, the import fake beside it, and fake timers for the previews. */
export function importServer(rights: string[] = [RIGHT_READ, RIGHT_BOOK]): { server: FakeServer; fake: ImportFake } {
  vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
  const server = new FakeServer();
  server.rights = rights;
  return { server, fake: new ImportFake(server) };
}

export async function openImport(year = 2025): Promise<Rendered> {
  const r = await renderApp({ path: `/import?year=${year}` });
  await settle(1);
  return r;
}

/** Chooses a file in the field of step 1 as a person would. */
export async function chooseFile(root: ParentNode, text: string, name = 'kassenbuch-2025.csv', rounds = 3) {
  const input = root.querySelector<HTMLInputElement>('input[type="file"]');
  if (!input) throw new Error('no file field');
  const file = new File([text], name, { type: 'text/csv' });
  Object.defineProperty(input, 'files', { value: [file], configurable: true });
  await act(async () => {
    input.dispatchEvent(new Event('change', { bubbles: true }));
  });
  await flush();
  await settle(rounds);
}

export async function next(root: ParentNode) {
  await click(button(root, 'Weiter'));
  await settle(1);
}

export async function pick(root: ParentNode, label: string, value: string) {
  await type(field<HTMLSelectElement>(root, label), value);
  await settle(1);
}

/** Steps 2 to 4 for the sample: the suggested columns, K1 and B1, the targets and the pattern for line 27. */
export async function mapSample(root: ParentNode) {
  await next(root); // to the columns
  await next(root); // to the accounts
  await pick(root, `Konto für ${iso('Bank')}`, 'acc-bank');
  await pick(root, `Konto für ${iso('Kasse')}`, 'acc-cash');
  await next(root); // to the categories
  for (const [name, target] of SAMPLE_TARGETS) await pick(root, `Ziel für ${iso(name)}`, target);
  await addPattern(root, 1, 'Rücklastschrift', 'cat:cat-misc');
  await settle();
}

export async function addPattern(root: ParentNode, n: number, text: string, target: string) {
  await click(button(root, 'Textmuster hinzufügen'));
  await type(field(root, `Text enthält (Muster ${n})`), text);
  await pick(root, `Ziel für Muster ${n}`, target);
}

/** The line of the preview list with this number. */
export function line(root: ParentNode, n: number): HTMLElement {
  const el = root.querySelector<HTMLElement>(`[data-import-line="${n}"]`);
  if (!el) throw new Error(`no line ${n}`);
  return el;
}

/** Marks line n and gives the marked lines target (step 5). */
export async function markAndAssign(root: ParentNode, lines: number[], target: string) {
  for (const n of lines) await click(line(root, n).querySelector('input[type="checkbox"]'));
  await pick(root, 'Ziel für markierte Zeilen', target);
  await click(button(root, lines.length === 1 ? 'Ziel für 1 Zeile festlegen' : `Ziel für ${lines.length} Zeilen festlegen`));
  await settle();
}

/** Types the balance after of every account of the last preview, plus delta cents on the first. */
export async function typeBalances(root: ParentNode, fake: ImportFake, delta = 0) {
  const accounts = fake.previews.at(-1)!.accounts as { code: string; balance_after_cents: number }[];
  for (const [i, a] of accounts.entries()) await type(field(root, `Endbestand laut Excel für ${a.code}`), centsText(a.balance_after_cents + (i === 0 ? delta : 0), 'de'));
  await settle();
}
