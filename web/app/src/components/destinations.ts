import { House, KeyRound, ShieldCheck, Users, type LucideIcon } from 'lucide-react';

export interface Destination {
  to: string;
  /** i18n key of the label */
  label: string;
  icon: LucideIcon;
}

/** Navigation targets; modules and core pages add theirs here. */
export const DESTINATIONS: Destination[] = [
  { to: '/', label: 'nav.start', icon: House },
  { to: '/mitglieder', label: 'nav.members', icon: Users },
  { to: '/konten', label: 'nav.accounts', icon: KeyRound },
  { to: '/rollen', label: 'nav.roles', icon: ShieldCheck },
];
