import { useEffect, useRef, useState, type FormEvent } from 'react';
import { Link, Navigate, useNavigate } from 'react-router';
import { useTranslation } from 'react-i18next';
import { Check, Copy, LogIn, LogOut } from 'lucide-react';
import { Button, buttonVariants } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import { GuestLayout } from '@/components/guest-layout';
import { GuestPasskeyWizard } from '@/components/guest-passkey';
import { HelpLink } from '@/components/help-link';
import { ReauthCancelled, useReauth } from '@/components/reauth-dialog';
import { TextField } from '@/components/text-field';
import { wrapButtonClass } from '@/components/wrap-button';
import { ApiError, errorKind, passkeysSupported } from '@/lib/auth';
import { useAuth } from '@/lib/auth-context';
import { useFragmentToken } from '@/lib/fragment-token';
import {
  acceptAsSignedIn,
  acceptGuestLink,
  GUEST_PATH,
  GUEST_START_PATH,
  guestErrorKey,
  loadChoice,
  PASSKEY_WIZARD_KEY,
  peekGuestLink,
  type GuestLinkInfo,
} from '@/lib/guests';
import { helpHref } from '@/lib/help';

type Peek =
  | { state: 'loading' }
  | { state: 'invalid' }
  | { state: 'error'; key: string }
  | { state: 'ready'; info: GuestLinkInfo };

/** What happened after the click. */
type Done = { state: 'none' } | { state: 'accepted' } | { state: 'joined'; host: string };

/**
 * A guest link (/gast#<token>): an invitation of a member or a new sign-in
 * link of a guest. The token comes from the fragment and stays in memory.
 * peek on opening only says what the link is; accept goes out only on the
 * click and only once. In the built-in browser of a messenger the page first
 * offers to open the link in the real browser. Outside the guard: anyone
 * with the link reaches it, signed in or not.
 */
