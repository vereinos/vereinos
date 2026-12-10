import { badge, type CounterKey, GROUPS_EVENT, type GroupEntry, initials, localized, moduleName, parseTopbar, safeUrl, type TopbarData } from './data';
import { TOPBAR_LANGUAGE_EVENT } from '@vereinos/ui/lib/languages';
import { languageOf, type Language, plural, type PluralBase, translate } from './i18n';
import { SHEET_BELOW, STYLES } from './styles';

/** Event the bar fires when the profile button is used. The core cancels it and opens its own menu. */
export const PROFILE_EVENT = 'vos-topbar-profile';

/**
 * Event the bar fires after loading when the account chose a language other
 * than the page's, with detail { language }. The page decides whether to
 * follow; the bar itself keeps following lang and <html lang>.
 */
export const LANGUAGE_EVENT = TOPBAR_LANGUAGE_EVENT;

/** Event fired after every successful load with detail { groups }, for <vos-nav group> (sdk/nav.md). */
export { GROUPS_EVENT };

/** Least time between two loads when the tab becomes visible again. */
export const REFRESH_MS = 60_000;

const SVG = 'http://www.w3.org/2000/svg';

// Material Symbols (Apache 2.0), 24px grid.
const ICONS = {
  apps: 'M4 8h4V4H4v4zm6 12h4v-4h-4v4zm-6 0h4v-4H4v4zm0-6h4v-4H4v4zm6 0h4v-4h-4v4zm6-10v4h4V4h-4zm-6 4h4V4h-4v4zm6 6h4v-4h-4v4zm0 6h4v-4h-4v4z',
  notifications:
    'M12 22c1.1 0 2-.9 2-2h-4c0 1.1.89 2 2 2zm6-6v-5c0-3.07-1.64-5.64-4.5-6.32V4c0-.83-.67-1.5-1.5-1.5s-1.5.67-1.5 1.5v.68C7.63 5.36 6 7.92 6 11v5l-2 2v1h16v-1l-2-2z',
  inbox:
    'M20 4H4c-1.1 0-1.99.9-1.99 2L2 18c0 1.1.9 2 2 2h16c1.1 0 2-.9 2-2V6c0-1.1-.9-2-2-2zm0 4l-8 5-8-5V6l8 5 8-5v2z',
  chat: 'M20 2H4c-1.1 0-1.99.9-1.99 2L2 22l4-4h14c1.1 0 2-.9 2-2V4c0-1.1-.9-2-2-2zM6 9h12v2H6V9zm8 5H6v-2h8v2zm4-6H6V6h12v2z',
  person:
    'M12 12c2.21 0 4-1.79 4-4s-1.79-4-4-4-4 1.79-4 4 1.79 4 4 4zm0 2c-2.67 0-8 1.34-8 4v2h16v-2c0-2.66-5.33-4-8-4z',
} as const;

const COUNTERS: { key: CounterKey; label: 'notifications' | 'inbox' | 'chat'; unread: PluralBase }[] = [
  { key: 'notifications', label: 'notifications', unread: 'notificationsUnread' },
  { key: 'inbox', label: 'inbox', unread: 'inboxUnread' },
  { key: 'chat', label: 'chat', unread: 'chatUnread' },
];

/** Columns of the app grid; arrow keys move by this much up and down. */
const COLUMNS = 3;

const APPS_ID = 'vos-topbar-apps';
const APPS_TITLE_ID = 'vos-topbar-apps-title';
const SELF_TITLE_ID = 'vos-topbar-self-title';
const PROFILE_ID = 'vos-topbar-profile-menu';
const PROFILE_TITLE_ID = 'vos-topbar-profile-title';

/** Value of the area attribute the core sets inside its administration area. */
export const ADMIN_AREA = 'verwaltung';

type State = 'loading' | 'ready' | 'signed-out' | 'failed';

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

