import { useCallback, useEffect, useId, useMemo, useState } from 'react';
import { Link, useLocation, useParams } from 'react-router';
import { useTranslation } from 'react-i18next';
import { Link2Off, Send, UserCheck } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import { formatDateTime, InviteDialog } from '@/components/invite-dialog';
import { LeaveSection, MemberForm, useSubmitError } from '@/components/member-form';
import { PageHeading } from '@/components/page-heading';
import { ReauthCancelled, useReauth } from '@/components/reauth-dialog';
import {
  createInvite,
  listAccounts,
  listInvites,
  revokeInvite,
  type AdminAccount,
  type Invite,
  type IssuedInvite,
} from '@/lib/accounts';
import { ApiError, errorKind } from '@/lib/auth';
import { useAuth } from '@/lib/auth-context';
import {
  changedFields,
  formatDate,
  getMember,
  isStatusFilter,
  leaveMember,
  MEMBERS_PATH,
  updateMember,
  type Member,
  type MemberInput,
} from '@/lib/members';
import { useApiError } from '@/lib/use-api-error';

type PageState =
  | { state: 'loading' }
  | { state: 'ready'; member: Member }
  | { state: 'notFound' }
  | { state: 'forbidden' }
  | { state: 'error' };

export function MemberEditPage() {
  const { t, i18n } = useTranslation();
  const { id = '' } = useParams();
  const location = useLocation();
  const handleError = useApiError();
  const submitError = useSubmitError();
  const [page, setPage] = useState<PageState>({ state: 'loading' });
  const [attempt, setAttempt] = useState(0);
  const [notice, setNotice] = useState('');

  // Back to the list with the filter the person came from.
  const from = (location.state as { status?: unknown } | null)?.status;
  const listPath = isStatusFilter(from) && from !== 'active' ? `${MEMBERS_PATH}?status=${from}` : MEMBERS_PATH;

  useEffect(() => {
    const controller = new AbortController();
    setPage({ state: 'loading' });
    getMember(id, controller.signal).then(
      (member) => {
        if (!controller.signal.aborted) setPage({ state: 'ready', member });
      },
      (err: unknown) => {
        if (controller.signal.aborted) return;
        const problem = handleError(err);
        if (problem === 'notFound' || problem === 'forbidden') setPage({ state: problem });
        else if (problem !== 'unauthenticated') setPage({ state: 'error' });
      },
    );
    return () => controller.abort();
  }, [id, attempt, handleError]);

  const member = page.state === 'ready' ? page.member : undefined;
  // Only a change of these fields resets the form, not a new leaving date.
  const [givenName, familyName, joinedOn] = [member?.givenName, member?.familyName, member?.joinedOn];
  const initial = useMemo<MemberInput | undefined>(
    () =>
      givenName === undefined || familyName === undefined || joinedOn === undefined
        ? undefined
        : { givenName, familyName, joinedOn },
    [givenName, familyName, joinedOn],
  );

  async function save(values: MemberInput) {
    if (!member) return;
    setNotice('');
    try {
      setPage({ state: 'ready', member: await updateMember(member.id, changedFields(member, values)) });
      setNotice(t('members.notice.saved'));
    } catch (err) {
      const { problem, result } = submitError(err);
      if (problem === 'notFound') setPage({ state: 'notFound' });
      return result;
    }
  }

  async function leave(leftOn: string) {
    if (!member) return;
    setNotice('');
    try {
      const updated = await leaveMember(member.id, leftOn);
      setPage({ state: 'ready', member: updated });
      setNotice(
        updated.eraseAfter
          ? t('members.notice.leftUntil', { date: formatDate(updated.eraseAfter, i18n.language) })
          : t('members.notice.left'),
      );
    } catch (err) {
      const { problem, result } = submitError(err);
      if (problem === 'notFound') setPage({ state: 'notFound' });
      return result;
    }
  }

  return (
    <div className="flex max-w-2xl flex-col gap-6">
      <PageHeading>{t('members.edit.title')}</PageHeading>

      <p role="status" aria-live="polite" className="text-body-medium empty:sr-only">
        {notice}
      </p>

      {page.state === 'loading' && (
        <p role="status" className="text-body-large">
          {t('members.edit.loading')}
        </p>
      )}

      {page.state === 'notFound' && (
        <div className="flex flex-col items-start gap-4">
          <div role="alert" className="flex flex-col gap-1">
            <h2 className="text-title-large">{t('members.notFound.title')}</h2>
            <p className="text-body-large text-on-surface-variant">{t('members.notFound.text')}</p>
          </div>
          <Button asChild>
            <Link to={listPath}>{t('members.notFound.back')}</Link>
          </Button>
        </div>
      )}

      {page.state === 'forbidden' && (
        <p role="alert" className="rounded-large bg-surface-container-high p-4 text-body-large text-on-surface">
          {t('members.list.forbidden')}
        </p>
      )}

      {page.state === 'error' && (
        <div className="flex flex-col items-start gap-3">
          <p role="alert" className="text-body-large">
            {t('members.edit.error')}
          </p>
          <Button onClick={() => setAttempt((n) => n + 1)}>{t('members.list.retry')}</Button>
        </div>
      )}

      {member && initial && (
        <>
          <MemberSummary member={member} />
          <MemberForm
            initial={initial}
            submitLabel={t('members.edit.submit')}
            requireChange
            cancelTo={listPath}
            onSubmit={save}
          />
          <LeaveSection leftOn={member.leftOn} onLeave={leave} />
          <AccessSection member={member} />
        </>
      )}
    </div>
  );
}

