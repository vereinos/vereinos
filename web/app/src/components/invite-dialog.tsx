import { useEffect, useId, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link } from 'react-router';
import { Copy, Send } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { inviteMailResult, type InviteMailResult, type InviteMailStatus, type IssuedInvite } from '@/lib/accounts';
import { ApiError } from '@/lib/auth';
import { MAIL_PATH, SEND_ERRORS, type SendErrorCode } from '@/lib/mail';
import { MEMBERS_PATH } from '@/lib/members';
import { Dialog } from './dialog';
import { QRCode } from './qr-code';

/** How often and how long the dialog asks for the mail sent in the background. */
export const MAIL_POLL_MS = 3_000;
export const MAIL_POLL_MAX = 40; // 2 minutes

/**
 * Follows the mail of a queued invitation: every MAIL_POLL_MS until it has
 * ended, for MAIL_POLL_MAX rounds at most; then timedOut. An invitation the
 * core no longer knows (404) counts as unknown. A failed request is asked
 * again in the next round.
 */
function useMailProgress(invite: IssuedInvite | null): { live: InviteMailResult | null; timedOut: boolean } {
  const [live, setLive] = useState<InviteMailResult | null>(null);
  const [timedOut, setTimedOut] = useState(false);
  const id = invite?.mail === 'queued' ? invite.id : null;
  useEffect(() => {
    setLive(null);
    setTimedOut(false);
    if (!id) return;
    const controller = new AbortController();
    let rounds = 0;
    let busy = false;
    const timer = setInterval(() => {
      if (busy) return;
      rounds++;
      busy = true;
      inviteMailResult(id, controller.signal).then(
        (r) => {
          busy = false;
          if (controller.signal.aborted) return;
          setLive(r);
          if (r.status !== 'queued' && r.status !== 'retrying') clearInterval(timer);
          else if (rounds >= MAIL_POLL_MAX) {
            clearInterval(timer);
            setTimedOut(true);
          }
        },
        (err: unknown) => {
          busy = false;
          if (controller.signal.aborted) return;
          if (err instanceof ApiError && err.status === 404) {
            clearInterval(timer);
            setLive({ status: 'unknown', retryAt: null });
          } else if (rounds >= MAIL_POLL_MAX) {
            clearInterval(timer);
            setTimedOut(true);
          }
        },
      );
    }, MAIL_POLL_MS);
    return () => {
      controller.abort();
      clearInterval(timer);
    };
  }, [id]);
  return { live, timedOut };
}

/** Formats an RFC 3339 time as time of day in the UI language. */
function formatTime(iso: string, language: string): string {
  return new Intl.DateTimeFormat(language, { timeStyle: 'short' }).format(new Date(iso));
}

/** Formats an RFC 3339 time as date and time in the UI language. */
export function formatDateTime(iso: string, language: string): string {
  return new Intl.DateTimeFormat(language, { dateStyle: 'medium', timeStyle: 'short' }).format(new Date(iso));
}

/**
 * The step of the invitation dialog: ask whether the link goes by mail
 * (only when it can), or show the new link with the result of the mail.
 * reason says why no mail was offered; addressFromScope that a department
 * leader set the address last, so the dialog asks to check it first.
 */
export type InviteStep =
  | { step: 'ask'; addressFromScope?: boolean }
  | { step: 'issued'; invite: IssuedInvite; reason?: InviteMailStatus['reason'] };

/**
 * What the dialog says about the mail: the text, whether it worked and
 * which link to the mailbox page fits (for core.club.write only). The
 * server's error goes into the text only for those who can fix it.
 */
