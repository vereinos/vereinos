import { GROUPS_EVENT } from './data';
import { languageOf, type Language, translate } from './i18n';
import { isNavIcon, navIcon, type NavIcon } from './nav-icons';
import { NAV_BAR_INSET, NAV_RAIL_WIDTH, NAV_STYLES } from './nav-styles';
import { SHEET_BELOW } from './sizes';

/** Event fired on a plain click of an entry; cancel it to navigate yourself. */
export const NAVIGATE_EVENT = 'vos-nav-navigate';

/** Variables on <html> the page pads its body with (sdk/nav.md). */
export const INSET_LEFT = '--vos-nav-inset-left';
export const INSET_BOTTOM = '--vos-nav-inset-bottom';

/** Most destinations the bar shows; with more, the last place is "More". */
export const MAX_DESTINATIONS = 5;

const MORE_ID = 'vos-nav-more';
const MORE_TITLE_ID = 'vos-nav-more-title';

/** One link of the menu: read from a child <a>, or a page of the menu group. */
export interface NavEntry {
  href: string;
  label: string;
  icon: NavIcon | undefined;
  current: boolean;
  /** A page of the group on another host: the browser follows it, no vos-nav-navigate. */
  foreign?: boolean;
}

function el<K extends keyof HTMLElementTagNameMap>(
  tag: K,
  attrs: Record<string, string | undefined> = {},
  ...children: (Node | string)[]
): HTMLElementTagNameMap[K] {
  const e = document.createElement(tag);
  for (const [k, v] of Object.entries(attrs)) {
    if (v !== undefined) e.setAttribute(k, v);
  }
  e.append(...children);
  return e;
}

/** An absolute http(s) URL of the page's own origin, else undefined. */
export function sameOriginHref(raw: string | null): string | undefined {
  if (raw === null || raw.trim() === '') return undefined;
  try {
    const u = new URL(raw, document.baseURI);
    if (u.protocol !== 'http:' && u.protocol !== 'https:') return undefined;
    return u.origin === window.location.origin ? u.href : undefined;
  } catch {
    return undefined;
  }
}

/** The entries of the element: its child links with a valid address and a label, in order. */
export function readEntries(host: Element): NavEntry[] {
  const out: NavEntry[] = [];
  for (const child of host.children) {
    if (child.localName !== 'a') continue;
    const href = sameOriginHref(child.getAttribute('href'));
    const label = (child.textContent ?? '').replace(/\s+/g, ' ').trim();
    if (!href || !label) continue;
    const icon = child.getAttribute('icon');
    const current = child.getAttribute('aria-current');
    out.push({ href, label, icon: isNavIcon(icon) ? icon : undefined, current: current !== null && current !== 'false' });
  }
  return out;
}

function isRecord(v: unknown): v is Record<string, unknown> {
  return typeof v === 'object' && v !== null && !Array.isArray(v);
}

/** Where the menu is: protocol and origin of the page. */
type Page = Pick<Location, 'protocol' | 'origin'>;

/**
 * An absolute address of a group page, else undefined: https, or http on a
 * page that is http itself (the test core); other hosts allowed.
 */
export function groupHref(raw: unknown, page: Page = window.location): string | undefined {
  if (typeof raw !== 'string') return undefined;
  try {
    const u = new URL(raw);
    const ok = u.protocol === 'https:' || (u.protocol === 'http:' && page.protocol === 'http:');
    return ok ? u.href : undefined;
  } catch {
    return undefined;
  }
}

/**
 * The pages of the group id in groups (detail.groups of vos-topbar-groups,
 * or the property groups of <vos-topbar>), labelled in lang. Anything that
 * does not fit is left out.
 */
