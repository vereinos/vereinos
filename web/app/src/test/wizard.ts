import { click, flush } from './render';

/** The topmost open dialog. */
export const openDialog = () => [...document.querySelectorAll('dialog')].filter((d) => d.open).at(-1);

/**
 * Clicks "Next" in the open assistant for adding a module until its
 * summary with "Add" shows, or until "Next" waits (the tick for addresses).
 */
export async function toSummary() {
  for (let i = 0; i < 3; i++) {
    const next = openDialog()?.querySelector<HTMLElement>('[data-wizard-next]');
    if (!next || next.getAttribute('aria-disabled') === 'true') return;
    await click(next);
    await flush();
  }
}