function icon(name: keyof typeof ICONS): SVGSVGElement {
  const svg = document.createElementNS(SVG, 'svg');
  svg.setAttribute('viewBox', '0 0 24 24');
  svg.setAttribute('aria-hidden', 'true');
  svg.setAttribute('focusable', 'false');
  svg.setAttribute('class', 'icon');
  const path = document.createElementNS(SVG, 'path');
  path.setAttribute('d', ICONS[name]);
  svg.append(path);
  return svg;
}

function adoptStyles(root: ShadowRoot) {
  // Constructed style sheets: allowed by a CSP without 'unsafe-inline',
  // unlike a <style> element.
  try {
    const sheet = new CSSStyleSheet();
    sheet.replaceSync(STYLES);
    root.adoptedStyleSheets = [sheet];
    return;
  } catch {
    // Older engines (and jsdom): a <style> element.
  }
  root.append(el('style', {}, STYLES));
}

/**
 * <vos-topbar core="https://<core>" current="<module id>">: the shared top
 * bar of the core and all modules (sdk/topbar.md). It never throws and never
 * blocks the page; without a session it shows the app name and "Sign in".
 */
export class VosTopbar extends HTMLElement {
  static observedAttributes = ['core', 'current', 'area', 'lang', 'app-name', 'display-name', 'profile-expanded', 'profile-settings'];

  private readonly root: ShadowRoot;
  private readonly content: HTMLElement;
  private state: State = 'loading';
  private data: TopbarData | undefined;
  private appsOpen = false;
  private profileOpen = false;
  private lastLoad = Number.NEGATIVE_INFINITY;
  private loading: AbortController | undefined;
  private langObserver: MutationObserver | undefined;
  private media: MediaQueryList | undefined;
  /** The account language last announced, so a page that does not follow is not asked again at every load. */
  private announced: string | undefined;
  /** Whether the page was checked for the <vos-nav group> of its menu group. */
  private groupMenuChecked = false;

  constructor() {
    super();
    this.root = this.attachShadow({ mode: 'open' });
    adoptStyles(this.root);
    this.content = el('div');
    this.root.append(this.content);
  }

  connectedCallback() {
    document.addEventListener('visibilitychange', this.onVisibility);
    document.addEventListener('keydown', this.onDocumentKey);
    document.addEventListener('pointerdown', this.onDocumentPointer);
    if (typeof MutationObserver === 'function') {
      this.langObserver = new MutationObserver(() => this.render());
      this.langObserver.observe(document.documentElement, { attributes: true, attributeFilter: ['lang'] });
    }
    this.media = mediaQuery();
    this.media?.addEventListener?.('change', this.onMedia);
    this.render();
    void this.load();
  }

  disconnectedCallback() {
    document.removeEventListener('visibilitychange', this.onVisibility);
    document.removeEventListener('keydown', this.onDocumentKey);
    document.removeEventListener('pointerdown', this.onDocumentPointer);
    this.langObserver?.disconnect();
    this.media?.removeEventListener?.('change', this.onMedia);
    this.media = undefined;
    this.loading?.abort();
  }

  attributeChangedCallback(name: string, old: string | null, value: string | null) {
    if (old === value || !this.isConnected) return;
    const profile = this.root.querySelector('.profile-btn');
    if (name === 'profile-expanded' && profile && old !== null && value !== null) {
      // The page opened or closed its own menu: keep the button, so focus and
      // references stay.
      profile.setAttribute('aria-expanded', String(value === 'true'));
      return;
    }
    this.render();
    if (name === 'core') void this.load();
  }

  /** The menu groups of the last successful load; empty before it, without a session and when the core sends none. */
  get groups(): GroupEntry[] {
    return this.data?.groups ?? [];
  }

  /** Moves the focus to the profile button, e.g. when the core closes its menu. */
  focusProfile() {
    this.root.querySelector<HTMLElement>('.profile-btn')?.focus();
  }