export function groupEntries(groups: unknown, id: string, lang: Language, page: Page = window.location): NavEntry[] {
  const group = Array.isArray(groups) ? groups.find((g) => isRecord(g) && g.id === id) : undefined;
  const out: NavEntry[] = [];
  for (const p of isRecord(group) && Array.isArray(group.pages) ? group.pages : []) {
    if (!isRecord(p) || !isRecord(p.label)) continue;
    const href = groupHref(p.url, page);
    const texts = p.label;
    const raw = [texts[lang], texts.en, texts.de].find((t) => typeof t === 'string' && t.trim() !== '');
    const label = typeof raw === 'string' ? raw.replace(/\s+/g, ' ').trim() : '';
    if (!href || !label || out.some((e) => e.href === href)) continue;
    const icon = typeof p.icon === 'string' && isNavIcon(p.icon) ? p.icon : undefined;
    out.push({ href, label, icon, current: false, foreign: new URL(href).origin !== page.origin });
  }
  return out;
}

/**
 * The entries of the menu: the pages of the group first, then the own
 * children. A child with the address of a group page gives way to it and
 * hands on its aria-current.
 */
export function mergeEntries(group: NavEntry[], own: NavEntry[]): NavEntry[] {
  const pages = group.map((e) => ({ ...e }));
  const rest: NavEntry[] = [];
  for (const e of own) {
    const page = pages.find((p) => p.href === e.href);
    if (!page) rest.push(e);
    else if (e.current) page.current = true;
  }
  return [...pages, ...rest];
}

/** The name of the group id in groups, labelled in lang; empty when the group is missing. */
export function groupName(groups: unknown, id: string, lang: Language): string {
  const group = Array.isArray(groups) ? groups.find((g) => isRecord(g) && g.id === id) : undefined;
  if (!isRecord(group) || !isRecord(group.name)) return '';
  const texts = group.name;
  const raw = [texts[lang], texts.en, texts.de].find((t) => typeof t === 'string' && t.trim() !== '');
  return typeof raw === 'string' ? raw.replace(/\s+/g, ' ').trim() : '';
}

/** Whether path lies at or below base, segment by segment ("/a" covers "/a/b", not "/ab"). */
function covers(base: string, path: string): boolean {
  if (base === path) return true;
  return path.startsWith(base.endsWith('/') ? base : `${base}/`);
}

/**
 * The index of the group page the window is on: same origin, the longest
 * path that covers the window's path; -1 if none does.
 */
export function currentPage(pages: NavEntry[], loc: Pick<Location, 'origin' | 'pathname'> = window.location): number {
  let best = -1;
  let length = -1;
  pages.forEach((p, i) => {
    const u = new URL(p.href);
    if (u.origin === loc.origin && covers(u.pathname, loc.pathname) && u.pathname.length > length) {
      best = i;
      length = u.pathname.length;
    }
  });
  return best;
}

/** Whether the click is one the page may take over: left button, no modifier key. */
function plainClick(e: MouseEvent): boolean {
  return e.button === 0 && !e.ctrlKey && !e.metaKey && !e.shiftKey && !e.altKey && !e.defaultPrevented;
}

function adoptStyles(root: ShadowRoot) {
  // Constructed style sheets: allowed by a CSP without 'unsafe-inline'.
  try {
    const sheet = new CSSStyleSheet();
    sheet.replaceSync(NAV_STYLES);
    root.adoptedStyleSheets = [sheet];
    return;
  } catch {
    // Older engines (and jsdom): a <style> element.
  }
  root.append(el('style', {}, NAV_STYLES));
}

function mediaQuery(): MediaQueryList | undefined {
  try {
    return typeof matchMedia === 'function' ? matchMedia(`(min-width: ${SHEET_BELOW}px)`) : undefined;
  } catch {
    return undefined;
  }
}

/**
 * <vos-nav>: the menu of a module (sdk/nav.md). The module puts its links
 * in as child <a href icon aria-current>; the element shows them as an M3
 * navigation bar below 600 px and as a navigation rail from 600 px on.
 * It reads no data, sends nothing and stores nothing.
 */
export class VosNav extends HTMLElement {
  static observedAttributes = ['label', 'lang', 'group'];

