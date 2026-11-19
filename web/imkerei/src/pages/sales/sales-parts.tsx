// Small pieces the sales pages share: the row of their sub-pages, the
// error of a call, the guard of the right and a buyer as text.
import type { ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { NavLink } from 'react-router';
import { Alert, AlertDescription } from '@vereinos/ui/components/alert';
import { cn } from '@vereinos/ui/lib/utils';
import { ForbiddenPage } from '@/components/states';
import { usePermissions } from '@/lib/permissions';
import { salesErrorKey } from '@/lib/sales';
import type { Buyer } from '@/types';

const PAGES = [
  { to: '/sales', key: 'sales.nav.quick', end: true },
  { to: '/sales/list', key: 'sales.nav.list', end: false },
  { to: '/sales/customers', key: 'sales.nav.customers', end: false },
  { to: '/sales/prices', key: 'sales.nav.prices', end: true },
  { to: '/sales/report', key: 'sales.nav.report', end: true },
  { to: '/sales/settings', key: 'sales.nav.settings', end: true },
] as const;

/**
 * The sub-pages of "Verkauf" in one row; on a phone the row scrolls by
 * itself, the page does not. A receipt belongs to "Verkäufe".
 */
export function SalesNav() {
  const { t } = useTranslation();
  return (
    <nav aria-label={t('sales.nav.label')} className="-mx-4 overflow-x-auto px-4">
      <ul className="flex gap-2 pb-1">
        {PAGES.map((p) => (
          <li key={p.to} className="shrink-0">
            <NavLink
              to={p.to}
              end={p.end}
              className={({ isActive }) =>
                cn(
                  'text-label-large focus-visible:outline-ring inline-flex min-h-12 items-center rounded-full border px-4 focus-visible:outline-3 focus-visible:outline-offset-2 focus-visible:outline-solid',
                  isActive ? 'bg-secondary-container text-on-secondary-container border-transparent' : 'border-outline text-on-surface-variant hover:bg-on-surface/8',
                )
              }
            >
              {t(p.key)}
            </NavLink>
          </li>
        ))}
      </ul>
    </nav>
  );
}

/** Why a sales call failed, in the words of the UI; conflict names the 409 of the call. */
export function SalesErrorText({ error, conflict }: { error: unknown; conflict?: string }) {
  const { t } = useTranslation();
  if (!error) return null;
  return (
    <Alert role="alert" variant="destructive">
      <AlertDescription>{t(salesErrorKey(error, conflict))}</AlertDescription>
    </Alert>
  );
}

/** The page only with the sales right; the server checks it again. */
export function SalesOnly({ children }: { children: ReactNode }) {
  if (!usePermissions().sales) return <ForbiddenPage />;
  return <>{children}</>;
}

/** Name and address of a buyer in one line. */
export function buyerText(b: Buyer): string {
  const place = [b.postalCode, b.city].filter(Boolean).join(' ');
  return [b.name, b.street, place, b.country].filter(Boolean).join(', ');
}