  /** Whether event e (a click, a pointer) hit the profile button, for a menu the page opens itself. */
  isProfileTarget(e: Event): boolean {
    const b = this.root.querySelector('.profile-btn');
    return !!b && e.composedPath().includes(b);
  }

  /** Loads the bar data again; 401 ends in the signed-out view, other failures in the failed view. */
  async load(): Promise<void> {
    this.lastLoad = Date.now();
    this.loading?.abort();
    const controller = new AbortController();
    this.loading = controller;
    let state: State = 'failed';
    let data: TopbarData | undefined;
    try {
      const res = await fetch(`${this.coreBase()}/api/v1/topbar`, {
        credentials: 'include',
        cache: 'no-store',
        signal: controller.signal,
      });
      if (res.status === 401) {
        state = 'signed-out';
      } else if (res.ok) {
        data = parseTopbar(await res.json());
        if (data) state = 'ready';
      }
    } catch {
      // Offline, blocked by CSP or CORS, invalid JSON: the failed view.
    }
    if (controller.signal.aborted) return;
    // A later failure keeps what the bar already shows; only 401 clears it.
    if (state === 'ready' || state === 'signed-out' || !this.data) {
      this.state = state;
      this.data = data;
    }
    if (this.state !== 'ready') this.appsOpen = this.profileOpen = false;
    this.render();
    if (state === 'ready') {
      this.announceLanguage(data?.language);
      this.dispatchEvent(new CustomEvent(GROUPS_EVENT, { bubbles: true, composed: true, detail: { groups: this.groups } }));
      this.checkGroupMenu();
    }
  }

  /**
   * A hint for developers: a module of a menu group without
   * <vos-nav group> on its page is reachable only through the menus of
   * the others (sdk/nav.md). Once per element, only IDs.
   */
  private checkGroupMenu() {
    const current = this.current();
    const group = current ? this.groups.find((g) => g.pages.some((p) => p.module === current)) : undefined;
    if (!group || this.groupMenuChecked) return;
    this.groupMenuChecked = true;
    if (!document.querySelector(`vos-nav[group="${group.id}"]`)) {
      console.warn(`vos-topbar: module "${current}" has pages in the menu group "${group.id}", but this page has no <vos-nav group="${group.id}"> (sdk/nav.md)`);
    }
  }

  private announceLanguage(language: string | undefined) {
    const page = this.getAttribute('lang') || document.documentElement.lang;
    if (!language || language.toLowerCase() === page.toLowerCase() || language === this.announced) return;
    this.announced = language;
    this.dispatchEvent(new CustomEvent(LANGUAGE_EVENT, { bubbles: true, composed: true, detail: { language } }));
  }

  private readonly onVisibility = () => {
    if (document.visibilityState === 'visible' && Date.now() - this.lastLoad >= REFRESH_MS) void this.load();
  };

  /** The window crossed the sheet width: an open grid switches between sheet and panel. */
  private readonly onMedia = () => {
    if (this.appsOpen) this.render();
  };

  private readonly onDocumentKey = (e: KeyboardEvent) => {
    if (e.key !== 'Escape') return;
    if (this.appsOpen) this.closeApps(true);
    else if (this.profileOpen) this.closeProfile(true);
  };

  private readonly onDocumentPointer = (e: PointerEvent) => {
    if (!this.appsOpen && !this.profileOpen) return;
    const path = e.composedPath();
    const inside = (sel: string) => {
      const n = this.root.querySelector(sel);
      return !!n && path.includes(n);
    };
    if (this.appsOpen && !inside('.apps') && !inside('.grid-btn')) this.closeApps(false);
    if (this.profileOpen && !inside('.profile') && !inside('.profile-btn')) this.closeProfile(false);
  };

  private language(): Language {
    return languageOf(this);
  }

  /** The core attribute without a trailing slash; "" means this origin (the core itself). */
  private coreBase(): string {
    const raw = this.getAttribute('core')?.trim() ?? '';
    return raw.replace(/\/+$/, '');
  }

