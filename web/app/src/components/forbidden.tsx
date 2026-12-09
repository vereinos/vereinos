import { useEffect } from 'react';
import { Link } from 'react-router';
import { useTranslation } from 'react-i18next';
import { Button } from '@vereinos/ui/components/button';
import { useReloadGrants } from '@/lib/grants-context';
import { PageHeading } from './page-heading';
import { wrapButtonClass } from './wrap-button';

/**
 * "You lack the right for this": instead of an error, when a page of the
 * administration is out of reach for the account (RequireRight) or its API
 * answers 403 forbidden on loading. The heading takes the focus, like every
 * page change.
 *
 * On showing, it asks for the own rights again: they may have changed
 * since the app loaded them, and navigation and guards follow the answer.
 * The reload keeps the known rights meanwhile, so this page stays mounted
 * and asks only once. text replaces the general hint when the page knows
 * which right is missing.
 */
export function Forbidden({ text }: { text?: string } = {}) {
  const { t } = useTranslation();
  const reload = useReloadGrants();
  useEffect(() => reload(), [reload]);
  return (
    <div className="flex flex-col items-start gap-4" data-forbidden="">
      <PageHeading>{t('forbidden.title')}</PageHeading>
      <p className="text-body-large text-on-surface-variant">{text ?? t('forbidden.text')}</p>
      <Button asChild className={wrapButtonClass}>
        <Link to="/">{t('forbidden.toDesk')}</Link>
      </Button>
    </div>
  );
}