function mailOutcome(
  t: (key: string, options?: Record<string, unknown>) => string,
  mail: string | undefined,
  reason: InviteMailStatus['reason'] | undefined,
  canSetupMail: boolean,
  retryAfter: number | undefined,
): { ok: boolean; text: string; setup?: 'setup' | 'check'; member?: boolean } | null {
  const why = mail ?? reason ?? undefined;
  switch (why) {
    case undefined:
      return null;
    case 'queued':
      return { ok: true, text: t('accounts.inviteDialog.mail.queued') };
    case 'revoked':
      return { ok: false, text: t('accounts.inviteDialog.mail.revoked') };
    case 'interrupted':
      return { ok: false, text: t('accounts.inviteDialog.mail.interrupted') };
    case 'unknown':
      return { ok: true, text: t('accounts.inviteDialog.mail.unknown') };
    case 'sent':
      return { ok: true, text: t('accounts.inviteDialog.mail.sent') };
    case 'no_address':
      return { ok: false, text: t('accounts.inviteDialog.mail.noAddress'), member: true };
    case 'not_configured':
      return { ok: false, text: t('accounts.inviteDialog.mail.notConfigured'), setup: 'setup' };
    case 'password_missing':
      return {
        ok: false,
        text: t('accounts.inviteDialog.mail.passwordMissing', {
          path: [t('nav.admin'), t('nav.club'), t('mail.menu')].join(' → '),
        }),
        setup: 'check',
      };
    case 'rate_limited':
      return {
        ok: false,
        text: retryAfter
          ? t('accounts.inviteDialog.mail.rateLimitedWait', { count: Math.max(1, Math.ceil(retryAfter / 60)) })
          : t('accounts.inviteDialog.mail.rateLimited'),
      };
  }
  const code: SendErrorCode = SEND_ERRORS.includes(why as SendErrorCode) ? (why as SendErrorCode) : 'failed';
  const failed = t('accounts.inviteDialog.mail.failed');
  return { ok: false, text: canSetupMail ? `${failed} ${t(`mail.test.error.${code}`)}` : failed, setup: 'check' };
}

/**
 * Creates and shows a new invitation link once: to copy or to scan. When
 * the club's mailbox and the member's address are there, it first offers
 * to send the link by mail: on by default, off when a department leader
 * set the address last (see InviteStep). The core keeps only the
 * link's hash, so closing the dialog loses the link for good.
 */
export function InviteDialog({
  state,
  busy,
  canSetupMail,
  onCreate,
  onClose,
}: {
  state: InviteStep | null;
  busy: boolean;
  /** Whether the account may set up the club's mailbox (core.club.write): then the dialog links there. */
  canSetupMail: boolean;
  /** Creates the invitation, sent by mail or not. */
  onCreate: (sendMail: boolean) => void;
  onClose: () => void;
}) {
  const { t } = useTranslation();
  const [sendMail, setSendMail] = useState(true);
  const hintId = useId();
  const fromScope = state?.step === 'ask' && state.addressFromScope === true;

  useEffect(() => {
    if (fromScope) setSendMail(false);
  }, [fromScope]);

  function close() {
    setSendMail(true);
    onClose();
  }

  return (
    <Dialog
      open={state !== null}
      title={t(state?.step === 'ask' ? 'accounts.inviteDialog.askTitle' : 'accounts.inviteDialog.title')}
      onClose={close}
      step={state?.step}
    >
      {state?.step === 'ask' && (
        <>
          <p className="text-body-medium">{t('accounts.inviteDialog.intro')}</p>
          {fromScope && (
            <p role="note" className="rounded-medium bg-tertiary-container p-3 text-body-medium text-on-tertiary-container" data-address-from-scope="">
              {t('accounts.inviteDialog.addressFromScope')}
            </p>
          )}
          <label className="flex min-h-12 cursor-pointer items-center justify-between gap-3 rounded-small px-2 hover:bg-on-surface/8">
            <span className="text-body-large">{t('accounts.inviteDialog.sendMail')}</span>
            <input
              type="checkbox"
              role="switch"
              checked={sendMail}
              aria-describedby={hintId}
              onChange={() => setSendMail((v) => !v)}
              className="size-5 shrink-0 accent-primary"
            />
          </label>
          <p id={hintId} className="px-2 text-body-medium text-on-surface-variant">
            {t('accounts.inviteDialog.sendMailHint')}
          </p>
          <div className="flex flex-wrap justify-end gap-2">
            <Button variant="ghost" onClick={close}>
              {t('accounts.inviteDialog.cancel')}
            </Button>
            <Button aria-disabled={busy || undefined} onClick={() => !busy && onCreate(sendMail)}>
              <Send aria-hidden="true" />
              {t(sendMail ? 'accounts.inviteDialog.createAndSend' : 'accounts.inviteDialog.create')}
            </Button>
          </div>
          <p role="status" className="text-body-medium empty:hidden">
            {busy ? t(sendMail ? 'accounts.inviteDialog.creatingAndSending' : 'accounts.inviteDialog.creating') : ''}
          </p>
        </>
      )}
      {state?.step === 'issued' && (
        <>
          <IssuedInvitePanel invite={state.invite} reason={state.reason} canSetupMail={canSetupMail} onLeave={close} />
          <div className="flex justify-end">
            <Button onClick={close}>{t('accounts.inviteDialog.done')}</Button>
          </div>
        </>
      )}
    </Dialog>
  );
}

