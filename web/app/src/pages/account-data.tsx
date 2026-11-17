import { useId } from 'react';
import { Link, useLocation, useParams } from 'react-router';
import { useTranslation } from 'react-i18next';
import { ArrowLeft } from 'lucide-react';
import { DataExportPanel } from '@/components/data-export-panel';
import { Forbidden } from '@/components/forbidden';
import { PageHeading } from '@/components/page-heading';
import { useReauth } from '@/components/reauth-dialog';
import { ACCOUNTS_PATH, toAccountDataState } from '@/lib/accounts';
import { useAuth } from '@/lib/auth-context';
import { RIGHT_PRIVACY_MANAGE } from '@/lib/data-export';
import { useGrants } from '@/lib/grants-context';
import { hasRight } from '@/lib/roles';

/**
 * The access report (Art. 15 GDPR) of any account, guests and locked ones
 * included, for core.privacy.manage: a guest without a valid session cannot
 * reach "My data". Name and kind come as router state from the page of the
 * accounts (accountDataState), not from a request; opened otherwise, e.g.
 * after a reload, the page names no one.
 */
export function AccountDataPage() {
  const { t } = useTranslation();
  const { id = '' } = useParams();
  const account = toAccountDataState(useLocation().state);
  const grants = useGrants();
  const { auth } = useAuth();
  const totp = auth.state === 'ready' && auth.status.account?.factors?.totp === true;
  const { withReauth, dialog } = useReauth(totp);
  const titleId = useId();

  if (grants.state === 'ready' && !hasRight(grants.grants, RIGHT_PRIVACY_MANAGE)) return <Forbidden />;

  return (
    <div className="flex max-w-2xl flex-col gap-6">
      <Link
        to={ACCOUNTS_PATH}
        className="inline-flex min-h-12 items-center gap-2 self-start rounded-small text-label-large text-primary underline-offset-4 hover:underline focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-ring"
      >
        <ArrowLeft aria-hidden="true" className="size-5" />
        {t('accounts.data.back')}
      </Link>
      <header className="flex flex-col gap-2">
        <PageHeading id={titleId} documentTitle={t('accounts.data.titleGeneric')}>
          {account ? t('accounts.data.title', { name: account.name }) : t('accounts.data.titleGeneric')}
        </PageHeading>
        {account?.kind === 'guest' && (
          <p className="self-start rounded-small bg-secondary-container px-2 text-label-medium text-on-secondary-container">
            {t('accounts.list.guest')}
          </p>
        )}
        <p className="text-body-large text-on-surface-variant">{t('accounts.data.intro')}</p>
      </header>
      <section aria-labelledby={titleId} className="flex flex-col gap-3 rounded-large bg-surface-container-low p-4" data-account-data="">
        <p className="text-body-medium">{t('accounts.data.hint')}</p>
        <DataExportPanel target={{ account: id }} withReauth={withReauth} />
        {dialog}
      </section>
    </div>
  );
}
