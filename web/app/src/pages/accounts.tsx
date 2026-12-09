import { useEffect, useRef, useState } from 'react';
import { Link } from 'react-router';
import { useTranslation } from 'react-i18next';
import { Link2Off } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { AccountActionButtons, useAccountActions } from '@/components/account-actions';
import { AccountRoles, useRoleAssignments } from '@/components/account-roles';
import { useDesktopOnly } from '@/components/desktop-only';
import { Forbidden } from '@/components/forbidden';
import { formatDateTime } from '@/components/invite-dialog';
import { PageHeading } from '@/components/page-heading';
import { textLinkClass } from '@/components/text-link';
import { listAccounts, listInvites, revokeInvite, type AdminAccount, type Invite } from '@/lib/accounts';
import { ApiError, errorKind } from '@/lib/auth';
import { listAllMembers, MEMBERS_PATH, type Member } from '@/lib/members';
import { useApiError } from '@/lib/use-api-error';

type PageState =
  | { state: 'loading' }
  | { state: 'ready'; accounts: AdminAccount[]; invites: Invite[]; members: Map<string, Member> | null }
  | { state: 'forbidden' }
  | { state: 'error' };

/**
 * Accounts and open invitations. Member names appear only for whoever may
 * read members; invitations are created on a member's page.
 */
export function AccountsPage() {
  const { t, i18n } = useTranslation();
  const handleError = useApiError();
  const [page, setPage] = useState<PageState>({ state: 'loading' });
  const [attempt, setAttempt] = useState(0);
  const [busy, setBusy] = useState(false);
  const [status, setStatus] = useState('');
  const [error, setError] = useState('');
  const roles = useRoleAssignments(() => setAttempt((n) => n + 1));
  const accountsHeading = useRef<HTMLHeadingElement>(null);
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
    // Names are optional: without core.members.read the lists show no names.
    const names = listAllMembers(signal).then(
      ({ members }) => new Map(members.map((m) => [m.id, m])),
      () => null,
    );
    Promise.all([listAccounts(signal), listInvites(signal), names]).then(
      ([accounts, invites, members]) => {
        if (!signal.aborted) setPage({ state: 'ready', accounts, invites, members });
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
  const members = page.state === 'ready' ? page.members : null;
  const memberName = (id: string) => {
    const m = members?.get(id);
    return m ? t('members.list.name', { family: m.familyName, given: m.givenName }) : undefined;
  };

  async function revoke(invite: Invite) {
    if (busy || page.state !== 'ready') return;
    setBusy(true);
    setStatus('');
    setError('');
    try {
      await revokeInvite(invite.id);
      setPage({ ...page, invites: page.invites.filter((i) => i.id !== invite.id) });
      setStatus(t('accounts.notice.revoked'));
    } catch (err) {
      if (err instanceof ApiError && err.status === 404) {
        setPage({ ...page, invites: page.invites.filter((i) => i.id !== invite.id) });
        setError(t('accounts.error.gone'));
      } else if (err instanceof ApiError && err.status === 403) {
        setError(t('accounts.error.forbidden'));
      } else if (handleError(err) !== 'unauthenticated') {
        setError(t(`auth.error.${errorKind(err)}`));
      }
    } finally {
      setBusy(false);
    }
  }

  if (page.state === 'forbidden') return <Forbidden />;

  return (
    <div className="flex flex-col gap-6">
      <header className="flex flex-col gap-2">
        <PageHeading>{t('accounts.list.title')}</PageHeading>
        <p className="text-body-large text-on-surface-variant">{t('accounts.list.intro')}</p>
      </header>

      <div aria-live="polite" aria-atomic="true" className="text-body-medium empty:hidden">
        {status}
      </div>
      <div aria-live="assertive" aria-atomic="true" className="text-body-medium text-error empty:hidden">
        {error}
      </div>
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
            <ul className="flex flex-col divide-y divide-outline-variant">
              {page.accounts.map((a) => (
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
                    {a.kind === 'guest' ? (
                      t('accounts.list.hosts', { count: a.hostCount ?? 0 })
                    ) : a.memberId === null ? (
                      t('accounts.list.noMember')
                    ) : memberName(a.memberId) ? (
                      <>
                        {t('accounts.list.memberOf')} <MemberLink id={a.memberId} name={memberName(a.memberId)!} />
                      </>
                    ) : (
                      t('accounts.list.memberHidden')
                    )}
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
                  {a.memberId !== null && members !== null && (
                    <Link to={`${MEMBERS_PATH}/${encodeURIComponent(a.memberId)}`} className={`${textLinkClass} self-start`}
                      aria-label={t('people.toPersonLabel', { name: memberName(a.memberId) ?? a.displayName })}
                      data-to-person=""
                    >
                      {t('people.toPerson')}
                    </Link>
                  )}
                  <AccountRoles account={a} roles={shownRoles} />
                  <AccountActionButtons account={a} actions={shownActions} />
                </li>
              ))}
            </ul>
          </section>

          <section aria-labelledby="invites-title" className="flex flex-col gap-2 rounded-large bg-surface-container-low p-4 medium:p-6">
            <h2 id="invites-title" className="text-title-large">
              {t('accounts.list.invitesTitle')}
            </h2>
            {page.invites.length === 0 ? (
              <p className="text-body-medium text-on-surface-variant">{t('accounts.list.noInvites')}</p>
            ) : (
              <ul className="flex flex-col divide-y divide-outline-variant">
                {page.invites.map((i) => {
                  const name = memberName(i.memberId);
                  return (
                    <li key={i.id} className="flex flex-col gap-2 py-3 medium:flex-row medium:items-center medium:justify-between">
                      <div className="flex min-w-0 flex-col gap-1">
                        <p className="text-title-medium wrap-anywhere">
                          {name ? <MemberLink id={i.memberId} name={name} /> : t('accounts.list.invitedMember')}
                        </p>
                        <p className="text-body-small text-on-surface-variant">
                          {t('accounts.list.validUntil', { date: date(i.expiresAt) })}
                        </p>
                      </div>
                      <Button
                        variant="ghost"
                        className="self-start medium:self-auto"
                        aria-label={name ? t('accounts.list.revokeLabel', { name }) : undefined}
                        aria-disabled={busy || undefined}
                        onClick={() => void revoke(i)}
                      >
                        <Link2Off aria-hidden="true" />
                        {t('accounts.access.revoke')}
                      </Button>
                    </li>
                  );
                })}
              </ul>
            )}
            <p className="text-body-small text-on-surface-variant">{t('accounts.list.inviteHint')}</p>
          </section>
        </>
      )}
    </div>
  );
}

/** Link to the member's page; only where its name may be shown. */
function MemberLink({ id, name }: { id: string; name: string }) {
  return (
    <Link
      to={`${MEMBERS_PATH}/${id}`}
      className="rounded-small text-primary underline-offset-4 hover:underline focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-ring"
    >
      {name}
    </Link>
  );
}
