import { act } from 'react';
import { click, flush, question } from './helpers';

/** Picks the option name of the radio question legend (components/choice.tsx). */
export async function choose(root: ParentNode, legend: string, name: string) {
  const label = [...question(root, legend).querySelectorAll('label')].find((l) => l.querySelector('.text-body-large')?.textContent === name);
  if (!label) throw new Error(`no option "${name}" in "${legend}"`);
  await click(label.querySelector('input'));
}

/** The names of the options of a radio question. */
export function options(root: ParentNode, legend: string): string[] {
  return [...question(root, legend).querySelectorAll('label .text-body-large')].map((s) => s.textContent ?? '');
}

/** The checkbox with this label. */
export function checkbox(root: ParentNode, name: string): HTMLInputElement {
  const label = [...root.querySelectorAll('label')].find((l) => l.textContent?.trim() === name && l.querySelector('input[type="checkbox"]'));
  if (!label) throw new Error(`no checkbox "${name}"`);
  return label.querySelector('input')!;
}

/** Lets the timers of focusFirstError and useReturnFocus run. */
export async function settle() {
  await act(async () => {
    await new Promise((r) => setTimeout(r, 0));
  });
  await flush();
}

/** The text of the live region of the page (components/message.tsx). */
export function status(root: ParentNode): string {
  return [...root.querySelectorAll('[role="status"]')].map((s) => s.textContent ?? '').join(' ');
}