/** Status, dates and, once a leaving date exists, until when the data is kept. */
function MemberSummary({ member }: { member: Member }) {
  const { t, i18n } = useTranslation();
  const date = (iso: string) => formatDate(iso, i18n.language);
  return (
    <section
      aria-label={t('members.detail.label')}
      className="flex flex-col items-start gap-2 rounded-large bg-surface-container-low p-4"
    >
      <p
        className={cn(
          'rounded-small px-3 py-1 text-label-large',
          member.status === 'left'
            ? 'bg-surface-container-highest text-on-surface-variant'
            : 'bg-secondary-container text-on-secondary-container',
        )}
      >
        {t(`members.status.${member.status}`)}
      </p>
      <p className="text-body-large">{t('members.dates.since', { date: date(member.joinedOn) })}</p>
      {member.leftOn && (
        <p className="text-body-large">
          {member.status === 'left'
            ? t('members.dates.left', { date: date(member.leftOn) })
            : t('members.dates.leaving', { date: date(member.leftOn) })}
        </p>
      )}
      {member.eraseAfter && (
        <p className="text-body-medium text-on-surface-variant">
          {t('members.detail.erase', { date: date(member.eraseAfter) })}
        </p>
      )}
    </section>
  );
}

type Access =
  | { state: 'loading' }
  | { state: 'hidden' }
  | { state: 'error' }
  | { state: 'ready'; account?: AdminAccount; invite?: Invite };

/** The account or open invitation of a member, as the account API tells. */
async function loadAccess(memberId: string, signal?: AbortSignal): Promise<Access> {
  const [accounts, invites] = await Promise.all([listAccounts(signal), listInvites(signal)]);
  return {
    state: 'ready',
    account: accounts.find((a) => a.memberId === memberId),
    invite: invites.find((i) => i.memberId === memberId),
  };
}

/**
 * "Access to the administration": invite the member, show the open
 * invitation or the account. Only shown to whoever may read accounts.
 */