export function GuestAcceptPage() {
  const { t } = useTranslation();
  const { auth, refresh, signOut } = useAuth();
  const navigate = useNavigate();
  const token = useFragmentToken();
  const [peek, setPeek] = useState<Peek>(token ? { state: 'loading' } : { state: 'invalid' });
  const [attempt, setAttempt] = useState(0);
  const [skipInApp, setSkipInApp] = useState(false);
  const [name, setName] = useState('');
  const [nameError, setNameError] = useState('');
  const [message, setMessage] = useState('');
  const [busy, setBusy] = useState(false);
  const [done, setDone] = useState<Done>({ state: 'none' });
  // The state above reaches the handlers only after a render; a quick
  // double click must not redeem twice. Stays set once the link is used.
  const inFlight = useRef(false);

  const member = auth.state === 'ready' && auth.status.authenticated ? auth.status.account : undefined;
  const signedInName = member?.displayName ?? (auth.state === 'guest' ? auth.me.displayName : undefined);
  const { withReauth, dialog: reauthDialog } = useReauth(member?.factors?.totp === true);

  useEffect(() => {
    if (!token) return;
    let active = true;
    setPeek({ state: 'loading' });
    peekGuestLink(token).then(
      (info) => active && setPeek({ state: 'ready', info }),
      (err: unknown) => {
        if (!active) return;
        if (err instanceof ApiError && err.code === 'invalid_token') setPeek({ state: 'invalid' });
        else setPeek({ state: 'error', key: guestErrorKey(err) });
      },
    );
    return () => {
      active = false;
    };
  }, [token, attempt]);

  function report(err: unknown) {
    if (err instanceof ApiError && err.code === 'invalid_token') {
      setPeek({ state: 'invalid' });
    } else if (err instanceof ApiError && err.code === 'invalid') {
      const reason = err.fields.display_name ?? 'invalid_chars';
      setNameError(t(`auth.setup.nameErrors.${reason}`, t('auth.setup.nameErrors.invalid_chars')));
      setMessage(t('auth.error.invalidInput'));
    } else {
      setMessage(t(guestErrorKey(err)));
    }
  }

  async function accept(e: FormEvent, info: GuestLinkInfo) {
    e.preventDefault();
    if (inFlight.current) return;
    setMessage('');
    if (info.kind === 'invite' && !name.trim()) {
      setNameError(t('auth.setup.nameErrors.required'));
      setMessage(t('auth.setup.checkFields'));
      return;
    }
    setNameError('');
    inFlight.current = true;
    setBusy(true);
    let used = false;
    try {
      await acceptGuestLink(token, info.kind === 'invite' ? name.trim() : undefined);
      used = true;
      await refresh();
      setDone({ state: 'accepted' });
    } catch (err) {
      report(err);
    } finally {
      if (!used) inFlight.current = false;
      setBusy(false);
    }
  }

  async function acceptSignedIn() {
    if (inFlight.current) return;
    inFlight.current = true;
    setBusy(true);
    setMessage('');
    let used = false;
    try {
      const host = await withReauth(() => acceptAsSignedIn(token));
      used = true;
      if (auth.state === 'guest') navigate(GUEST_START_PATH, { replace: true });
      else setDone({ state: 'joined', host: host.name });
    } catch (err) {
      if (!(err instanceof ReauthCancelled)) report(err);
    } finally {
      if (!used) inFlight.current = false;
      setBusy(false);
    }
  }

  async function newGuestAccount() {
    if (busy) return;
    setBusy(true);
    setMessage('');
    try {
      await signOut();
    } catch (err) {
      setMessage(t(`auth.error.${errorKind(err)}`));
    } finally {
      setBusy(false);
    }
  }

  const docTitle = t('guests.accept.docTitle');

  if (done.state === 'accepted') {
    const account = auth.state === 'guest' ? auth.me.id : '';
    if (!account || !passkeysSupported() || loadChoice(PASSKEY_WIZARD_KEY, account) === 'notNow') {
      return <Navigate to={GUEST_START_PATH} replace />;
    }
    return (
      <GuestLayout title={t('guests.accept.acceptedTitle')} docTitle={docTitle} menu={false}>
        <p className="text-body-large">{t('guests.accept.acceptedText')}</p>
        <GuestPasskeyWizard open account={account} onDone={() => navigate(GUEST_START_PATH, { replace: true })} />
      </GuestLayout>
    );
  }

  if (done.state === 'joined') {
    return (
      <GuestLayout title={t('guests.accept.joinedTitle')} docTitle={docTitle} step="joined" menu={false}>
        <p className="text-body-large wrap-anywhere">{t('guests.accept.joinedText', { host: done.host })}</p>
        <Link to="/" className={cn(buttonVariants(), 'self-start', wrapButtonClass)}>
          {t('guests.accept.toDesk')}
        </Link>
      </GuestLayout>
    );
  }

  if (peek.state === 'invalid') {
    return (
      <GuestLayout title={t('guests.accept.invalidTitle')} docTitle={docTitle} step="invalid" menu={false}>
        <p role="alert" className="text-body-large">
          {t('guests.error.invalid_token')}
        </p>
        <HelpLink href={helpHref('gaeste', 'neuer-link')}>{t('guests.accept.help')}</HelpLink>
      </GuestLayout>
    );
  }

  if (peek.state === 'error') {
    return (
      <GuestLayout title={t('guests.accept.errorTitle')} docTitle={docTitle} step="error" menu={false}>
        <p role="alert" className="text-body-large">
          {t(peek.key)}
        </p>
        <Button className="self-start" onClick={() => setAttempt((n) => n + 1)}>
          {t('guests.accept.retry')}
        </Button>
      </GuestLayout>
    );
  }

  if (peek.state === 'loading' || auth.state === 'loading') {
    return (
      <GuestLayout title={t('guests.accept.loadingTitle')} docTitle={docTitle} menu={false}>
        <p role="status" className="text-body-large">
          {t('guests.accept.loading')}
        </p>
      </GuestLayout>
    );
  }

  const { info } = peek;

  if (info.inApp && !skipInApp) {
    return (
      <GuestLayout title={t('guests.accept.inApp.title')} docTitle={docTitle} club={info.club} step="inApp" menu={false}>
        <InAppCard token={token} onContinue={() => setSkipInApp(true)} />
      </GuestLayout>
    );
  }

  const errors = (
    <div aria-live="assertive" aria-atomic="true" className="text-body-medium text-error empty:hidden">
      {message}
    </div>
  );

  if (info.kind === 'signin') {
    return (
      <GuestLayout
        title={t('guests.accept.signin.title', { name: info.guest })}
        docTitle={docTitle}
        club={info.club}
        step="signin"
        menu={false}
      >
        <p className="text-body-large wrap-anywhere">{t('guests.accept.signin.intro', { host: info.host, club: info.club })}</p>
        <p role="note" className="rounded-large bg-tertiary-container p-4 text-body-medium text-on-tertiary-container">
          {t('guests.accept.signin.warning')}
        </p>
        {signedInName !== undefined && (
          <p className="text-body-medium wrap-anywhere">{t('guests.accept.signin.otherAccount', { name: signedInName })}</p>
        )}
        <form noValidate onSubmit={(e) => void accept(e, info)} className="flex flex-col gap-4">
          {errors}
          <Button type="submit" className={cn('w-full medium:w-auto medium:self-start', wrapButtonClass)} aria-disabled={busy || undefined}>
            <LogIn aria-hidden="true" />
            {t('guests.accept.signin.submit', { name: info.guest })}
          </Button>
        </form>
        <HelpLink href={helpHref('gaeste', 'neuer-link')}>{t('guests.accept.help')}</HelpLink>
      </GuestLayout>
    );
  }

  return (
    <GuestLayout
      title={t('guests.accept.invite.title', { host: info.host })}
      docTitle={docTitle}
      club={info.club}
      step={signedInName === undefined ? 'invite' : 'inviteSignedIn'}
      menu={false}
    >
      <p className="text-body-large wrap-anywhere">{t('guests.accept.invite.intro', { host: info.host, club: info.club })}</p>
      {signedInName === undefined ? (
        <form noValidate onSubmit={(e) => void accept(e, info)} className="flex flex-col gap-4">
          <TextField
            label={t('guests.accept.invite.nameLabel')}
            hint={t('guests.accept.invite.nameHint', { host: info.host })}
            error={nameError || undefined}
            name="display_name"
            autoComplete="nickname"
            maxLength={64}
            required
            value={name}
            onChange={(e) => setName(e.target.value)}
          />
          <PrivacyNotice info={info} />
          {errors}
          <Button type="submit" className={cn('w-full medium:w-auto medium:self-start', wrapButtonClass)} aria-disabled={busy || undefined}>
            <Check aria-hidden="true" />
            {t('guests.accept.invite.submit')}
          </Button>
        </form>
      ) : (
        <div className="flex flex-col gap-4">
          <PrivacyNotice info={info} />
          {errors}
          <Button className={cn('w-full medium:w-auto medium:self-start', wrapButtonClass)} aria-disabled={busy || undefined} onClick={() => void acceptSignedIn()}>
            <Check aria-hidden="true" />
            {t('guests.accept.invite.asSignedIn', { name: signedInName })}
          </Button>
          <Button
            variant="outline"
            className={cn('w-full medium:w-auto medium:self-start', wrapButtonClass)}
            aria-disabled={busy || undefined}
            onClick={() => void newGuestAccount()}
          >
            <LogOut aria-hidden="true" />
            {t('guests.accept.invite.newAccount')}
          </Button>
          <p className="text-body-small text-on-surface-variant">{t('guests.accept.invite.newAccountHint')}</p>
        </div>
      )}
      <HelpLink href={helpHref('gaeste', 'annehmen')}>{t('guests.accept.help')}</HelpLink>
      {reauthDialog}
    </GuestLayout>
  );
}

