import { useCallback, useEffect, useState } from 'react';
import { Link, useLocation, useNavigate } from 'react-router';
import { useTranslation } from 'react-i18next';
import { Link2, Link2Off, RotateCcw, Settings, UserMinus, UserPlus } from 'lucide-react';
import { Button, buttonVariants } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import { Dialog } from '@/components/dialog';
import { HelperInviteDialog } from '@/components/helper-invite-dialog';
import { HelpLink } from '@/components/help-link';
import { formatDateTime } from '@/components/invite-dialog';
import { PageHeading } from '@/components/page-heading';
import { ReauthCancelled, useReauth } from '@/components/reauth-dialog';
import { ShareLink } from '@/components/share-link';
import { wrapButtonClass } from '@/components/wrap-button';
import { Hint } from '@/components/hint';
import { useAuth } from '@/lib/auth-context';
import { CLUB_PATH } from '@/lib/admin';
import { getClub, GUESTS_ANCHOR, RIGHT_CLUB_WRITE } from '@/lib/club';
import { useGrants } from '@/lib/grants-context';
import {
  createSignInLink,
  guestErrorKey,
  INVITE_WIZARD_KEY,
  listHelpers,
  removeHelper,
  resetHelper,
  revokeHelperInvite,
  RIGHT_GUESTS_INVITE,
  saveChoice,
  type Helper,
  type HelperInvite,
  type HelperList,
  type IssuedLink,
  type WizardChoice,
} from '@/lib/guests';
import { helpHref } from '@/lib/help';
import { hasRight } from '@/lib/roles';
import { useApiError } from '@/lib/use-api-error';
import { ConfirmDialog } from './security';

/** State a page passes along to open the assistant "Invite a helper" at once. */
export interface HelpersState {
  invite?: boolean;
}

type Load = { state: 'loading' } | { state: 'error' } | { state: 'ready'; list: HelperList };

type Open =
  | { kind: 'none' }
  | { kind: 'invite' }
  | { kind: 'link'; helper: Helper; link: IssuedLink }
  | { kind: 'reset'; helper: Helper }
  | { kind: 'remove'; helper: Helper };

const cardClass = 'flex flex-col gap-3 rounded-large bg-surface-container-low p-4 medium:p-6';

/**
 * "My helpers" of a member: guests and members who accepted an invitation,
 * open invitations, and the assistant to invite. Inviting and new links
 * show only with core.guests.invite while the administration allows guests;
 * the core checks both again.
 */