function AccessSection({ member }: { member: Member }) {
  const { t, i18n } = useTranslation();
  const { auth } = useAuth();
  const handleError = useApiError();
  const totp = auth.state === 'ready' && auth.status.account?.factors?.totp === true;
  const { withReauth, dialog } = useReauth(totp);
  const titleId = useId();
  const [access, setAccess] = useState<Access>({ state: 'loading' });
  const [attempt, setAttempt] = useState(0);
  const [issued, setIssued] = useState<IssuedInvite | null>(null);
  const [busy, setBusy] = useState(false);
  const [status, setStatus] = useState('');
  const [error, setError] = useState('');

  const failed = useCallback(
    (err: unknown): Access => {
      const problem = handleError(err);
      // Without the right (or on a core without the account API) the section stays away.
      return problem === 'error' || problem === 'invalid' ? { state: 'error' } : { state: 'hidden' };
    },
    [handleError],
  );

  useEffect(() => {
    const controller = new AbortController();
    setAccess({ state: 'loading' });
    loadAccess(member.id, controller.signal).then(
      (a) => !controller.signal.aborted && setAccess(a),
      (err: unknown) => !controller.signal.aborted && setAccess(failed(err)),
    );
    return () => controller.abort();
  }, [member.id, attempt, failed]);

  async function reload() {
    try {
      setAccess(await loadAccess(member.id));
    } catch (err) {
      setAccess(failed(err));
    }
  }

  function errorText(err: unknown): string {
    if (err instanceof ApiError) {
      if (err.status === 401) {
        handleError(err);
        return '';
      }
      if (err.status === 403) return t('accounts.error.forbidden');
      if (err.code === 'member_left') return t('accounts.error.memberLeft');
      if (err.code === 'has_account') return t('accounts.error.hasAccount');
      if (err.code === 'invalid' || err.code === 'not_found') return t('accounts.error.gone');
    }
    return t(`auth.error.${errorKind(err)}`);
  }

  async function run(action: () => Promise<void>) {
    if (busy) return;
    setBusy(true);
    setStatus('');
    setError('');
    try {
      await action();
    } catch (err) {
      if (err instanceof ReauthCancelled) return;
      setError(errorText(err));
      if (err instanceof ApiError && (err.status === 404 || err.status === 409)) await reload();
    } finally {
      setBusy(false);
    }
  }

  const invite = () =>
    run(async () => {
      const created = await withReauth(() => createInvite(member.id));
      setIssued(created);
      setAccess({ state: 'ready', invite: created });
    });

  const revoke = (id: string) =>
    run(async () => {
      await revokeInvite(id);
      setAccess({ state: 'ready' });
      setStatus(t('accounts.notice.revoked'));
    });

  if (access.state === 'hidden') return null;
  const left = member.status === 'left';

  return (
    <section aria-labelledby={titleId} className="flex flex-col gap-4 rounded-large bg-surface-container-low p-4">
      <h2 id={titleId} className="text-title-large">
        {t('accounts.access.title')}
      </h2>

      {access.state === 'loading' && (
        <p role="status" className="text-body-medium">
          {t('accounts.access.loading')}
        </p>
      )}

      {access.state === 'error' && (
        <div className="flex flex-col items-start gap-3">
          <p role="alert" className="text-body-medium">
            {t('accounts.access.error')}
          </p>
          <Button variant="outline" onClick={() => setAttempt((n) => n + 1)}>
            {t('members.list.retry')}
          </Button>
        </div>
      )}

      {access.state === 'ready' && access.account && (
        <p className="flex items-center gap-2 text-body-large">
          <UserCheck aria-hidden="true" className="size-5 shrink-0 text-primary" />
          <span className="wrap-anywhere">{t('accounts.access.hasAccount', { name: access.account.displayName })}</span>
        </p>
      )}

      {access.state === 'ready' && !access.account && access.invite && (
        <>
          <p className="text-body-large">
            {t('accounts.access.invited', { date: formatDateTime(access.invite.expiresAt, i18n.language) })}
          </p>
          <div className="flex flex-wrap gap-2">
            {!left && (
              <Button variant="outline" aria-disabled={busy || undefined} onClick={() => void invite()}>
                <Send aria-hidden="true" />
                {t('accounts.access.newLink')}
              </Button>
            )}
            <Button variant="ghost" aria-disabled={busy || undefined} onClick={() => void revoke(access.invite!.id)}>
              <Link2Off aria-hidden="true" />
              {t('accounts.access.revoke')}
            </Button>
          </div>
        </>
      )}

      {access.state === 'ready' && !access.account && !access.invite && (
        <>
          <p className="text-body-large">{t('accounts.access.none')}</p>
          {left ? (
            <p className="text-body-medium text-on-surface-variant">{t('accounts.access.leftHint')}</p>
          ) : (
            <>
              <p className="text-body-medium text-on-surface-variant">{t('accounts.access.intro')}</p>
              <Button className="self-start" aria-disabled={busy || undefined} onClick={() => void invite()}>
                <Send aria-hidden="true" />
                {t('accounts.access.invite')}
              </Button>
            </>
          )}
        </>
      )}

      <div aria-live="polite" aria-atomic="true" className="text-body-medium empty:hidden">
        {status}
      </div>
      <div aria-live="assertive" aria-atomic="true" className="text-body-medium text-error empty:hidden">
        {error}
      </div>
      <InviteDialog invite={issued} onClose={() => setIssued(null)} />
      {dialog}
    </section>
  );
}
