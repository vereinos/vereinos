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

/** A frame of a wide table (div.wide) of a page to print, as printWidth measured it. */
export interface WideFrame {
  /** Its aria-label. */
  label: string;
  scroll: number;
  width: number;
  /** Whether the hint of its section (p.wide-hint) is visible. */
  hint: boolean;
  /** Whether the last head cell lies fully inside the frame and the window after scrolling the frame to its end. */
  lastInView: boolean;
  /** The lines of the first cell of the first row of the body. */
  firstLines: number;
}

/** What printWidth measured: the document, every frame and the cells td.num that wrap. */
export interface PrintWidth {
  scroll: number;
  width: number;
  frames: WideFrame[];
  /** All tables in order, each named by the heading before it: width and lines of the first cell of the body. */
  tables: { name: string; width: number; firstLines: number }[];
  /** Cells td.num with more than one line, as their text. */
  wrapped: string[];
}

/**
 * Measures win as it is now: scrollWidth and clientWidth of the document,
 * every frame of a wide table (scrolled to its end and back), the widths
 * of all tables and the amounts that wrap.
 */
export async function printWidth(win: Page): Promise<PrintWidth> {
  return win.evaluate(() => {
    const lines = (el: Element): number => {
      const r = document.createRange();
      r.selectNodeContents(el);
      return new Set([...r.getClientRects()].filter((x) => x.width > 0).map((x) => Math.round(x.top))).size;
    };
    const doc = document.documentElement;
    const frames = [...document.querySelectorAll<HTMLElement>('.wide')].map((el) => {
      const hintEl = el.closest('section')?.querySelector('.wide-hint');
      const first = el.querySelector('tbody tr td, tbody tr th');
      const heads = el.querySelectorAll('thead th');
      const last = heads[heads.length - 1];
      el.scrollLeft = el.scrollWidth;
      const box = el.getBoundingClientRect();
      const end = last?.getBoundingClientRect();
      const lastInView = !!end && end.left >= box.left - 0.5 && end.right <= box.right + 0.5 && end.right <= doc.clientWidth + 0.5;
      el.scrollLeft = 0;
      return {
        label: el.getAttribute('aria-label') ?? '',
        scroll: el.scrollWidth,
        width: el.clientWidth,
        hint: !!hintEl && getComputedStyle(hintEl).display !== 'none' && (hintEl as HTMLElement).offsetHeight > 0,
        lastInView,
        firstLines: first ? lines(first) : 0,
      };
    });
    const tables = [...document.querySelectorAll('table')].map((tb) => {
      let h: Element | null = tb.closest('.wide') ?? tb;
      while (h && !/^H[1-3]$/.test(h.tagName)) h = h.previousElementSibling;
      const first = tb.querySelector('tbody tr td, tbody tr th');
      return { name: h?.textContent ?? '', width: Math.round(tb.getBoundingClientRect().width), firstLines: first ? lines(first) : 0 };
    });
    const wrapped = [...document.querySelectorAll('td.num')].filter((td) => lines(td) > 1).map((td) => td.textContent ?? '');
    return { scroll: doc.scrollWidth, width: doc.clientWidth, frames, tables, wrapped };
  });
}
