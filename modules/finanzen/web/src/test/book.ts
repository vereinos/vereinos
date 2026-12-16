import { field, flush, renderApp, submit, type, until } from './helpers';

/** The radio of a kind of booking ("Einnahme", "Ausgabe", "Umbuchung"). */
export function kindRadio(root: ParentNode, name: string): HTMLInputElement {
  const label = [...root.querySelectorAll('label')].find((l) => l.textContent?.trim() === name && l.querySelector('input[type="radio"]'));
  if (!label) throw new Error(`no kind "${name}"`);
  return label.querySelector('input')!;
}

/** The area chip of the line with this suffix ("" without split). */
export function chip(root: ParentNode, suffix = ''): HTMLSelectElement {
  return field<HTMLSelectElement>(root, `Bereich:${suffix}`);
}

/** Opens /book and waits for the form. */
export async function openBook(path = '/book') {
  const app = await renderApp({ path });
  await until(() => !!app.container.querySelector('form'));
  return app;
}

/** Fills a single income or expense. */
export async function fillSimple(root: HTMLElement, { amount = '12,50', text = 'Beleg 17', category = 'cat-fee' } = {}) {
  await type(field(root, 'Betrag in Euro'), amount);
  await type(field(root, 'Text'), text);
  if (category) await type(field<HTMLSelectElement>(root, 'Kategorie'), category);
}

/** Presses "Buchen" (or "Entwurf buchen"). */
export async function book(root: HTMLElement, name = 'Buchen') {
  await submit(root, name);
  await flush();
}

/** The error text tied to a control (aria-describedby). */
export function errorOf(el: HTMLElement): string {
  return (el.getAttribute('aria-describedby') ?? '')
    .split(' ')
    .map((id) => document.getElementById(id))
    .filter((e) => e?.id.endsWith('-error'))
    .map((e) => e!.textContent)
    .join(' ');
}