  /** Base of links into the core. */
  private coreLink(path: string): string {
    const base = this.coreBase() || (this.data?.coreUrl ?? '').replace(/\/+$/, '');
    return `${base}${path}`;
  }

  private current(): string | undefined {
    return this.getAttribute('current') || undefined;
  }

  /** Whether the core shows its administration area (area="verwaltung"); modules never do. */
  private inAdminArea(): boolean {
    return !this.current() && this.getAttribute('area') === ADMIN_AREA;
  }

  private appName(lang: Language): string {
    const current = this.current();
    if (!current) return translate(lang, this.inAdminArea() ? 'admin' : 'core');
    const m = this.data?.modules.find((x) => x.id === current);
    // Never the technical module ID: without app-name the title stays empty
    // until the data names the module.
    return m ? moduleName(m, lang) : this.getAttribute('app-name') || '';
  }

  /**
   * Display name for the profile button: from the data, else the core's
   * display-name attribute. undefined means no profile button; "" a button
   * without a name (the request failed, but the session may well exist).
   */
  private displayName(): string | undefined {
    if (this.state === 'ready') return this.data?.displayName;
    if (this.state === 'signed-out') return undefined;
    const attr = this.getAttribute('display-name') ?? undefined;
    return this.state === 'failed' ? (attr ?? '') : attr;
  }

  /** Whether the bar has a profile menu of its own (with data, or after a failed request). */
  private hasProfileMenu(): boolean {
    return this.state === 'ready' || this.state === 'failed';
  }

  private render() {
    const lang = this.language();
    const focused = (this.root.activeElement as HTMLElement | null)?.dataset.focus;

    const start = el('div', { class: 'start' });
    if (this.state === 'ready') start.append(this.gridButton(lang));
    // While loading, keep the place of the grid button: no jump when it comes.
    else if (this.state === 'loading') start.append(placeholder());
    const appName = this.appName(lang);
    start.append(el('span', { class: 'app-name', title: appName || undefined }, appName));

    const end = el('div', { class: 'end' });
    // A guest has no bell, inbox or chat, whatever the data says.
    if (this.state === 'ready' && !this.data?.guest) {
      for (const c of COUNTERS) {
        const count = this.data?.counters[c.key];
        if (count) end.append(this.counterLink(lang, c, count.unread, count.url));
      }
    }
    if (this.state === 'failed') end.append(this.failedHint(lang));
    const name = this.displayName();
    if (name !== undefined) {
      end.append(this.profileButton(lang, name));
    } else if (this.state === 'loading') {
      end.append(placeholder());
    } else if (this.state === 'signed-out') {
      // Only a 401 means "not signed in"; other failures get the hint above.
      end.append(el('a', { class: 'sign-in', href: this.coreLink('/anmelden'), 'data-focus': 'sign-in' }, translate(lang, 'signIn')));
    }

    const parts: Node[] = [el('header', { class: 'bar', part: 'bar' }, start, end)];
    if (this.state === 'ready') parts.push(...this.appsPanel(lang));
    if (this.hasProfileMenu()) parts.push(this.profileMenu(lang, name ?? ''));
    this.content.replaceChildren(...parts);

    if (focused) {
      for (const n of this.root.querySelectorAll<HTMLElement>('[data-focus]')) {
        if (n.dataset.focus === focused) n.focus();
      }
    }
  }

  private gridButton(lang: Language): HTMLButtonElement {
    const b = el('button', {
      type: 'button',
      class: 'icon-btn grid-btn',
      'aria-label': translate(lang, 'apps'),
      title: translate(lang, 'apps'),
      'aria-haspopup': 'dialog',
      'aria-expanded': String(this.appsOpen),
      // No aria-controls next to aria-haspopup: axe cannot check the pair
      // and leaves it "needs review" (docs/browserpruefung.md, axe ungeprüft).
      'data-focus': 'grid',
    });
    b.append(icon('apps'));
    b.addEventListener('click', () => (this.appsOpen ? this.closeApps(false) : this.openApps()));
    // Enter and Space open the grid and focus its first tile; the click
    // that would follow is cancelled, so it does not close it again.
    b.addEventListener('keydown', (e) => {
      if (e.key !== 'Enter' && e.key !== ' ') return;
      e.preventDefault();
      if (this.appsOpen) this.closeApps(true);
      else this.openApps();
    });
    b.addEventListener('keyup', (e) => {
      if (e.key === ' ') e.preventDefault();
    });
    return b;
  }

