// Pages to print and the file for the bank come as Blob from a POST
// (lib/api.ts requestBlob). Neither is stored: the page lives in its
// window, the file only in the download of the user. Every object URL is
// revoked as soon as it has done its job.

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
 * Opens a page to print in a new window. The window is opened at once, in
 * the click (a pop-up blocker would refuse it after the await), without a
 * way back to this page (opener null). It gets the HTML as blob: URL,
 * which is revoked once the page has loaded (or the window is closed, or
 * after 30 s at the latest). A failed load closes the window again. A
 * blocked window ends it before load: the server would log a view
 * (IBAN_SHOWN, pre-notification) of a page nobody gets to see.
 */
export async function openPrintout(load: () => Promise<Blob>): Promise<void> {
  const win = window.open('', '_blank');
  if (!win) throw new PopupBlockedError();
  win.opener = null;
  let page: Blob;
  try {
    page = await load();
  } catch (e) {
    win.close();
    throw e;
  }
  if (win.closed) throw new PopupBlockedError();
  const url = URL.createObjectURL(new Blob([await page.arrayBuffer()], { type: 'text/html;charset=utf-8' }));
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
}

/** Saves blob as file name through a link with download; the object URL is revoked right after the click. */
export function saveFile(blob: Blob, name: string): void {
  const url = URL.createObjectURL(blob);
  const a = document.createElement('a');
  a.href = url;
  a.download = name;
  a.rel = 'noopener';
  a.hidden = true;
  document.body.append(a);
  try {
    a.click();
  } finally {
    a.remove();
    // After the click the browser has the download; a task later the URL goes.
    window.setTimeout(() => URL.revokeObjectURL(url), 0);
  }
}
