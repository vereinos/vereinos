/** The symbols of <vos-nav> this app uses (sdk/nav.md). */
export type NavIcon = 'list' | 'description' | 'info' | 'people' | 'settings';

export interface NavItem {
  to: string;
  labelKey: string;
  icon: NavIcon;
  /** Shown only with this permission besides reading. */
  needs?: 'setup';
}

/** The menu: every page needs the right to read, which the app checks first; "Einrichtung" also beitraege.einrichten. */
export const NAV_ITEMS: readonly NavItem[] = [
  { to: '/', labelKey: 'nav.charges', icon: 'list' },
  { to: '/rates', labelKey: 'nav.rates', icon: 'description' },
  { to: '/reductions', labelKey: 'nav.reductions', icon: 'info' },
  { to: '/payers', labelKey: 'nav.payers', icon: 'people' },
  { to: '/einrichten', labelKey: 'nav.setup', icon: 'settings', needs: 'setup' },
];

/** The `to` of the entry a path belongs to; null for paths outside the menu. */
export function activeItem(pathname: string): string | null {
  if (pathname === '/' || pathname === '/charge-run') return '/';
  return NAV_ITEMS.find((i) => i.to !== '/' && pathname === i.to)?.to ?? null;
}