  private counterLink(lang: Language, c: (typeof COUNTERS)[number], unread: number, url: string): HTMLAnchorElement {
    const label = unread > 0 ? plural(lang, c.unread, unread) : translate(lang, c.label);
    const a = el('a', { class: 'icon-btn counter', href: url, 'aria-label': label, title: label, 'data-counter': c.key, 'data-focus': c.key });
    a.append(icon(c.key));
    if (unread > 0) a.append(el('span', { class: 'badge', 'aria-hidden': 'true' }, badge(unread)));
    return a;
  }

  private profileButton(lang: Language, name: string): HTMLButtonElement {
    const external = this.getAttribute('profile-expanded');
    const expanded = external !== null ? external === 'true' : this.profileOpen;
    const letters = initials(name);
    // In the core the button also opens the settings, and says so. With
    // initials the name starts with them, the text people see (WCAG 2.5.3).
    const settings = this.hasAttribute('profile-settings');
    let label: string;
    if (letters) label = translate(lang, settings ? 'profileSettingsInitials' : 'profileOfInitials', { initials: letters, name });
    else if (settings) label = translate(lang, 'profileSettings');
    else label = name ? translate(lang, 'profileOf', { name }) : translate(lang, 'profile');
    // With initials the name is hidden text, not aria-label: axe cannot
    // compare a label with a single visible letter (label-content-name-mismatch
    // stays "ungeprüft"), and without aria-label the rule does not apply.
    const b = el('button', {
      type: 'button',
      class: 'profile-btn',
      'aria-label': letters ? undefined : label,
      title: label,
      'aria-haspopup': 'dialog',
      'aria-expanded': String(expanded),
      // No aria-controls, as at the grid button.
      'data-focus': 'profile',
    });
    if (letters) b.append(el('span', { class: 'avatar', 'aria-hidden': 'true' }, letters), el('span', { class: 'vh' }, label));
    else b.append(icon('person'));
    b.addEventListener('click', () => this.onProfile());
    return b;
  }

  /** "Connection problem" with a button that loads the bar again. */
  private failedHint(lang: Language): HTMLElement {
    const reload = el('button', { type: 'button', class: 'reload', 'data-focus': 'reload' }, translate(lang, 'reload'));
    reload.addEventListener('click', () => void this.load());
    return el('div', { class: 'status', role: 'status' }, el('span', { class: 'status-text' }, translate(lang, 'failed')), reload);
  }

  private onProfile() {
    this.closeApps(false);
    const ev = new CustomEvent(PROFILE_EVENT, { bubbles: true, composed: true, cancelable: true });
    if (!this.dispatchEvent(ev)) return;
    if (!this.hasProfileMenu()) return;
    if (this.profileOpen) {
      this.closeProfile(false);
      return;
    }
    this.profileOpen = true;
    this.render();
    this.root.querySelector<HTMLElement>('.profile .menu-link')?.focus();
  }

