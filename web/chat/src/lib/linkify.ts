/** A piece of a message: plain text, or a link to an http(s) address. */
export type Part = { kind: 'text'; text: string } | { kind: 'link'; text: string; href: string };

// Only http and https become links; anything else (javascript:, data:,
// mailto: …) stays text.
const CANDIDATE = /\bhttps?:\/\/[^\s<>"'`]+/gi;
const TRAILING = /[.,;:!?'"»“”)\]}]+$/;

function trimTrailing(url: string): string {
  let out = url.replace(TRAILING, '');
  // Keep a closing bracket that belongs to the address, e.g. Wikipedia links.
  const rest = url.slice(out.length);
  for (const ch of rest) {
    const open = { ')': '(', ']': '[', '}': '{' }[ch];
    if (!open) break;
    const opens = out.split(open).length - 1;
    const closes = out.split(ch).length - 1;
    if (opens <= closes) break;
    out += ch;
  }
  return out;
}

function safeHref(url: string): string | null {
  try {
    const u = new URL(url);
    return u.protocol === 'http:' || u.protocol === 'https:' ? u.href : null;
  } catch {
    return null;
  }
}

/** Splits text into text and links. Never HTML: the parts are rendered as text nodes. */
export function linkify(text: string): Part[] {
  const parts: Part[] = [];
  let last = 0;
  for (const match of text.matchAll(CANDIDATE)) {
    const url = trimTrailing(match[0]);
    const href = safeHref(url);
    if (!href) continue;
    const start = match.index;
    if (start > last) parts.push({ kind: 'text', text: text.slice(last, start) });
    parts.push({ kind: 'link', text: url, href });
    last = start + url.length;
  }
  if (last < text.length) parts.push({ kind: 'text', text: text.slice(last) });
  return parts;
}
