import type { ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { Link } from 'react-router';
import { Alert, AlertDescription } from '@vereinos/ui/components/alert';
import { Button } from '@vereinos/ui/components/button';
import { useMe } from '@/api/hooks';
import { usePermissions } from '@/lib/rights';
import { useTitle } from '@/lib/title';
import { HelpLink } from './page';
import { Empty, NoAccessPage } from './states';

/**
 * A page closed to a sub cash box (overview, setup): it says why, that
 * this is intended, and leads back to the cash book; nothing below loads, so no call reaches a route the server
 * keeps closed to it.
 */
export function NotForSubCash({ children }: { children: ReactNode }) {
  const { t } = useTranslation();
  const may = usePermissions();
  if (may.subCash) {
    return (
      <NoAccessPage text={t('subCash.noAccess')}>
        <Button asChild variant="outline">
          <Link to="/">{t('nav.toLedger')}</Link>
        </Button>
        <HelpLink href="/hilfe/finanzen-teilkasse#was-fehlt" label={t('subCash.help')} className="-ms-3" />
      </NoAccessPage>
    );
  }
  return <>{children}</>;
}

/**
 * Booking or counting with a sub cash box and no own one (none assigned,
 * or /api/me came without sub_cash): says so, retry loads /api/me again.
 */
export function NoOwnCashBox({ text }: { text: string }) {
  const { t } = useTranslation();
  const me = useMe();
  return (
    <NoAccessPage text={text}>
      <Button variant="outline" onClick={() => void me.refetch()} disabled={me.isFetching} aria-busy={me.isFetching}>
        {me.isFetching ? t('subCash.retrying') : t('subCash.retry')}
      </Button>
    </NoAccessPage>
  );
}

/**
 * The core did not tell the roles of the session (GET /api/me without
 * sub_cash): no cash box is known, so no page shows; retry loads
 * /api/me again. Never "every account".
 */
export function SubCashUnavailable({ retry, busy }: { retry: () => void; busy: boolean }) {
  const { t } = useTranslation();
  useTitle(t('subCash.unavailableTitle'));
  return (
    <section className="flex flex-col items-start gap-4">
      <h1 className="text-headline-small">{t('subCash.unavailableTitle')}</h1>
      <Alert role="alert" variant="destructive" className="flex-col">
        <AlertDescription>{t('subCash.unavailable')}</AlertDescription>
        <Button variant="outline" onClick={retry} disabled={busy}>
          {t('subCash.retry')}
        </Button>
      </Alert>
    </section>
  );
}

/**
 * A sub cash box without an account: who assigns one, that a new
 * assignment takes up to a minute, and "Erneut prüfen", which loads
 * /api/me again.
 */
export function SubCashNone({ retry, busy }: { retry: () => void; busy: boolean }) {
  const { t } = useTranslation();
  useTitle(t('subCash.noneTitle'));
  return (
    <section className="flex flex-col gap-4">
      <h1 className="text-headline-small">{t('ledger.title')}</h1>
      <Empty title={t('subCash.noneTitle')} text={t('subCash.noneText')}>
        <Button variant="outline" onClick={retry} disabled={busy}>
          {t('subCash.recheck')}
        </Button>
        <HelpLink href="/hilfe/finanzen-teilkasse#zuordnung" label={t('subCash.help')} className="-ms-3" />
      </Empty>
    </section>
  );
}