/**
 * The built-in browser of a messenger keeps the cookie in a store the
 * messenger can reach. Only a hint: "Continue here anyway" goes on.
 */
function InAppCard({ token, onContinue }: { token: string; onContinue: () => void }) {
  const { t } = useTranslation();
  const [copied, setCopied] = useState('');

  async function copy() {
    try {
      // Built again from the token in memory; the address bar never shows it.
      await navigator.clipboard.writeText(`${window.location.origin}${GUEST_PATH}#${token}`);
      setCopied(t('guests.accept.inApp.copied'));
    } catch {
      setCopied(t('guests.accept.inApp.copyFailed'));
    }
  }

  return (
    <div className="flex flex-col gap-4">
      <p className="text-body-large">{t('guests.accept.inApp.intro')}</p>
      <ol className="flex list-decimal flex-col gap-1 ps-6 text-body-large">
        <li>{t('guests.accept.inApp.step1')}</li>
        <li>{t('guests.accept.inApp.step2')}</li>
        <li>{t('guests.accept.inApp.step3')}</li>
      </ol>
      <p className="text-body-medium text-on-surface-variant">{t('guests.accept.inApp.copyHint')}</p>
      <div className="flex flex-col gap-2 medium:flex-row">
        <Button className={wrapButtonClass} onClick={() => void copy()}>
          <Copy aria-hidden="true" />
          {t('guests.accept.inApp.copy')}
        </Button>
        <Button variant="ghost" className={wrapButtonClass} onClick={onContinue}>
          {t('guests.accept.inApp.continue')}
        </Button>
      </div>
      <p aria-live="polite" className="text-body-medium empty:hidden">
        {copied}
      </p>
    </div>
  );
}

/**
 * The information of Art. 13 GDPR before "Accept": the short version
 * always visible (data with the device name, periods, modules, minimum
 * age, link), the rest to open.
 */
function PrivacyNotice({ info }: { info: GuestLinkInfo }) {
  const { t } = useTranslation();
  return (
    <section aria-labelledby="guest-privacy-title" className="flex flex-col gap-2 rounded-large bg-surface-container p-4">
      <h2 id="guest-privacy-title" className="text-title-medium">
        {t('guests.privacy.title')}
      </h2>
      <p className="text-body-medium wrap-anywhere">{t('guests.privacy.data', { host: info.host })}</p>
      <p className="text-body-medium wrap-anywhere">{t('guests.privacy.modules', { host: info.host })}</p>
      <p className="text-body-medium">{t('guests.privacy.periods')}</p>
      <p className="text-body-medium">{t('guests.privacy.age')}</p>
      <details className="text-body-medium">
        <summary className="flex min-h-12 cursor-pointer items-center rounded-small text-primary focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-ring">
          {t('guests.privacy.more')}
        </summary>
        <ul className="flex list-disc flex-col gap-1 ps-5">
          <li className="wrap-anywhere">{t('guests.privacy.controller', { club: info.club })}</li>
          <li>{t('guests.privacy.purpose')}</li>
          <li>{t('guests.privacy.basis')}</li>
          <li>{t('guests.privacy.rights')}</li>
        </ul>
      </details>
      <HelpLink href={helpHref('gaeste', 'datenschutz')}>{t('guests.privacy.link')}</HelpLink>
    </section>
  );
}
