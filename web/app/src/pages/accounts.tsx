import { useEffect, useRef, useState } from 'react';
import { Link } from 'react-router';
import { useTranslation } from 'react-i18next';
import { Button } from '@vereinos/ui/components/button';
import { AccountActionButtons, useAccountActions } from '@/components/account-actions';
import { AccountRoles, useRoleAssignments } from '@/components/account-roles';
import { useDesktopOnly } from '@/components/desktop-only';
import { Forbidden } from '@/components/forbidden';
import { formatDateTime } from '@/components/invite-dialog';
import { PageHeading } from '@/components/page-heading';
import { textLinkClass } from '@/components/text-link';
import { PeopleTabs } from '@/components/people-tabs';
import { listAccounts, listInvites, type AdminAccount } from '@/lib/accounts';
import { grantsHaveSomewhere, useGrants } from '@/lib/grants-context';
import { MEMBERS_PATH } from '@/lib/members';
import { ACCESS_PARAM, ACCESS_VALUES } from '@/lib/people';
import { RIGHT_MEMBERS_READ } from '@/lib/roles';
import { useApiError } from '@/lib/use-api-error';

type PageState =
  | { state: 'loading' }
  | { state: 'ready'; accounts: AdminAccount[]; invites: number | null }
  | { state: 'forbidden' }
  | { state: 'error' };

/**
 * "Other access": guests and accounts without a person (such as the first
 * account of the setup), with locking, unlocking, deleting, the access
 * report and their functions. Accounts of people and invitations are on
 * the list of people and the person page; here only the number of open
 * invitations, with a way there.
 */