export function MyHelpersPage() {
  const { t, i18n } = useTranslation();
  const { auth } = useAuth();
  const grants = useGrants();
  const handleError = useApiError();
  const location = useLocation();
  const navigate = useNavigate();
  const account = auth.state === 'ready' ? auth.status.account : undefined;
  const totp = account?.factors?.totp === true;
  const { withReauth, dialog: reauthDialog } = useReauth(totp);
  const [load, setLoad] = useState<Load>({ state: 'loading' });
  const [guestsEnabled, setGuestsEnabled] = useState(false);
  const [clubName, setClubName] = useState('');
  const [open, setOpen] = useState<Open>({ kind: 'none' });
  const [status, setStatus] = useState('');
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);

  const mayInvite = grants.state === 'ready' && hasRight(grants.grants, RIGHT_GUESTS_INVITE);
  const canInvite = mayInvite && guestsEnabled;
  // Only a link to the switch; Verwaltung → Verein checks the right and the desktop rule itself.
  const mayAllowGuests = grants.state === 'ready' && hasRight(grants.grants, RIGHT_CLUB_WRITE);
  const share = { host: account?.displayName ?? '', club: clubName };

  const reload = useCallback(async () => {
    try {
      setLoad({ state: 'ready', list: await listHelpers() });
    } catch (err) {
      if (handleError(err) !== 'unauthenticated') setLoad({ state: 'error' });
    }
  }, [handleError]);

  useEffect(() => {
    void reload();
    const controller = new AbortController();
    getClub(controller.signal).then(
      (c) => {
        setGuestsEnabled(c.guestsEnabled === true);
        setClubName(c.name.trim());
      },
      () => setGuestsEnabled(false),
    );
    return () => controller.abort();
  }, [reload]);

  // "Continue" on the desk reminder opens the assistant once.
  useEffect(() => {
    if ((location.state as HelpersState | null)?.invite) {
      setOpen({ kind: 'invite' });
      navigate({ pathname: location.pathname }, { replace: true, state: null });
    }
  }, [location.state, location.pathname, navigate]);

  const date = (iso: string) => new Intl.DateTimeFormat(i18n.language, { dateStyle: 'medium' }).format(new Date(iso));

  async function act(action: () => Promise<unknown>, done: string) {
    if (busy) return;
    setBusy(true);
    setStatus('');
    setError('');
    try {
      await action();
      setStatus(done);
    } catch (err) {
      if (!(err instanceof ReauthCancelled)) setError(t(guestErrorKey(err)));
    } finally {
      setBusy(false);
      await reload();
    }
  }

  async function newLink(helper: Helper) {
    if (busy) return;
    setBusy(true);
    setStatus('');
    setError('');
    try {
      const link = await withReauth(() => createSignInLink(helper.id));
      setOpen({ kind: 'link', helper, link });
      void reload();
    } catch (err) {
      if (!(err instanceof ReauthCancelled)) setError(t(guestErrorKey(err)));
    } finally {
      setBusy(false);
    }
  }

  function choose(choice: WizardChoice) {
    if (account) saveChoice(INVITE_WIZARD_KEY, account.id, choice);
    setOpen({ kind: 'none' });
    setStatus(t(`helpers.invite.chosen.${choice}`));
  }

  if (account && account.member === false) {
    return (
      <div className="flex max-w-2xl flex-col gap-6">
        <header className="flex flex-col gap-2">
          <PageHeading>{t('helpers.title')}</PageHeading>
          <p className="text-body-large text-on-surface-variant">{t('helpers.noMember')}</p>
        </header>
      </div>
    );
  }

  const list = load.state === 'ready' ? load.list : { helpers: [], invites: [] };

  return (
    <div className="flex max-w-3xl flex-col gap-6">
      <header className="flex flex-col gap-2">
        <PageHeading>{t('helpers.title')}</PageHeading>
        <p className="text-body-large text-on-surface-variant">{t('helpers.intro')}</p>
        <HelpLink href={helpHref('gaeste', 'einladen')}>{t('helpers.help')}</HelpLink>
      </header>

      {canInvite ? (
        <Hint name="helpers.invite">
          <Button className={`self-start ${wrapButtonClass}`} aria-disabled={busy || undefined} onClick={() => setOpen({ kind: 'invite' })}>
            <UserPlus aria-hidden="true" />
            {t('helpers.invite.button')}
          </Button>
        </Hint>
      ) : mayInvite && mayAllowGuests ? (
        <div className="flex flex-col items-start gap-2">
          <p className="text-body-medium text-on-surface-variant">{t('helpers.guestsOffAdmin')}</p>
          <Link to={`${CLUB_PATH}#${GUESTS_ANCHOR}`} className={cn(buttonVariants({ variant: 'outline' }), wrapButtonClass)}>
            <Settings aria-hidden="true" />
            {t('helpers.guestsOffLink')}
          </Link>
        </div>
      ) : (
        <p className="text-body-medium text-on-surface-variant">
          {mayInvite ? t('helpers.guestsOff') : t('helpers.noRight')}
        </p>
      )}

      <div aria-live="polite" aria-atomic="true" className="text-body-medium empty:hidden">
        {status}
      </div>
      <div aria-live="assertive" aria-atomic="true" className="text-body-medium text-error empty:hidden">
        {error}
      </div>

      {load.state === 'loading' && (
        <p role="status" className="text-body-large">
          {t('helpers.loading')}
        </p>
      )}
      {load.state === 'error' && (
        <div className="flex flex-col items-start gap-3">
          <p role="alert" className="text-body-large">
            {t('helpers.error')}
          </p>
          <Button variant="outline" onClick={() => void reload()}>
            {t('auth.gate.retry')}
          </Button>
        </div>
      )}

      {load.state === 'ready' && (
        <>
          <section aria-labelledby="helpers-list-title" className={cardClass}>
            <h2 id="helpers-list-title" className="text-title-large">
              {t('helpers.list.title')}
            </h2>
            {list.helpers.length === 0 ? (
              <p className="text-body-medium text-on-surface-variant">{t('helpers.list.empty')}</p>
            ) : (
              <ul className="flex flex-col divide-y divide-outline-variant">
                {list.helpers.map((h) => (
                  <HelperItem
                    key={h.id}
                    helper={h}
                    date={date}
                    canInvite={canInvite}
                    busy={busy}
                    onNewLink={() => void newLink(h)}
                    onReset={() => setOpen({ kind: 'reset', helper: h })}
                    onRemove={() => setOpen({ kind: 'remove', helper: h })}
                  />
                ))}
              </ul>
            )}
          </section>

          <section aria-labelledby="helpers-invites-title" className={cardClass}>
            <h2 id="helpers-invites-title" className="text-title-large">
              {t('helpers.invites.title')}
            </h2>
            {list.invites.length === 0 ? (
              <p className="text-body-medium text-on-surface-variant">{t('helpers.invites.empty')}</p>
            ) : (
              <ul className="flex flex-col divide-y divide-outline-variant">
                {list.invites.map((i) => (
                  <InviteItem
                    key={i.id}
                    invite={i}
                    expires={formatDateTime(i.expiresAt, i18n.language)}
                    busy={busy}
                    onRevoke={() => void act(() => revokeHelperInvite(i.id), t('helpers.invites.revoked'))}
                  />
                ))}
              </ul>
            )}
          </section>
        </>
      )}

      <HelperInviteDialog
        open={open.kind === 'invite'}
        onClose={() => setOpen({ kind: 'none' })}
        onChoice={choose}
        onCreated={() => {
          if (account) saveChoice(INVITE_WIZARD_KEY, account.id, null);
          void reload();
        }}
        withReauth={withReauth}
        share={share}
      />
      <Dialog
        open={open.kind === 'link'}
        title={open.kind === 'link' ? t('helpers.newLink.title', { name: open.helper.name }) : ''}
        onClose={() => setOpen({ kind: 'none' })}
      >
        {open.kind === 'link' && (
          <>
            <ShareLink link={open.link} kind="signin" {...share} />
            <div className="flex justify-end">
              <Button onClick={() => setOpen({ kind: 'none' })}>{t('helpers.invite.done')}</Button>
            </div>
          </>
        )}
      </Dialog>
      <ConfirmDialog
        open={open.kind === 'reset'}
        title={t('helpers.reset.title')}
        text={open.kind === 'reset' ? t('helpers.reset.text', { name: open.helper.name }) : ''}
        confirm={t('helpers.reset.confirm')}
        onClose={() => setOpen({ kind: 'none' })}
        onConfirm={() => {
          if (open.kind !== 'reset') return;
          const { helper } = open;
          setOpen({ kind: 'none' });
          void act(() => resetHelper(helper.id), t('helpers.reset.done', { name: helper.name }));
        }}
      />
      <ConfirmDialog
        open={open.kind === 'remove'}
        title={t('helpers.remove.title')}
        text={open.kind === 'remove' ? t(`helpers.remove.text.${open.helper.kind}`, { name: open.helper.name }) : ''}
        confirm={t('helpers.remove.confirm')}
        onClose={() => setOpen({ kind: 'none' })}
        onConfirm={() => {
          if (open.kind !== 'remove') return;
          const { helper } = open;
          setOpen({ kind: 'none' });
          void act(() => removeHelper(helper.id), t('helpers.remove.done', { name: helper.name }));
        }}
      />
      {reauthDialog}
    </div>
  );
}

