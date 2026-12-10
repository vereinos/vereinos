import { useEffect, useId, useMemo, useState } from 'react';
import { Link, useLocation, useNavigate, useParams } from 'react-router';
import { useTranslation } from 'react-i18next';
import { FileText } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import { Hint } from '@/components/hint';
import { LeaveSection, MemberForm, useSubmitError } from '@/components/member-form';
import { DataExportPanel } from '@/components/data-export-panel';
import { MemberDepartmentsSection } from '@/components/member-departments';
import { MemberGroupsSection } from '@/components/member-groups';
import { MemberEraseSection } from '@/components/member-erase-section';
import { MemberMailObjection } from '@/components/mail-objection';
import { Forbidden } from '@/components/forbidden';
import { HelpLink } from '@/components/help-link';
import { PageHeading } from '@/components/page-heading';
import { PersonAccess } from '@/components/person-access';
import { useReauth } from '@/components/reauth-dialog';
import { ApiError } from '@/lib/auth';
import { useAuth } from '@/lib/auth-context';
import { RIGHT_PRIVACY_MANAGE } from '@/lib/data-export';
import { grantsHave, useGrants } from '@/lib/grants-context';
import { helpHref } from '@/lib/help';
import {
  DELIVER_PATH,
  getMemberConsent,
  MEMBER_PARAM,
  RIGHT_INBOX_MANAGE,
  setMemberConsent,
  type MemberConsent,
} from '@/lib/inbox-admin';
import {
  cancelLeave,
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
import { DETAIL_FIELDS, RIGHT_BIRTHDATE, type DetailField, type Details } from '@/lib/member-fields';
import { useApiError } from '@/lib/use-api-error';
import { usePeopleScope, usePeopleWriteScope } from './people';
import { wrapButtonClass } from '@/components/wrap-button';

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
  const navigate = useNavigate();
  const handleError = useApiError();
  const submitError = useSubmitError();
  const [page, setPage] = useState<PageState>({ state: 'loading' });
  const [attempt, setAttempt] = useState(0);
  const [notice, setNotice] = useState('');
  const membersTitleId = useId();
  const detailsTitleId = useId();
  const [hasAccount, setHasAccount] = useState<boolean | undefined>(undefined);
  const [noAccess, setNoAccess] = useState(false);
  // Within a scope the sections that need rights club-wide are not loaded.
  // Writing there needs the member only in the scope and without an account:
  // the core says so in editable, without a reason.
  const grants = useGrants();
  const writeScoped = usePeopleWriteScope(grants).length > 0;
  const scoped = usePeopleScope(grants).length > 0 || writeScoped;

  // Back to the list with the filter the person came from.
  const from = (location.state as { status?: unknown } | null)?.status;
  const listPath = isStatusFilter(from) && from !== 'active' ? `${MEMBERS_PATH}?status=${from}` : MEMBERS_PATH;

  // Coming from "Add member": say so once, then drop it from the history entry.
  const incoming = (location.state as { notice?: unknown } | null)?.notice;
  useEffect(() => {
    if (incoming !== 'created') return;
    setNotice(t('members.notice.created'));
    navigate({ pathname: location.pathname, search: location.search }, { replace: true, state: null });
  }, [incoming, location.pathname, location.search, navigate, t]);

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
  const detailsKey = member ? JSON.stringify(member.details) : '';
  const initial = useMemo<MemberInput | undefined>(
    () =>
      givenName === undefined || familyName === undefined || joinedOn === undefined
        ? undefined
        : { givenName, familyName, joinedOn, details: detailsKey ? (JSON.parse(detailsKey) as Details) : {} },
    [givenName, familyName, joinedOn, detailsKey],
  );
  // The core sends exactly the fields this account may see.
  const detailFields = useMemo(
    () => DETAIL_FIELDS.filter((f) => detailsKey && f in (JSON.parse(detailsKey) as Details)),
    [detailsKey],
  );

  async function save(values: MemberInput) {
    if (!member) return;
    setNotice('');
    try {
      const updated = await updateMember(member.id, changedFields(member, values));
      // A PATCH answers without editable; having saved, the member stays editable.
      setPage({ state: 'ready', member: { ...updated, editable: updated.editable ?? member.editable } });
      setNotice(t('members.notice.saved'));
    } catch (err) {
      const { problem, result } = submitError(err);
      if (problem === 'notFound') setPage({ state: 'notFound' });
      if (scoped && err instanceof ApiError && err.status === 403) {
        // The core gives no reason, except for an earlier joining date (date of birth).
        const rights = (err.body as { rights?: unknown } | undefined)?.rights;
        if (Array.isArray(rights) && rights.includes(RIGHT_BIRTHDATE)) return { message: t('members.scope.joinedOnBirthdate') };
        return { message: t('members.scope.notEditable') };
      }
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
      // The core also refuses when the member's account holds roles the
      // person may not withdraw; it does not say which case it is.
      if (err instanceof ApiError && err.status === 403 && err.code === 'forbidden') {
        return { message: t('members.leave.forbidden') };
      }
      if (err instanceof ApiError && err.status === 409 && err.code === 'last_admin') {
        return { message: t('members.leave.lastAdmin') };
      }
      return result;
    }
  }

  async function cancel() {
    if (!member) return;
    setNotice('');
    try {
      setPage({ state: 'ready', member: await cancelLeave(member.id) });
      setNotice(t('members.leave.cancelDone'));
    } catch (err) {
      if (err instanceof ApiError && err.status === 409 && err.code === 'member_left') {
        // The leaving day has come meanwhile: show the member as it is now,
        // before the section decides where the focus goes.
        try {
          setPage({ state: 'ready', member: await getMember(member.id) });
        } catch {
          setAttempt((n) => n + 1);
        }
        return { message: t('members.leave.cancelLeft') };
      }
      const { problem, result } = submitError(err);
      if (problem === 'notFound') setPage({ state: 'notFound' });
      // As when recording: the core does not say whether the right is
      // missing or the account holds roles the person may not withdraw.
      if (err instanceof ApiError && err.status === 403 && err.code === 'forbidden') {
        return { message: t('members.leave.cancelForbidden') };
      }
      return result;
    }
  }

  if (page.state === 'forbidden') return <Forbidden />;

  const personName = member ? t('people.name', { given: member.givenName, family: member.familyName }) : '';

  return (
    <div className="flex max-w-2xl flex-col gap-6">
      {/* The tab title never holds the name: it ends up in the browser history. */}
      <PageHeading documentTitle={t('people.documentTitle')}>{member && !scoped ? personName : t('members.edit.title')}</PageHeading>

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

      {page.state === 'error' && (
        <div className="flex flex-col items-start gap-3">
          <p role="alert" className="text-body-large">
            {t('members.edit.error')}
          </p>
          <Button onClick={() => setAttempt((n) => n + 1)}>{t('members.list.retry')}</Button>
        </div>
      )}

      {member && initial && scoped && writeScoped && member.editable === true && (
        <>
          <MemberSummary member={member} />
          <MemberForm
            initial={initial}
            submitLabel={t('members.edit.submit')}
            requireChange
            cancelTo={listPath}
            onSubmit={save}
            detailFields={detailFields}
          />
          <MemberDepartmentsSection member={member} />
        </>
      )}

      {member && initial && scoped && !(writeScoped && member.editable === true) && (
        <>
          <MemberSummary member={member} />
          <MemberReadOnly member={member} detailFields={detailFields} writeScoped={writeScoped} />
          <MemberDepartmentsSection member={member} readOnly />
          <Button asChild variant="outline" className="self-start">
            <Link to={listPath}>{t('members.scope.back')}</Link>
          </Button>
        </>
      )}

      {member && initial && !scoped && (
        <>
          <MemberSummary member={member} />
          <section aria-labelledby={membersTitleId} className="flex flex-col gap-4" data-person-membership="">
            <h2 id={membersTitleId} className="text-title-large">
              {t('people.membership.title')}
            </h2>
            <MemberDepartmentsSection member={member} nested />
            <MemberGroupsSection member={member} name={personName} nested withoutAccess={noAccess} />
          </section>
          <PersonAccess member={member} name={personName} onAccount={setHasAccount} onNoAccess={setNoAccess} />
          <section aria-labelledby={detailsTitleId} className="flex flex-col gap-4" data-person-details="">
            <h2 id={detailsTitleId} className="text-title-large">
              {t('people.details.title')}
            </h2>
            <MemberForm
              initial={initial}
              submitLabel={t('members.edit.submit')}
              requireChange
              cancelTo={listPath}
              onSubmit={save}
              detailFields={detailFields}
            />
          </section>
          <LeaveSection
            leftOn={member.leftOn}
            status={member.status}
            onLeave={leave}
            onCancelLeave={cancel}
            hasAccount={hasAccount}
          />
          <DeliverySection member={member} />
          <DataExportSection member={member} />
          <MemberEraseSection memberId={member.id} />
        </>
      )}
    </div>
  );
}

