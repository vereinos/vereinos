// The CSP of the core is default-src 'self' without 'unsafe-inline', so the
// browser blocks every <style> element. xterm 6.0.0 still inserts three
// (xterm.js issue 4445), each with document.createElement('style') and then
// parent.appendChild(style) on an element of its own:
//   src/browser/Viewport.ts                 scrollbar colours
//   src/browser/renderer/dom/DomRenderer.ts dimensions and theme
// and later changes only their textContent and calls remove() on dispose.
// The shim keeps these elements out of the document and carries their text
// into constructed stylesheets in document.adoptedStyleSheets, which the
// CSP allows. Remove it once xterm uses constructed stylesheets itself.

interface Adopted {
  sheet: CSSStyleSheet;
  observer: MutationObserver;
}

/**
 * Installs the shim for the terminal in scope until the returned function
 * is called; install it before Terminal.open(scope) and remove it after
 * Terminal.dispose(). While it is installed, a <style> created through
 * document.createElement and appended to an element inside scope never
 * reaches the document; every other element is appended as usual.
 */
export function installStyleShim(scope: Element): () => void {
  const doc = scope.ownerDocument;
  const win = doc.defaultView;
  if (!win) return () => {};
  const created = new WeakSet<Node>();
  const adopted = new Map<Node, Adopted>();

  const createElement = doc.createElement;
  const appendChild = win.Node.prototype.appendChild;

  function sync(style: Node, sheet: CSSStyleSheet) {
    sheet.replaceSync(style.textContent ?? '');
  }

  function adopt(style: Node) {
    if (adopted.has(style)) return;
    const sheet = new win!.CSSStyleSheet();
    sync(style, sheet);
    const observer = new win!.MutationObserver(() => sync(style, sheet));
    observer.observe(style, { childList: true, characterData: true, subtree: true });
    adopted.set(style, { sheet, observer });
    doc.adoptedStyleSheets = [...doc.adoptedStyleSheets, sheet];
  }

  // An own property on this document only; the prototype stays untouched.
  doc.createElement = function (this: Document, ...args: Parameters<Document['createElement']>) {
    const el = createElement.apply(this, args);
    if (el.localName === 'style') created.add(el);
    return el;
  } as Document['createElement'];

  // The patch is global for as long as the terminal is open, but it is safe:
  // only <style> elements from the patched createElement that go into scope
  // are diverted, every other appendChild calls the original unchanged.
  // Each shim restores what it found, which is right as long as shims do not
  // overlap; the page shows at most one terminal (one per account, and the
  // old TerminalView unmounts before a reconnect mounts the next).
  win.Node.prototype.appendChild = function <T extends Node>(this: Node, node: T): T {
    if (created.has(node) && scope.contains(this)) {
      adopt(node);
      return node;
    }
    return appendChild.call(this, node) as T;
  };

  return () => {
    win.Node.prototype.appendChild = appendChild;
    delete (doc as { createElement?: unknown }).createElement;
    const sheets = new Set<CSSStyleSheet>();
    for (const { sheet, observer } of adopted.values()) {
      observer.disconnect();
      sheets.add(sheet);
    }
    adopted.clear();
    doc.adoptedStyleSheets = doc.adoptedStyleSheets.filter((s) => !sheets.has(s));
  };
}
