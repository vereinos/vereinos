// Pages to print come as Blob from a POST (lib/api.ts requestBlob) and
// are never stored: the page lives in its window only. Every object URL is
// revoked as soon as it has done its job. openPrintout and
// PopupBlockedError are copied from web/beitraege (no shared package yet).

/** The bytes of a file as base64, without a data: URL or a copy outside this page. */
export async function base64Of(file: Blob): Promise<string> {
  const bytes = new Uint8Array(await file.arrayBuffer());
  let binary = '';
  const chunk = 0x8000;
  for (let i = 0; i < bytes.length; i += chunk) binary += String.fromCharCode(...bytes.subarray(i, i + chunk));
  return btoa(binary);
}

/** The window of a page to print could not be opened (blocked pop-up). */
export class PopupBlockedError extends Error {
  constructor() {
    super('popup blocked');
  }
}

// The window gives no load event for the blob: page: its document is
// replaced by the navigation, so a listener set before would be lost.
// Hence a short poll, ended by the load, the closing or GIVE_UP_MS.
const POLL_MS = 250;
const GIVE_UP_MS = 30_000;

/**
 * Opens a page to print in a new window and returns what load gave. The
 * window is opened at once, in the click (a pop-up blocker would refuse
 * it after the await), without a way back to this page (opener null). It
 * gets the HTML as blob: URL, which is revoked once the page has loaded
 * (or the window is closed, or after 30 s at the latest). A failed load
 * closes the window again. A blocked window ends it before load: the
 * server would log a view (ADDRESS_SHOWN) or issue a receipt
 * (RECEIPT_ISSUED) of a page nobody gets to see.
 */
export async function openPrintout<T extends { blob: Blob }>(load: () => Promise<T>): Promise<T> {
  const win = window.open('', '_blank');
  if (!win) throw new PopupBlockedError();
  win.opener = null;
  let page: T;
  try {
    page = await load();
  } catch (e) {
    win.close();
    throw e;
  }
  // Closed by hand meanwhile: what the server did stands (an issued
  // receipt has its number), there is just nothing left to show.
  if (win.closed) return page;
  const url = URL.createObjectURL(new Blob([await page.blob.arrayBuffer()], { type: 'text/html;charset=utf-8' }));
  win.location.href = url;
  const started = Date.now();
  const timer = window.setInterval(() => {
    let loaded = false;
    try {
      loaded = win.location.href === url && win.document.readyState === 'complete';
    } catch {
      loaded = true; // not readable any more: it is gone
    }
    if (loaded || win.closed || Date.now() - started > GIVE_UP_MS) {
      window.clearInterval(timer);
      URL.revokeObjectURL(url);
    }
  }, POLL_MS);
  return page;
}