/**
 * Name and further details as text, for whoever may only read the member.
 * writeScoped: the account writes within a scope, but not this member; the
 * text says who can, never why (another department or an account stay hidden).
 */
function MemberReadOnly({
  member,
  detailFields,
  writeScoped,
}: {
  member: Member;
  detailFields: readonly DetailField[];
  writeScoped: boolean;
}) {
  const { t } = useTranslation();
  const rows: [string, string][] = [
    [t('members.form.givenName'), member.givenName],
    [t('members.form.familyName'), member.familyName],
    ...detailFields.flatMap((f): [string, string][] => {
      const v = member.details[f];
      return v ? [[t(`memberFields.label.${f}`), v]] : [];
    }),
  ];
  return (
    <section aria-label={t('members.scope.details')} className="rounded-large bg-surface-container-low p-4" data-member-read-only="">
      <p role="note" className="mb-3 rounded-medium bg-secondary-container p-3 text-body-medium text-on-secondary-container">
        {t(writeScoped ? 'members.scope.notEditable' : 'members.scope.readOnly')}
      </p>
      <dl className="flex flex-col gap-3">
        {rows.map(([label, value]) => (
          <div key={label} className="flex flex-col">
            <dt className="text-body-medium text-on-surface-variant">{label}</dt>
            <dd className="text-body-large wrap-anywhere">{value}</dd>
          </div>
        ))}
      </dl>
      <div className="mt-3">
        <HelpLink href={helpHref('abteilungen', 'abteilungsleitung')}>{t('members.scope.help')}</HelpLink>
      </div>
    </section>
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
      <MemberMailObjection memberId={member.id} />
    </section>
  );
}