  private readonly root: ShadowRoot;
  private readonly content: HTMLElement;
  private moreOpen = false;
  private listening = false;
  private childObserver: MutationObserver | undefined;
  private langObserver: MutationObserver | undefined;
  private media: MediaQueryList | undefined;
  /** The menu groups of the top bar, as it last reported them. */
  private groups: unknown;

  constructor() {
    super();
    this.root = this.attachShadow({ mode: 'open' });
    adoptStyles(this.root);
    this.content = el('div');
    this.root.append(this.content);
  }

  connectedCallback() {
    // The bar may have loaded before this element was defined: its
    // property groups holds what the event carried. Without it, keep what
    // an earlier event brought.
    const bar = document.querySelector('vos-topbar') as { groups?: unknown } | null;
    if (bar && bar.groups !== undefined) this.groups = bar.groups;
    document.addEventListener(GROUPS_EVENT, this.onGroups);
    if (typeof MutationObserver === 'function') {
      // Attributes count only on the entries themselves; text and children
      // anywhere below them still change a label.
      this.childObserver = new MutationObserver((records) => {
        if (records.some((r) => r.type !== 'attributes' || r.target.parentNode === this)) this.render();
      });
      this.childObserver.observe(this, {
        childList: true,
        subtree: true,
        characterData: true,
        attributes: true,
        attributeFilter: ['href', 'icon', 'aria-current'],
      });
      this.langObserver = new MutationObserver(() => this.render());
      this.langObserver.observe(document.documentElement, { attributes: true, attributeFilter: ['lang'] });
    }
    this.media = mediaQuery();
    this.media?.addEventListener?.('change', this.onMedia);
    this.render();
  }

  disconnectedCallback() {
    document.removeEventListener(GROUPS_EVENT, this.onGroups);
    this.listenToDocument(false);
    this.childObserver?.disconnect();
    this.langObserver?.disconnect();
    this.media?.removeEventListener?.('change', this.onMedia);
    this.media = undefined;
    const style = document.documentElement.style;
    style.removeProperty(INSET_LEFT);
    style.removeProperty(INSET_BOTTOM);
  }

  attributeChangedCallback(_name: string, old: string | null, value: string | null) {
    if (old !== value && this.isConnected) this.render();
  }

  private readonly onMedia = () => this.render();

  private readonly onGroups = (e: Event) => {
    this.groups = (e as CustomEvent<{ groups?: unknown } | null>).detail?.groups;
    if (this.hasAttribute('group')) this.render();
  };

  /** The document-wide listeners exist only while this element's "More" is open. */
  private listenToDocument(on: boolean) {
    if (on === this.listening) return;
    this.listening = on;
    if (on) {
      document.addEventListener('keydown', this.onDocumentKey);
      document.addEventListener('pointerdown', this.onDocumentPointer);
    } else {
      document.removeEventListener('keydown', this.onDocumentKey);
      document.removeEventListener('pointerdown', this.onDocumentPointer);
    }
  }

  private readonly onDocumentKey = (e: KeyboardEvent) => {
    if (e.key === 'Escape' && this.moreOpen) this.closeMore(true);
  };

  private readonly onDocumentPointer = (e: PointerEvent) => {
    if (!this.moreOpen) return;
    const path = e.composedPath();
    const inside = (sel: string) => {
      const n = this.root.querySelector(sel);
      return !!n && path.includes(n);
    };
    if (!inside('.panel') && !inside('.more')) this.closeMore(false);
  };

  private wide(): boolean {
    return this.media?.matches ?? true;
  }