  private appsPanel(lang: Language): Node[] {
    const current = this.current();
    const sheet = this.appsOpen && !wideWindow();
    const tiles = el('ul', { class: 'tiles', role: 'list' });
    const adminArea = this.inAdminArea();
    // A guest sees only its modules: no club, no administration.
    const guest = !!this.data?.guest;
    if (!guest) tiles.append(el('li', {}, this.tile(this.coreLink('/'), translate(lang, 'core'), !current && !adminArea, 'tile:core')));
    // Right after the club: only for accounts with an administration right.
    const adminUrl = guest ? undefined : safeUrl(this.data?.admin?.url);
    if (adminUrl) tiles.append(el('li', {}, this.tile(adminUrl, translate(lang, 'admin'), adminArea, 'tile:admin')));
    // A menu group is one tile in place of its modules, sorted by its name;
    // with pages of only one module the account sees, that module keeps
    // its own tile.
    const groups = (this.data?.groups ?? []).filter((g) => new Set(g.pages.map((p) => p.module)).size > 1);
    const grouped = new Set(groups.flatMap((g) => g.pages.map((p) => p.module)));
    const entries: { name: string; url: string; current: boolean; focus: string }[] = [];
    for (const m of this.data?.modules ?? []) {
      const url = safeUrl(m.url);
      if (url && !grouped.has(m.id)) entries.push({ name: moduleName(m, lang), url, current: m.id === current, focus: `tile:${m.id}` });
    }
    for (const g of groups) {
      entries.push({
        name: localized(g.name, lang) || g.id,
        url: g.url,
        current: !!current && g.pages.some((p) => p.module === current),
        focus: `group:${g.id}`,
      });
    }
    entries.sort((a, b) => a.name.localeCompare(b.name, lang));
    for (const e of entries) tiles.append(el('li', {}, this.tile(e.url, e.name, e.current, e.focus)));
    tiles.addEventListener('keydown', (e) => this.onTileKey(e));
    const panel = el(
      'div',
      {
        id: APPS_ID,
        class: 'panel apps',
        role: 'dialog',
        'aria-labelledby': APPS_TITLE_ID,
        // The sheet darkens the page behind it: it is modal and keeps the focus.
        'aria-modal': sheet ? 'true' : undefined,
        'data-layout': sheet ? 'sheet' : 'panel',
      },
      el('h2', { id: APPS_TITLE_ID, class: 'panel-title' }, translate(lang, 'apps')),
      tiles,
    );
    // Pages for every member (provides.self_service): links only, below the
    // apps; the page checks the member itself. The core sends none to a
    // guest.
    const own = guest ? [] : (this.data?.selfService ?? []);
    const visible = new Set((this.data?.modules ?? []).map((m) => m.id));
    if (entries.length === 0 && !adminUrl && own.length === 0) panel.append(el('p', { class: 'empty' }, translate(lang, 'noApps')));
    if (own.length > 0) {
      const list = el('ul', { class: 'tiles', role: 'list', 'aria-labelledby': SELF_TITLE_ID });
      for (const e of own) {
        const url = safeUrl(e.url);
        // Marked only while the module has no tile of its own above.
        if (url) list.append(el('li', {}, this.tile(url, localized(e.name, lang) || e.module, e.module === current && !visible.has(e.module), `self:${e.module}`)));
      }
      list.addEventListener('keydown', (e) => this.onTileKey(e));
      panel.append(el('h3', { id: SELF_TITLE_ID, class: 'panel-title section-title' }, translate(lang, 'forMe')), list);
    }
    panel.hidden = !this.appsOpen;
    panel.addEventListener('keydown', (e) => this.onSheetTab(e, panel));
    const scrim = el('div', { class: 'scrim', 'aria-hidden': 'true' });
    scrim.hidden = !sheet;
    return [scrim, panel];
  }

  private tile(href: string, name: string, current: boolean, focus: string): HTMLAnchorElement {
    return el(
      'a',
      { class: 'tile', href, 'aria-current': current ? 'page' : undefined, 'data-focus': focus },
      el('span', { class: 'tile-icon', 'aria-hidden': 'true' }, (Array.from(name)[0] ?? '').toLocaleUpperCase()),
      el('span', { class: 'tile-name' }, name),
    );
  }