/**
 * "Data access report" of the member (Art. 15 GDPR): the same control as on
 * the own page, for whoever holds core.privacy.manage.
 */
function DataExportSection({ member }: { member: Member }) {
  const { t } = useTranslation();
  const grants = useGrants();
  const { auth } = useAuth();
  const totp = auth.state === 'ready' && auth.status.account?.factors?.totp === true;
  const { withReauth, dialog } = useReauth(totp);
  const titleId = useId();
  if (!grantsHave(grants, RIGHT_PRIVACY_MANAGE)) return null;
  return (
    <section aria-labelledby={titleId} className="flex flex-col gap-3 rounded-large bg-surface-container-low p-4" data-export-section="">
      <h2 id={titleId} className="text-title-large">
        {t('dataExport.member.title')}
      </h2>
      <p className="text-body-medium">{t('dataExport.member.intro')}</p>
      <DataExportPanel target={{ member: member.id }} withReauth={withReauth} />
      {dialog}
    </section>
  );
}

type ConsentLoad = { state: 'loading' } | { state: 'error' } | { state: 'ready'; consent: MemberConsent };

/**
 * "Digital delivery": whether the member gets documents in the portal, since
 * when and whether the consent came from the portal or a paper form, with
 * entering a paper consent or its withdrawal (each asked once more) and a
 * link to deliver a document to this member. Only with core.inbox.manage.
 */
function DeliverySection({ member }: { member: Member }) {
  const grants = useGrants();
  if (!grantsHave(grants, RIGHT_INBOX_MANAGE)) return null;
  return <DeliveryState member={member} />;
}