  private render() {
    if (!this.isConnected) return;
    const lang = languageOf(this);
    const group = this.getAttribute('group');
    const own = readEntries(this);
    const pages = group ? groupEntries(this.groups, group, lang) : [];
    const entries = pages.length > 0 ? mergeEntries(pages, own) : own;
    // Without a current entry from the module, the group page of this
    // address is current: a module of the group need not mark it itself.
    if (pages.length > 0 && !entries.some((e) => e.current)) {
      const i = currentPage(entries.slice(0, pages.length));
      if (i >= 0) entries[i] = { ...entries[i]!, current: true };
    }
    const title = pages.length > 0 && group ? groupName(this.groups, group, lang) : '';
    const wide = this.wide();
    this.setInsets(entries.length > 0, wide);
    const focused = (this.root.activeElement as HTMLElement | null)?.dataset.focus;

    if (entries.length === 0) {
      this.moreOpen = false;
      this.listenToDocument(false);
      this.content.replaceChildren();
      return;
    }
    const overflow = entries.length > MAX_DESTINATIONS;
    const shown = overflow ? entries.slice(0, MAX_DESTINATIONS - 1) : entries;
    const rest = overflow ? entries.slice(MAX_DESTINATIONS - 1) : [];
    if (!overflow) this.moreOpen = false;
    this.listenToDocument(this.moreOpen);

    const items = el('ul', { class: 'items', role: 'list' });
    shown.forEach((e, i) => items.append(el('li', {}, this.link(e, 'item', `item:${i}`))));
    if (overflow) items.append(el('li', {}, this.moreButton(lang, rest.some((e) => e.current))));
    // The menu of a group is named after it; the rail shows the name above
    // the entries, the bar has no room for it.
    const label = title || this.getAttribute('label')?.trim() || translate(lang, 'navLabel');
    const nav = el('nav', { class: 'nav', 'aria-label': label, 'data-layout': wide ? 'rail' : 'bar', part: 'nav' });
    if (title && wide) nav.append(el('div', { class: 'group-title', 'aria-hidden': 'true' }, title));
    nav.append(items);

    const parts: Node[] = [nav];
    if (overflow) parts.push(...this.morePanel(lang, rest, wide));
    this.content.replaceChildren(...parts);

    if (focused) {
      for (const n of this.root.querySelectorAll<HTMLElement>('[data-focus]')) {
        if (n.dataset.focus === focused) n.focus();
      }
    }
  }

  private setInsets(any: boolean, wide: boolean) {
    const style = document.documentElement.style;
    style.setProperty(INSET_LEFT, any && wide ? `${NAV_RAIL_WIDTH}px` : '0px');
    style.setProperty(INSET_BOTTOM, any && !wide ? NAV_BAR_INSET : '0px');
  }

  private symbol(e: NavEntry): Node {
    if (e.icon) return navIcon(e.icon);
    return el('span', { class: 'letter' }, (Array.from(e.label)[0] ?? '').toLocaleUpperCase());
  }

  private link(e: NavEntry, cls: string, focus: string): HTMLAnchorElement {
    const a = el(
      'a',
      { class: cls, href: e.href, 'aria-current': e.current ? 'page' : undefined, 'data-focus': focus },
      el('span', { class: 'indicator', 'aria-hidden': 'true' }, this.symbol(e)),
      el('span', { class: 'label' }, e.label),
    );
    if (!e.foreign) a.addEventListener('click', (ev) => this.onLinkClick(ev, e.href));
    return a;
  }

  private onLinkClick(ev: MouseEvent, href: string) {
    if (!plainClick(ev)) return;
    const nav = new CustomEvent(NAVIGATE_EVENT, { bubbles: true, composed: true, cancelable: true, detail: { href } });
    if (this.dispatchEvent(nav)) return;
    ev.preventDefault();
    if (this.moreOpen) this.closeMore(false);
  }

  private moreButton(lang: Language, active: boolean): HTMLButtonElement {
    const b = el(
      'button',
      {
        type: 'button',
        class: 'item more',
        'aria-haspopup': 'dialog',
        'aria-expanded': String(this.moreOpen),
        // No aria-controls next to aria-haspopup, as in the top bar.
        'data-active': active ? 'true' : undefined,
        'data-focus': 'more',
      },
      el('span', { class: 'indicator', 'aria-hidden': 'true' }, navIcon('more')),
      el('span', { class: 'label' }, translate(lang, 'navMore')),
    );
    b.addEventListener('click', () => (this.moreOpen ? this.closeMore(false) : this.openMore()));
    // Enter and Space open the list and focus its first link; the click
    // that would follow is cancelled, so it does not close it again.
    b.addEventListener('keydown', (e) => {
      if (e.key !== 'Enter' && e.key !== ' ') return;
      e.preventDefault();
      if (this.moreOpen) this.closeMore(true);
      else this.openMore();
    });
    b.addEventListener('keyup', (e) => {
      if (e.key === ' ') e.preventDefault();
    });
    return b;
  }

