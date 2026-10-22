import { useEffect, useMemo, useState } from 'react';
import { Link, useLocation, useParams } from 'react-router';
import { useTranslation } from 'react-i18next';
import { Button } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import { LeaveSection, MemberForm, useSubmitError } from '@/components/member-form';
import { PageHeading } from '@/components/page-heading';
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
          ? `${t('members.notice.left')} ${t('members.detail.erase', { date: formatDate(updated.eraseAfter, i18n.language) })}`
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
        <p role="alert" className="rounded-large bg-error-container p-4 text-body-large text-on-error-container">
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
