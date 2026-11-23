import { useEffect, useId, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { MailX } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { ConfirmDialog } from '@/components/department-dialogs';
import { ReauthCancelled, useReauth } from '@/components/reauth-dialog';
import { wrapButtonClass } from '@/components/wrap-button';
import { ApiError } from '@/lib/auth';
import { useAuth } from '@/lib/auth-context';
import {
  getMemberObjection,
  getOwnObjection,
  objectForMember,
  objectOwn,
  withdrawMemberObjection,
  withdrawOwnObjection,
  type MemberObjection,
  type Objection,
} from '@/lib/broadcast';
import { useApiError } from '@/lib/use-api-error';

const day = (iso: string, language: string) => new Intl.DateTimeFormat(language, { dateStyle: 'long' }).format(new Date(iso));

type Own = { state: 'loading' } | { state: 'hidden' } | { state: 'error' } | { state: 'ready'; objection: Objection | null };

/**
 * "Club mail" on the own data page: a switch that objects to club mail
 * (off) or withdraws the objection (on). Hidden when the account is not
 * linked to a member (404). Mandatory notices still arrive.
 */
export function OwnMailObjection() {
  const { t, i18n } = useTranslation();
  const handleError = useApiError();
  const [own, setOwn] = useState<Own>({ state: 'loading' });
  const [busy, setBusy] = useState(false);
  const [status, setStatus] = useState('');
  const [error, setError] = useState('');
  const [attempt, setAttempt] = useState(0);
  const titleId = useId();
  const hintId = useId();

  useEffect(() => {
    const controller = new AbortController();
    setOwn({ state: 'loading' });
    getOwnObjection(controller.signal).then(
      (objection) => !controller.signal.aborted && setOwn({ state: 'ready', objection }),
      (err: unknown) => {
        if (controller.signal.aborted) return;
        if (err instanceof ApiError && err.status === 404) {
          setOwn({ state: 'hidden' });
          return;
        }
        handleError(err);
        setOwn({ state: 'error' });
      },
    );
    return () => controller.abort();
  }, [handleError, attempt]);

  async function toggle(receive: boolean) {
    if (busy) return;
    setBusy(true);
    setStatus('');
    setError('');
    try {
      if (receive) {
        await withdrawOwnObjection();
        setOwn({ state: 'ready', objection: null });
      } else {
        setOwn({ state: 'ready', objection: await objectOwn() });
      }
      setStatus(t(receive ? 'broadcast.objection.on' : 'broadcast.objection.off'));
    } catch (err) {
      const problem = handleError(err);
      if (problem !== 'unauthenticated') setError(t('broadcast.objection.error'));
    } finally {
      setBusy(false);
    }
  }

  if (own.state === 'hidden') return null;
  return (
    <section aria-labelledby={titleId} className="flex flex-col gap-2 rounded-large bg-surface-container-low p-4" data-mail-objection="">
      <h2 id={titleId} className="text-title-large">
        {t('broadcast.objection.title')}
      </h2>
      {own.state === 'loading' && (
        <p role="status" className="text-body-medium">
          {t('broadcast.objection.loading')}
        </p>
      )}
      {own.state === 'error' && (
        <div className="flex flex-col items-start gap-2">
          <p role="alert" className="text-body-medium text-error">
            {t('broadcast.objection.loadError')}
          </p>
          <Button variant="outline" className={wrapButtonClass} onClick={() => setAttempt((n) => n + 1)}>
            {t('broadcast.objection.retry')}
          </Button>
        </div>
      )}
      {own.state === 'ready' && (
        <label className="flex min-h-12 cursor-pointer items-center justify-between gap-3 rounded-small px-2 hover:bg-on-surface/8">
          <span className="text-body-large">{t('broadcast.objection.label')}</span>
          <input
            type="checkbox"
            role="switch"
            checked={own.objection === null}
            aria-describedby={hintId}
            aria-disabled={busy || undefined}
            onChange={() => void toggle(own.objection !== null)}
            className="size-5 shrink-0 accent-primary"
          />
        </label>
      )}
      {own.state === 'ready' && own.objection && (
        <p className="px-2 text-body-medium">{t('broadcast.objection.since', { date: day(own.objection.since, i18n.language) })}</p>
      )}
      <p id={hintId} className="px-2 text-body-medium text-on-surface-variant">
        {t('broadcast.objection.hint')}
      </p>
      <div aria-live="polite" aria-atomic="true" className="px-2 text-body-medium empty:hidden">
        {status}
      </div>
      <div aria-live="assertive" aria-atomic="true" className="px-2 text-body-medium text-error empty:hidden">
        {error}
      </div>
    </section>
  );
}

/**
 * "Unsubscribed from club mail since …" on the member page. Says nothing
 * without the right to read or outside the scope (403/404) or on errors.
 * What it offers follows the core only: can_set (core.members.write
 * covering the member, with or without account) records an objection on
 * the member's request, with a confirmation; can_withdraw (club-wide, an
 * objection the administration recorded) withdraws it after a fresh
 * confirmation. One the member set itself (link, own account) only the
 * member withdraws (Art. 21 GDPR).
 */
export function MemberMailObjection({ memberId }: { memberId: string }) {
  const { t, i18n } = useTranslation();
  const handleError = useApiError();
  const { auth } = useAuth();
  const totp = auth.state === 'ready' && auth.status.account?.factors?.totp === true;
  const { withReauth, dialog } = useReauth(totp);
  const [objection, setObjection] = useState<Objection | null>(null);
  const [may, setMay] = useState<Omit<MemberObjection, 'objection'>>({ canSet: false, canWithdraw: false, hasAccount: false });
  const [loaded, setLoaded] = useState(false);
  const [confirm, setConfirm] = useState(false);
  const [busy, setBusy] = useState(false);
  const [status, setStatus] = useState('');
  const [error, setError] = useState('');

  useEffect(() => {
    const controller = new AbortController();
    setObjection(null);
    setLoaded(false);
    getMemberObjection(memberId, controller.signal).then(
      ({ objection: o, ...rest }) => {
        if (controller.signal.aborted) return;
        setObjection(o);
        setMay(rest);
        setLoaded(true);
      },
      () => undefined,
    );
    return () => controller.abort();
  }, [memberId]);

  function failure(err: unknown, fallback: string): string {
    if (err instanceof ApiError) {
      if (err.status === 401) {
        handleError(err);
        return '';
      }
      if (err.code === 'not_admin_source') return t('broadcast.objection.admin.notAdminSource');
      if (err.code === 'forbidden') return t('broadcast.objection.admin.forbidden');
      if (err.status === 404) return t('broadcast.objection.admin.notFound');
    }
    return fallback;
  }

  async function object(): Promise<string> {
    setStatus('');
    setError('');
    try {
      setObjection(await objectForMember(memberId));
      // Whether it can be withdrawn again is the core's to say.
      getMemberObjection(memberId).then(({ objection: o, ...rest }) => {
        setObjection(o);
        setMay(rest);
      }, () => undefined);
      setConfirm(false);
      setStatus(t('broadcast.objection.admin.done'));
      return '';
    } catch (err) {
      return failure(err, t('broadcast.objection.admin.error'));
    }
  }

  async function withdraw() {
    if (busy) return;
    setBusy(true);
    setStatus('');
    setError('');
    try {
      await withReauth(() => withdrawMemberObjection(memberId));
      setObjection(null);
      setStatus(t('broadcast.objection.admin.withdrawn'));
    } catch (err) {
      if (!(err instanceof ReauthCancelled)) setError(failure(err, t('broadcast.objection.admin.withdrawError')));
    } finally {
      setBusy(false);
    }
  }

  // Without the right to read the core answers 403: nothing to show or offer.
  if (!loaded) return null;
  const canObject = may.canSet;
  const mayWithdraw = may.canWithdraw && objection?.source === 'admin';
  if (!objection && !canObject && !status) return null;
  return (
    <div className="flex flex-col items-start gap-2" data-member-mail-objection="">
      {objection && (
        <p className="flex items-start gap-2 text-body-large" data-mail-objection="">
          <MailX aria-hidden="true" className="mt-0.5 size-5 shrink-0 text-on-surface-variant" />
          {t(objection.source === 'admin' ? 'broadcast.objection.memberAdmin' : 'broadcast.objection.member', {
            date: day(objection.since, i18n.language),
          })}
        </p>
      )}
      {!objection && canObject && (
        <Button variant="outline" className={wrapButtonClass} onClick={() => setConfirm(true)}>
          <MailX aria-hidden="true" />
          {t('broadcast.objection.admin.object')}
        </Button>
      )}
      {mayWithdraw && (
        <Button variant="outline" className={wrapButtonClass} aria-disabled={busy || undefined} onClick={() => void withdraw()}>
          {t('broadcast.objection.admin.withdraw')}
        </Button>
      )}
      <div aria-live="polite" aria-atomic="true" className="text-body-medium empty:hidden">
        {status}
      </div>
      <div aria-live="assertive" aria-atomic="true" className="text-body-medium text-error empty:hidden">
        {error}
      </div>
      <ConfirmDialog
        open={confirm}
        title={t('broadcast.objection.admin.confirmTitle')}
        text={
          may.hasAccount
            ? `${t('broadcast.objection.admin.confirmText')} ${t('broadcast.objection.admin.confirmAccount')}`
            : t('broadcast.objection.admin.confirmText')
        }
        confirmLabel={t('broadcast.objection.admin.confirm')}
        onClose={() => setConfirm(false)}
        onConfirm={object}
      />
      {dialog}
    </div>
  );
}