  private morePanel(lang: Language, rest: NavEntry[], wide: boolean): Node[] {
    const sheet = this.moreOpen && !wide;
    const rows = el('ul', { class: 'rows', role: 'list' });
    rest.forEach((e, i) => rows.append(el('li', {}, this.link(e, 'row', `row:${i}`))));
    rows.addEventListener('keydown', (e) => this.onRowKey(e));
    const close = el('button', { type: 'button', class: 'close', 'data-focus': 'close' }, translate(lang, 'navClose'));
    close.addEventListener('click', () => this.closeMore(true));
    const panel = el(
      'div',
      {
        id: MORE_ID,
        class: 'panel',
        role: 'dialog',
        'aria-labelledby': MORE_TITLE_ID,
        // The sheet darkens the page behind it: it is modal and keeps the focus.
        'aria-modal': sheet ? 'true' : undefined,
        'data-layout': sheet ? 'sheet' : 'panel',
      },
      el('div', { class: 'panel-head' }, el('h2', { id: MORE_TITLE_ID, class: 'panel-title' }, translate(lang, 'navMore')), close),
      rows,
    );
    panel.hidden = !this.moreOpen;
    panel.addEventListener('keydown', (e) => this.onSheetTab(e, panel));
    const scrim = el('div', { class: 'scrim', 'aria-hidden': 'true' });
    scrim.hidden = !sheet;
    return [scrim, panel];
  }

  /** Tab and Shift+Tab cycle through the panel while it is a modal sheet. */
  private onSheetTab(e: KeyboardEvent, panel: HTMLElement) {
    if (e.key !== 'Tab' || panel.dataset.layout !== 'sheet') return;
    const stops = [...panel.querySelectorAll<HTMLElement>('.row, .close')];
    if (stops.length === 0) return;
    e.preventDefault();
    const i = stops.indexOf(this.root.activeElement as HTMLElement);
    const next = i < 0 ? 0 : (i + (e.shiftKey ? -1 : 1) + stops.length) % stops.length;
    stops[next]?.focus();
  }

  /** Arrow keys, Home and End move between the links of the panel. */
  private onRowKey(e: KeyboardEvent) {
    const rows = [...this.root.querySelectorAll<HTMLElement>('.row')];
    const i = rows.indexOf(this.root.activeElement as HTMLElement);
    if (i < 0) return;
    let next: number | undefined;
    if (e.key === 'ArrowDown' || e.key === 'ArrowRight') next = Math.min(rows.length - 1, i + 1);
    else if (e.key === 'ArrowUp' || e.key === 'ArrowLeft') next = Math.max(0, i - 1);
    else if (e.key === 'Home') next = 0;
    else if (e.key === 'End') next = rows.length - 1;
    if (next === undefined) return;
    e.preventDefault();
    rows[next]?.focus();
  }

  private openMore() {
    this.moreOpen = true;
    this.render();
    this.root.querySelector<HTMLElement>('.row')?.focus();
  }

  private closeMore(returnFocus: boolean) {
    if (!this.moreOpen) return;
    this.moreOpen = false;
    this.render();
    if (returnFocus) this.root.querySelector<HTMLElement>('.more')?.focus();
  }
}

/** Registers <vos-nav> once, whoever loads the script first. */
export function defineNav() {
  if (typeof customElements !== 'undefined' && !customElements.get('vos-nav')) {
    customElements.define('vos-nav', VosNav);
  }
}