function DeliveryState({ member }: { member: Member }) {
  const { t, i18n } = useTranslation();
  const handleError = useApiError();
  const titleId = useId();
  const [load, setLoad] = useState<ConsentLoad>({ state: 'loading' });
  const [attempt, setAttempt] = useState(0);
  const [confirming, setConfirming] = useState(false);
  const [busy, setBusy] = useState(false);
  const [status, setStatus] = useState('');
  const [error, setError] = useState('');

  useEffect(() => {
    const controller = new AbortController();
    setLoad({ state: 'loading' });
    getMemberConsent(member.id, controller.signal).then(
      (consent) => !controller.signal.aborted && setLoad({ state: 'ready', consent }),
      (err: unknown) => {
        if (controller.signal.aborted) return;
        handleError(err);
        setLoad({ state: 'error' });
      },
    );
    return () => controller.abort();
  }, [member.id, attempt, handleError]);

  async function change(given: boolean) {
    if (busy) return;
    setBusy(true);
    setStatus('');
    setError('');
    try {
      const consent = await setMemberConsent(member.id, given);
      setLoad({ state: 'ready', consent });
      setConfirming(false);
      setStatus(t(given ? 'inboxAdmin.member.enteredDone' : 'inboxAdmin.member.withdrawnDone'));
    } catch (err) {
      handleError(err);
      setError(t(err instanceof ApiError && err.status === 403 ? 'inboxAdmin.error.forbidden' : 'inboxAdmin.error.generic'));
    } finally {
      setBusy(false);
    }
  }

  const left = member.status === 'left';
  const day = (d: Date) => new Intl.DateTimeFormat(i18n.language, { dateStyle: 'long' }).format(d);
  const consent = load.state === 'ready' ? load.consent : undefined;

  return (
    <section aria-labelledby={titleId} className="flex flex-col items-start gap-3 rounded-large bg-surface-container-low p-4" data-delivery-section="">
      <h2 id={titleId} className="text-title-large">
        {t('inboxAdmin.member.title')}
      </h2>
      {load.state === 'loading' && (
        <p role="status" className="text-body-medium">
          {t('inboxAdmin.member.loading')}
        </p>
      )}
      {load.state === 'error' && (
        <div className="flex flex-col items-start gap-3">
          <p role="alert" className="text-body-medium">
            {t('inboxAdmin.member.loadError')}
          </p>
          <Button variant="outline" onClick={() => setAttempt((n) => n + 1)}>
            {t('members.list.retry')}
          </Button>
        </div>
      )}
      {consent && (
        <p className="text-body-large">
          {consent.given
            ? t(consent.by === 'admin' ? 'inboxAdmin.member.onPaper' : 'inboxAdmin.member.inPortal', {
                date: consent.since ? day(consent.since) : '–',
              })
            : t('inboxAdmin.member.off')}
        </p>
      )}
      {consent && !confirming && (consent.given || !left) && (
        <Hint name={consent.given ? 'inbox.withdrawMember' : 'inbox.enterConsent'}>
          <Button variant="outline" className={wrapButtonClass} onClick={() => setConfirming(true)}>
            {t(consent.given ? 'inboxAdmin.member.withdraw' : 'inboxAdmin.member.enter')}
          </Button>
        </Hint>
      )}
      {consent && confirming && (
        <div className="flex flex-col items-start gap-2">
          <p className="text-body-large">
            {t(consent.given ? 'inboxAdmin.member.withdrawConfirm' : 'inboxAdmin.member.enterConfirm')}
          </p>
          <div className="flex max-w-full flex-wrap gap-2">
            <Button className={wrapButtonClass} aria-disabled={busy || undefined} onClick={() => void change(!consent.given)}>
              {t(consent.given ? 'inboxAdmin.member.withdrawYes' : 'inboxAdmin.member.enterYes')}
            </Button>
            <Button variant="ghost" className={wrapButtonClass} onClick={() => setConfirming(false)}>
              {t('inboxAdmin.member.cancel')}
            </Button>
          </div>
        </div>
      )}
      {!left && (
        <Button asChild variant="ghost" className={wrapButtonClass}>
          <Link to={`${DELIVER_PATH}?${MEMBER_PARAM}=${encodeURIComponent(member.id)}`}>
            <FileText aria-hidden="true" />
            {t('inboxAdmin.member.deliver')}
          </Link>
        </Button>
      )}
      <div aria-live="polite" aria-atomic="true" className="text-body-medium empty:hidden">
        {status}
      </div>
      <div aria-live="polite" aria-atomic="true" className="text-body-medium text-error empty:hidden">
        {error}
      </div>
    </section>
  );
}