export function AccountsPage() {
  const { t, i18n } = useTranslation();
  const handleError = useApiError();
  const [page, setPage] = useState<PageState>({ state: 'loading' });
  const [attempt, setAttempt] = useState(0);
  const roles = useRoleAssignments(() => setAttempt((n) => n + 1));
  const accountsHeading = useRef<HTMLHeadingElement>(null);
  const membersRead = grantsHaveSomewhere(useGrants(), RIGHT_MEMBERS_READ);
  const actions = useAccountActions({
    accounts: page.state === 'ready' ? page.accounts : [],
    roles,
    onUpdated: (account) =>
      setPage((p) => (p.state === 'ready' ? { ...p, accounts: p.accounts.map((a) => (a.id === account.id ? account : a)) } : p)),
    onDeleted: (id) => setPage((p) => (p.state === 'ready' ? { ...p, accounts: p.accounts.filter((a) => a.id !== id) } : p)),
    onStale: () => setAttempt((n) => n + 1),
    heading: accountsHeading,
  });
  // On a phone the lists stay, without their buttons (except the access report).
  const desktop = useDesktopOnly('accounts');
  const shownRoles = desktop.blocked ? { ...roles, canWrite: false } : roles;
  const shownActions = desktop.blocked ? { ...actions, enabled: false } : actions;

  useEffect(() => {
    const controller = new AbortController();
    const { signal } = controller;
    setPage({ state: 'loading' });
    // Only the number of open invitations: whose they are is on the list of people.
    const invites = listInvites(signal).then(
      (list) => list.length,
      () => null,
    );
    Promise.all([listAccounts(signal), invites]).then(
      ([accounts, open]) => {
        if (!signal.aborted) setPage({ state: 'ready', accounts, invites: open });
      },
      (err: unknown) => {
        if (signal.aborted) return;
        const problem = handleError(err);
        if (problem === 'forbidden') setPage({ state: 'forbidden' });
        else if (problem !== 'unauthenticated') setPage({ state: 'error' });
      },
    );
    return () => controller.abort();
  }, [attempt, handleError]);

  const date = (iso: string) => formatDateTime(iso, i18n.language);
  // Accounts of people are on the list of people; all of them stay loaded,
  // so locking still knows the only active administration.
  const shown = page.state === 'ready' ? page.accounts.filter((a) => a.memberId === null) : [];

  if (page.state === 'forbidden') return <Forbidden />;

  return (
    <div className="flex flex-col gap-6">
      <PeopleTabs />
      <header className="flex flex-col gap-2">
        <PageHeading>{t('accounts.list.title')}</PageHeading>
        <p className="text-body-large text-on-surface-variant">{t('accounts.list.intro')}</p>
        <p className="text-body-medium text-on-surface-variant" data-to-people="">
          {t('accounts.list.rolesOnPersonPage')}{' '}
          <Link to={MEMBERS_PATH} className={textLinkClass}>
            {t('accounts.list.toPeople')}
          </Link>
        </p>
      </header>

      {roles.output}
      {actions.output}

      {page.state === 'loading' && (
        <p role="status" className="text-body-large">
          {t('accounts.list.loading')}
        </p>
      )}

      {page.state === 'error' && (
        <div className="flex flex-col items-start gap-3">
          <p role="alert" className="text-body-large">
            {t('accounts.list.error')}
          </p>
          <Button onClick={() => setAttempt((n) => n + 1)}>{t('members.list.retry')}</Button>
        </div>
      )}

      {page.state === 'ready' && (
        <>
          {(roles.canWrite || actions.enabled) && desktop.notice}
          <section aria-labelledby="accounts-title" className="flex flex-col gap-2 rounded-large bg-surface-container-low p-4 medium:p-6">
            <h2 ref={accountsHeading} id="accounts-title" tabIndex={-1} className="text-title-large focus:outline-hidden">
              {t('accounts.list.accountsTitle')}
            </h2>
            {shown.length === 0 && <p className="text-body-medium text-on-surface-variant">{t('accounts.list.none')}</p>}
            <ul className="flex flex-col divide-y divide-outline-variant">
              {shown.map((a) => (
                <li key={a.id} className="flex flex-col gap-1 py-3">
                  <p className="flex flex-wrap items-center gap-2 text-title-medium wrap-anywhere">
                    {a.displayName}
                    {a.kind === 'guest' && (
                      <span className="rounded-small bg-secondary-container px-2 text-label-medium text-on-secondary-container">
                        {t('accounts.list.guest')}
                      </span>
                    )}
                  </p>
                  <p className="text-body-medium text-on-surface-variant">
                    {a.kind === 'guest' ? t('accounts.list.hosts', { count: a.hostCount ?? 0 }) : t('accounts.list.noMember')}
                  </p>
                  <p className="text-body-small text-on-surface-variant">{t('accounts.list.created', { date: date(a.createdAt) })}</p>
                  {a.status === 'disabled' && (
                    <p className="self-start rounded-small bg-error-container px-2 py-1 text-label-large text-on-error-container">
                      {a.disabledAt
                        ? t('accounts.list.disabledSince', {
                            date: date(a.disabledAt),
                            // member_left of a guest: its last host is gone.
                            reason:
                              a.kind === 'guest' && a.disabledReason === 'member_left'
                                ? t('accounts.list.disabledBy.guestWithoutHost')
                                : t(`accounts.list.disabledBy.${a.disabledReason ?? 'admin'}`),
                          })
                        : t('accounts.list.disabled')}
                    </p>
                  )}
                  <AccountRoles account={a} roles={shownRoles} />
                  <AccountActionButtons account={a} actions={shownActions} />
                </li>
              ))}
            </ul>
          </section>
          {page.invites !== null && page.invites > 0 && (
            <p className="text-body-medium text-on-surface-variant" data-open-invites="">
              {t('accounts.list.openInvites', { count: page.invites })}{' '}
              {membersRead ? (
                <Link to={`${MEMBERS_PATH}?${ACCESS_PARAM}=${ACCESS_VALUES.invited}`} className={textLinkClass}>
                  {t('accounts.list.openInvitesLink')}
                </Link>
              ) : (
                t('accounts.list.openInvitesNoRead')
              )}
            </p>
          )}
        </>
      )}
    </div>
  );
}
