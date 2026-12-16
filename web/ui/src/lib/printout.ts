// A page to print comes as Blob from the server (a receipt, a form, a
// list) and is never stored: it lives in its own window only, and its
// object URL is revoked as soon as it has done its job. Plain browser code
// without knowledge of any module.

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
 * server would log a view or issue a document nobody gets to see. A
 * window the user closed while load ran is no error: what the server did
 * stands, there is just nothing left to show.
 */
export async function openPrintout<T extends { blob: Blob }>(load: () => Promise<T>): Promise<T> {
  // Held here, not looked up in the poll: a test environment may be torn
  // down (global window gone) while the poll still runs.
  const host = window;
  const win = host.open('', '_blank');
  if (!win) throw new PopupBlockedError();
  win.opener = null;
  let page: T;
  try {
    page = await load();
  } catch (e) {
    win.close();
    throw e;
  }
  if (win.closed) return page;
  const url = URL.createObjectURL(new Blob([await page.blob.arrayBuffer()], { type: 'text/html;charset=utf-8' }));
  win.location.href = url;
  const started = Date.now();
  const timer = host.setInterval(() => {
    let loaded = false;
    try {
      loaded = win.location.href === url && win.document.readyState === 'complete';
    } catch {
      loaded = true; // not readable any more: it is gone
    }
    if (loaded || win.closed || Date.now() - started > GIVE_UP_MS) {
      host.clearInterval(timer);
      URL.revokeObjectURL(url);
    }
  }, POLL_MS);
  return page;
}
