import type { Permissions } from './rights';

/** The symbols of <vos-nav> this app uses (sdk/nav.md); drop is the group page "Spenden" of module.json. */
export const NAV_ICONS = ['list', 'people', 'description', 'inventory', 'settings', 'info', 'home', 'drop'] as const;
export type NavIcon = (typeof NAV_ICONS)[number];

export interface NavItem {
  to: string;
  labelKey: string;
  icon: NavIcon;
  /** Shown only with this permission besides reading; self: the session belongs to a member who is a donor. */
  needs?: Exclude<keyof Permissions, 'read'> | 'self';
}

/** The menu: every page needs the right to read, which the app checks first; the import also spenden.verwalten, the setup wizard spenden.einrichten, "Meine Spenden" a member who is a donor. */
export const NAV_ITEMS: readonly NavItem[] = [
  { to: '/', labelKey: 'nav.donations', icon: 'list' },
  { to: '/donors', labelKey: 'nav.donors', icon: 'people' },
  { to: '/receipts', labelKey: 'nav.receipts', icon: 'description' },
  { to: '/import', labelKey: 'nav.import', icon: 'inventory', needs: 'manage' },
  { to: '/settings', labelKey: 'nav.settings', icon: 'settings' },
  { to: '/setup', labelKey: 'nav.setup', icon: 'info', needs: 'setup' },
  { to: '/mine', labelKey: 'mine.nav', icon: 'home', needs: 'self' },
];

/** Pages below an entry of the menu, by the `to` of that entry. */
const BELOW: Record<string, string> = { '/donor': '/donors', '/run': '/receipts', '/numbers': '/receipts' };

/** The `to` of the entry a path belongs to; null for paths outside the menu. */
export function activeItem(pathname: string): string | null {
  if (BELOW[pathname]) return BELOW[pathname];
  return NAV_ITEMS.find((i) => pathname === i.to)?.to ?? null;
}