  /** Tab and Shift+Tab cycle through the tiles while the grid is a modal sheet. */
  private onSheetTab(e: KeyboardEvent, panel: HTMLElement) {
    if (e.key !== 'Tab' || panel.dataset.layout !== 'sheet') return;
    const tiles = [...panel.querySelectorAll<HTMLElement>('.tile')];
    if (tiles.length === 0) return;
    e.preventDefault();
    const i = tiles.indexOf(this.root.activeElement as HTMLElement);
    const next = i < 0 ? 0 : (i + (e.shiftKey ? -1 : 1) + tiles.length) % tiles.length;
    tiles[next]?.focus();
  }

  private onTileKey(e: KeyboardEvent) {
    const tiles = [...this.root.querySelectorAll<HTMLElement>('.tile')];
    const i = tiles.indexOf(this.root.activeElement as HTMLElement);
    if (i < 0) return;
    const rtl = getComputedStyle(this).direction === 'rtl';
    const step: Record<string, number> = {
      ArrowRight: rtl ? -1 : 1,
      ArrowLeft: rtl ? 1 : -1,
      ArrowDown: COLUMNS,
      ArrowUp: -COLUMNS,
    };
    let next: number | undefined;
    if (e.key in step) next = Math.min(tiles.length - 1, Math.max(0, i + (step[e.key] ?? 0)));
    else if (e.key === 'Home') next = 0;
    else if (e.key === 'End') next = tiles.length - 1;
    if (next === undefined) return;
    e.preventDefault();
    tiles[next]?.focus();
  }

  private profileMenu(lang: Language, name: string): HTMLElement {
    // A guest has no account settings and no desk in the core; it signs out
    // on a page of the core, by a click there, never by a link alone.
    const links = this.data?.guest
      ? [
          el('a', { class: 'menu-link', href: this.coreLink('/gast/zugang'), 'data-focus': 'guest-access' }, translate(lang, 'guestAccess')),
          el('a', { class: 'menu-link', href: this.coreLink('/gast/abmelden'), 'data-focus': 'sign-out' }, translate(lang, 'signOut')),
        ]
      : [
          el('a', { class: 'menu-link', href: this.coreLink('/konto/sicherheit'), 'data-focus': 'security' }, translate(lang, 'security')),
          el('a', { class: 'menu-link', href: this.coreLink('/'), 'data-focus': 'to-core' }, translate(lang, 'toCore')),
        ];
    const menu = el(
      'div',
      { id: PROFILE_ID, class: 'panel profile', role: 'dialog', 'aria-labelledby': PROFILE_TITLE_ID },
      el('p', { id: PROFILE_TITLE_ID, class: 'profile-name' }, name || translate(lang, 'profile')),
      ...links,
    );
    menu.hidden = !this.profileOpen;
    return menu;
  }

  private openApps() {
    this.profileOpen = false;
    this.appsOpen = true;
    this.render();
    this.root.querySelector<HTMLElement>('.tile')?.focus();
  }

  private closeApps(returnFocus: boolean) {
    if (!this.appsOpen) return;
    this.appsOpen = false;
    this.render();
    if (returnFocus) this.root.querySelector<HTMLElement>('.grid-btn')?.focus();
  }

  private closeProfile(returnFocus: boolean) {
    if (!this.profileOpen) return;
    this.profileOpen = false;
    this.render();
    if (returnFocus) this.focusProfile();
  }
}

function mediaQuery(): MediaQueryList | undefined {
  try {
    return typeof matchMedia === 'function' ? matchMedia(`(min-width: ${SHEET_BELOW}px)`) : undefined;
  } catch {
    return undefined;
  }
}

function wideWindow(): boolean {
  return mediaQuery()?.matches ?? true;
}

/** Empty space the size of a button, kept while the bar loads. */
function placeholder(): HTMLElement {
  return el('span', { class: 'placeholder', 'aria-hidden': 'true' });
}

/** Registers <vos-topbar> once, whoever loads the script first. */
export function defineTopbar() {
  if (typeof customElements !== 'undefined' && !customElements.get('vos-topbar')) {
    customElements.define('vos-topbar', VosTopbar);
  }
}