/**
 * A new invitation shown this once: how its mail went, the link to copy,
 * the QR code and until when it is valid. Shared by the invitation dialog
 * and the end of the assistant "Person einrichten". onLeave runs when a
 * link inside leads away (to the person's page).
 */
export function IssuedInvitePanel({
  invite,
  reason,
  canSetupMail,
  onLeave,
}: {
  invite: IssuedInvite;
  reason?: InviteMailStatus['reason'];
  canSetupMail: boolean;
  onLeave?: () => void;
}) {
  const { t, i18n } = useTranslation();
  const [copied, setCopied] = useState('');
  const linkId = useId();

  async function copy() {
    try {
      await navigator.clipboard.writeText(invite.link);
      setCopied(t('accounts.inviteDialog.copied'));
    } catch {
      setCopied(t('accounts.inviteDialog.copyFailed'));
    }
  }

  const { live, timedOut } = useMailProgress(invite);
  let outcome = mailOutcome(t, live?.status ?? invite.mail, reason, canSetupMail, invite.retryAfter);
  if (live?.status === 'retrying') {
    outcome = {
      ok: true,
      // A time already past would read as a promise not kept: "soon" then.
      text:
        live.retryAt && new Date(live.retryAt).getTime() > Date.now()
          ? t('accounts.inviteDialog.mail.retryingAt', { time: formatTime(live.retryAt, i18n.language) })
          : t('accounts.inviteDialog.mail.retrying'),
    };
  }
  if (timedOut) outcome = { ok: true, text: t('accounts.inviteDialog.mail.timedOut') };
  // The texts of the background are for the end of the mail, so a reader
  // hears them once instead of at every round.
  const pending = invite.mail === 'queued' && !timedOut && (!live || live.status === 'queued' || live.status === 'retrying');

  return (
    <>
      {outcome && (
        <div
          role={outcome.ok ? 'status' : 'alert'}
          aria-busy={pending || undefined}
          data-mail-state={live?.status ?? invite.mail}
          className={
            outcome.ok
              ? 'flex flex-col gap-1 rounded-medium bg-secondary-container p-3 text-body-medium text-on-secondary-container'
              : 'flex flex-col gap-1 rounded-medium bg-error-container p-3 text-body-medium text-on-error-container'
          }
        >
          <p>{outcome.text}</p>
          {!outcome.ok && live?.status !== 'revoked' && <p>{t('accounts.inviteDialog.mail.passOn')}</p>}
          {outcome.member && (
            <Link
              to={`${MEMBERS_PATH}/${encodeURIComponent(invite.memberId)}`}
              onClick={onLeave}
              className="inline-flex min-h-12 items-center underline underline-offset-4"
            >
              {t('accounts.inviteDialog.mail.toMember')}
            </Link>
          )}
          {outcome.setup && canSetupMail && (
            <Link to={MAIL_PATH} className="inline-flex min-h-12 items-center underline underline-offset-4">
              {t(outcome.setup === 'setup' ? 'accounts.inviteDialog.mail.setup' : 'accounts.inviteDialog.mail.check')}
            </Link>
          )}
        </div>
      )}
      <p className="text-body-medium">{t('accounts.inviteDialog.intro')}</p>
      <p role="note" className="rounded-medium bg-tertiary-container p-3 text-body-medium text-on-tertiary-container">
        {t('accounts.inviteDialog.once')}
      </p>
      <div className="flex flex-col gap-1">
        <label htmlFor={linkId} className="text-body-medium text-on-surface-variant">
          {t('accounts.inviteDialog.linkLabel')}
        </label>
        <input
          id={linkId}
          readOnly
          value={invite.link}
          onFocus={(e) => e.currentTarget.select()}
          translate="no"
          spellCheck={false}
          className="min-h-14 w-full rounded-extra-small border border-outline bg-transparent px-4 font-mono text-body-medium text-on-surface focus-visible:outline-2 focus-visible:outline-solid focus-visible:-outline-offset-2 focus-visible:outline-primary"
        />
      </div>
      <Button variant="outline" className="self-start" onClick={() => void copy()}>
        <Copy aria-hidden="true" />
        {t('accounts.inviteDialog.copy')}
      </Button>
      <p aria-live="polite" className="text-body-small text-on-surface-variant empty:hidden">
        {copied}
      </p>
      <div className="flex justify-center">
        <QRCode size={invite.qr.size} modules={invite.qr.modules} label={t('accounts.inviteDialog.qrLabel')} />
      </div>
      <p className="text-body-medium">{t('accounts.inviteDialog.expires', { date: formatDateTime(invite.expiresAt, i18n.language) })}</p>
    </>
  );
}