function HelperItem({
  helper: h,
  date,
  canInvite,
  busy,
  onNewLink,
  onReset,
  onRemove,
}: {
  helper: Helper;
  date: (iso: string) => string;
  canInvite: boolean;
  busy: boolean;
  onNewLink: () => void;
  onReset: () => void;
  onRemove: () => void;
}) {
  const { t, i18n } = useTranslation();
  const guest = h.kind === 'guest';
  return (
    <li className="flex flex-col gap-2 py-3">
      <p className="flex flex-wrap items-center gap-2 text-title-medium wrap-anywhere">
        {h.name}
        <span className="rounded-small bg-secondary-container px-2 text-label-medium text-on-secondary-container">
          {t(guest ? 'helpers.kind.guest' : 'helpers.kind.member')}
        </span>
      </p>
      {h.note && <p className="text-body-medium wrap-anywhere">{t('helpers.list.note', { note: h.note })}</p>}
      <p className="text-body-small text-on-surface-variant">{t('helpers.list.since', { date: date(h.since) })}</p>
      {guest && (
        <>
          {h.devices.length === 0 ? (
            <p className="text-body-medium">{t('helpers.list.noDevice')}</p>
          ) : (
            <ul className="flex flex-col gap-1">
              {h.devices.map((d, i) => (
                <li key={i} className="text-body-medium wrap-anywhere">
                  {t('helpers.list.device', { device: d.name || t('helpers.list.unknownDevice'), date: date(d.since) })}
                </li>
              ))}
            </ul>
          )}
          <p className="text-body-medium">{t(h.passkey ? 'helpers.list.passkeyYes' : 'helpers.list.passkeyNo')}</p>
          {h.linkExpiresAt && (
            <p className="text-body-medium">{t('helpers.list.openLink', { date: formatDateTime(h.linkExpiresAt, i18n.language) })}</p>
          )}
          {!h.primary && h.primaryHost && (
            <p className="text-body-small text-on-surface-variant wrap-anywhere">{t('helpers.list.primaryHost', { name: h.primaryHost })}</p>
          )}
        </>
      )}
      <div className="flex flex-wrap gap-1">
        {guest && h.primary && canInvite && (
          <Hint name="helpers.newLink">
            <Button
              variant="outline"
              className={wrapButtonClass}
              aria-label={t('helpers.newLink.label', { name: h.name })}
              aria-disabled={busy || undefined}
              onClick={onNewLink}
            >
              <Link2 aria-hidden="true" />
              {t('helpers.newLink.button')}
            </Button>
          </Hint>
        )}
        {guest && (
          <Hint name="helpers.reset">
            <Button
              variant="ghost"
              className={wrapButtonClass}
              aria-label={t('helpers.reset.label', { name: h.name })}
              aria-disabled={busy || undefined}
              onClick={onReset}
            >
              <RotateCcw aria-hidden="true" />
              {t('helpers.reset.button')}
            </Button>
          </Hint>
        )}
        <Hint name="helpers.remove">
          <Button
            variant="ghost"
            className={wrapButtonClass}
            aria-label={t('helpers.remove.label', { name: h.name })}
            aria-disabled={busy || undefined}
            onClick={onRemove}
          >
            <UserMinus aria-hidden="true" />
            {t('helpers.remove.button')}
          </Button>
        </Hint>
      </div>
    </li>
  );
}

function InviteItem({ invite, expires, busy, onRevoke }: { invite: HelperInvite; expires: string; busy: boolean; onRevoke: () => void }) {
  const { t } = useTranslation();
  const name = invite.label || t('helpers.invites.noLabel');
  return (
    <li className="flex flex-col gap-2 py-3 medium:flex-row medium:items-center medium:justify-between">
      <div className="flex min-w-0 flex-col gap-1">
        <p className="text-title-medium wrap-anywhere">{name}</p>
        <p className="text-body-small text-on-surface-variant">{t('helpers.invites.validUntil', { date: expires })}</p>
      </div>
      <Hint name="helpers.revokeInvite">
        <Button
          variant="ghost"
          className="self-start medium:self-auto"
          aria-label={t('helpers.invites.revokeLabel', { name })}
          aria-disabled={busy || undefined}
          onClick={onRevoke}
        >
          <Link2Off aria-hidden="true" />
          {t('helpers.invites.revoke')}
        </Button>
      </Hint>
    </li>
  );
}
