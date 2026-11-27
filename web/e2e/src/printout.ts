import type { Page } from '@playwright/test';
import { expect, type Vos } from './check.ts';

/**
 * Clicks, takes the window the click opens (a page to print as blob: URL,
 * web/ui/src/lib/printout.ts) and checks it: no way back to the page
 * (opener null), no subject of an account ("sub-…") in the document, its
 * console and CSP through vos and a screenshot as step. inspect may look
 * at the window before it closes. Returns the text of the page (white
 * space as single spaces).
 */
export async function printWindow(page: Page, vos: Vos, click: () => Promise<void>, step: string, inspect?: (win: Page) => Promise<void>): Promise<string> {
  const popup = page.waitForEvent('popup');
  await click();
  const win = await popup;
  vos.watchWindow(win);
  await win.waitForURL(/^blob:/);
  await win.waitForLoadState('load');
  expect(await win.evaluate(() => window.opener)).toBeNull();
  // The CSP watcher of the context (Vos.watch) runs in the window too, else a violation there would pass unseen.
  expect(await win.evaluate(() => typeof (window as unknown as { __vosCsp?: unknown }).__vosCsp)).toBe('function');
  expect(await win.content(), 'a subject of an account in the printout').not.toContain('sub-');
  // The text as written, not as styled (the mark "Entwurf" is upper case on paper).
  const text = ((await win.locator('body').textContent()) ?? '').replace(/\s+/g, ' ');
  await vos.checkWindow(win, step);
  if (inspect) await inspect(win);
  await win.close();
  return text;
}
