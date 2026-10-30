// Copied from web/chat/src/lib/topbar.ts.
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

const MARK = 'data-vos-topbar';

/** Adds <script src="<core>/sdk/topbar.v1.js"> once; false if the address is not usable. */
export function loadTopbar(coreURL: string, doc: Document = document): boolean {
  const base = coreOrigin(coreURL);
  if (!base) return false;
  if (doc.head.querySelector(`script[${MARK}]`)) return true;
  const script = doc.createElement('script');
  script.src = `${base}/sdk/topbar.v1.js`;
  script.defer = true;
  script.setAttribute(MARK, '');
  doc.head.append(script);
  return true;
}
