/** The largest size the core accepts (termframe.MaxSize). */
export const MAX_SIZE = 500;
/** The scrollbar of xterm 6 lies over the right edge of the rows. */
export const SCROLLBAR_WIDTH = 14;

export interface Size {
  rows: number;
  cols: number;
}

/**
 * How many rows and columns fit into a box of width × height px with
 * character cells of cellWidth × cellHeight px; null while there is
 * nothing to measure (hidden, not laid out).
 */
export function fitSize(width: number, height: number, cellWidth: number, cellHeight: number): Size | null {
  if (!(cellWidth > 0 && cellHeight > 0 && width > 0 && height > 0)) return null;
  const clamp = (n: number) => Math.min(MAX_SIZE, Math.max(1, Math.floor(n)));
  return { rows: clamp(height / cellHeight), cols: clamp((width - SCROLLBAR_WIDTH) / cellWidth) };
}

/**
 * Measures one character cell in font inside parent: the width of a run of
 * characters divided by its length, and its line height rounded up as xterm
 * does.
 */
export function measureCell(parent: HTMLElement, fontFamily: string, fontSize: number): { width: number; height: number } {
  const probe = parent.ownerDocument.createElement('span');
  const run = 'W'.repeat(32);
  probe.textContent = run;
  probe.setAttribute('aria-hidden', 'true');
  // CSSOM, not a style attribute: the CSP allows it.
  Object.assign(probe.style, {
    position: 'absolute',
    visibility: 'hidden',
    whiteSpace: 'pre',
    fontFamily,
    fontSize: `${fontSize}px`,
    lineHeight: 'normal',
  });
  parent.append(probe);
  const box = probe.getBoundingClientRect();
  probe.remove();
  return { width: box.width / run.length, height: Math.ceil(box.height) };
}

/** Calls f at most once per wait ms, with the last arguments. */
export function debounce<A extends unknown[]>(f: (...args: A) => void, wait: number): { (...args: A): void; cancel(): void } {
  let timer: ReturnType<typeof setTimeout> | undefined;
  const run = (...args: A) => {
    clearTimeout(timer);
    timer = setTimeout(() => f(...args), wait);
  };
  run.cancel = () => clearTimeout(timer);
  return run;
}
