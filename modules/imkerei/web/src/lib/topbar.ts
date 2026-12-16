// Copied from modules/chat/web/src/lib/topbar.ts; loadNav is new here.
/**
 * The shared top bar <vos-topbar> comes as script from the core
 * (sdk/topbar.md). Only an absolute http(s) address of the core counts;
 * anything else (javascript:, a relative path) loads nothing.
 */
export function coreOrigin(coreURL: string): string | null {
  if (!/^https?:\/\//i.test(coreURL)) return null;
  try {
    const u = new URL(coreURL);
    if (u.protocol !== 'http:' && u.protocol !== 'https:') return null;
    if (u.username || u.password || u.search || u.hash) return null;
    return u.origin + u.pathname.replace(/\/+$/, '');
  } catch {
    return null;
  }
}

function loadScript(coreURL: string, file: string, mark: string, doc: Document): boolean {
  const base = coreOrigin(coreURL);
  if (!base) return false;
  if (doc.head.querySelector(`script[${mark}]`)) return true;
  const script = doc.createElement('script');
  script.src = `${base}/sdk/${file}`;
  script.defer = true;
  script.setAttribute(mark, '');
  doc.head.append(script);
  return true;
}

/** Adds <script src="<core>/sdk/topbar.v1.js"> once; false if the address is not usable. */
export function loadTopbar(coreURL: string, doc: Document = document): boolean {
  return loadScript(coreURL, 'topbar.v1.js', 'data-vos-topbar', doc);
}

/** Adds <script src="<core>/sdk/nav.v1.js"> (the module menu, sdk/nav.md) once; false if the address is not usable. */
export function loadNav(coreURL: string, doc: Document = document): boolean {
  return loadScript(coreURL, 'nav.v1.js', 'data-vos-nav', doc);
}
