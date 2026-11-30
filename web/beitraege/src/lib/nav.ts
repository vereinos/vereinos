/** The symbols of <vos-nav> this app uses (sdk/nav.md). */
export type NavIcon = 'list' | 'description' | 'calendar' | 'chart' | 'info' | 'people' | 'settings';

export interface NavItem {
  to: string;
  labelKey: string;
  icon: NavIcon;
  /** Shown only with this permission besides reading. */
  needs?: 'setup';
}

/**
 * The menu: every page needs the right to read, which the app checks
 * first; "Einrichtung" also beitraege.einrichten. <vos-nav> shows four
 * and puts the rest under "Mehr", so the daily pages come first.
 */
export const NAV_ITEMS: readonly NavItem[] = [
  { to: '/', labelKey: 'nav.charges', icon: 'list' },
  { to: '/collections', labelKey: 'nav.collections', icon: 'calendar' },
  { to: '/mandates', labelKey: 'nav.mandates', icon: 'description' },
  { to: '/payers', labelKey: 'nav.payers', icon: 'people' },
  { to: '/rates', labelKey: 'nav.rates', icon: 'chart' },
  { to: '/reductions', labelKey: 'nav.reductions', icon: 'info' },
  { to: '/einrichten', labelKey: 'nav.setup', icon: 'settings', needs: 'setup' },
];

/** Pages below an entry of the menu, by the `to` of that entry. */
const BELOW: Record<string, string> = {
  '/charge-run': '/',
  '/item': '/',
  '/mandate': '/mandates',
  '/collection': '/collections',
  '/collections/new': '/collections',
  '/audit': '/collections',
  '/report': '/',
};

/** The `to` of the entry a path belongs to; null for paths outside the menu. */
export function activeItem(pathname: string): string | null {
  if (BELOW[pathname]) return BELOW[pathname];
  return NAV_ITEMS.find((i) => pathname === i.to)?.to ?? null;
}
