import { useRef, useState, type FormEvent } from 'react';
import { useNavigate } from 'react-router';
import { useTranslation } from 'react-i18next';
import { KeyRound, LogOut } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { AuthLayout } from '@/components/auth-layout';
import { ExternalButtons, useProviders } from '@/components/external-buttons';
import { TextField } from '@/components/text-field';
import { acceptInvite, ApiError, errorKind, passkeysSupported } from '@/lib/auth';
import { useAuth } from '@/lib/auth-context';
import { beginExternal, type Provider } from '@/lib/external';
import { useFragmentToken } from '@/lib/fragment-token';
import { SECURITY_PATH, type SecurityState } from './security';

export const INVITE_PATH = '/einladung';

/**
 * Accepts an invitation link: display name and passkey, then signed in.
 * There is no "later" here: closing the page is enough, the link stays
 * valid until it expires.
 */
export function InvitePage() {
  const { t } = useTranslation();
  const { auth, refresh, signOut } = useAuth();
  const navigate = useNavigate();
  const token = useFragmentToken();
  const [name, setName] = useState('');
  const [invalid, setInvalid] = useState(token === '');
  const [message, setMessage] = useState('');
  const [nameError, setNameError] = useState('');
  const [busy, setBusy] = useState(false);
  const [signingOut, setSigningOut] = useState(false);
  const [leaving, setLeaving] = useState(false);
  const providers = useProviders();
  const prompt = useRef<AbortController | null>(null);
  const action = useRef<HTMLButtonElement>(null);
  const supported = passkeysSupported();
  const signedIn = auth.state === 'ready' && auth.status.authenticated;

  /** Checks the display name before any request; false shows the field error. */
  function nameOK(): boolean {
    setMessage('');
    if (!name.trim()) {
      setNameError(t('auth.setup.nameErrors.required'));
      setMessage(t('auth.setup.checkFields'));
      return false;
    }
    setNameError('');
    return true;
  }

  function report(err: unknown) {
    const kind = errorKind(err);
    if (kind === 'invalidLink') {
      setInvalid(true);
    } else if (kind === 'invalidInput' && err instanceof ApiError) {
      const reason = err.fields.display_name ?? 'invalid_chars';
      setNameError(t(`auth.setup.nameErrors.${reason}`, t('auth.setup.nameErrors.invalid_chars')));
      setMessage(t('auth.error.invalidInput'));
    } else {
      setMessage(t(`auth.error.${kind}`));
    }
  }

  async function external(provider: Provider) {
    if (busy || leaving || !nameOK()) return;
    setLeaving(true);
    try {
      await beginExternal({ provider: provider.id, purpose: 'invite', inviteToken: token, displayName: name.trim() });
      // The browser is leaving for the provider; the button stays busy.
    } catch (err) {
      report(err);
      setLeaving(false);
    }
  }

  async function submit(e: FormEvent) {
    e.preventDefault();
    if (busy || leaving || !nameOK()) return;
    setBusy(true);
    try {
      prompt.current = new AbortController();
      await acceptInvite(token, name.trim(), prompt.current.signal);
      await refresh();
      navigate(SECURITY_PATH, { replace: true, state: { invited: true } satisfies SecurityState });
    } catch (err) {
      report(err);
    } finally {
      prompt.current = null;
      setBusy(false);
    }
  }

  async function leave() {
    if (signingOut) return;
    setSigningOut(true);
    setMessage('');
    try {
      await signOut();
    } catch (err) {
      setMessage(t(`auth.error.${errorKind(err)}`));
    } finally {
      setSigningOut(false);
    }
  }

  let content;
  if (invalid) {
    content = (
      <div role="alert" className="flex flex-col gap-3">
        <p className="text-body-large">{t('auth.invite.invalid')}</p>
        <p className="text-body-medium text-on-surface-variant">{t('auth.invite.invalidHint')}</p>
      </div>
    );
  } else if (signedIn) {
    content = (
      <div className="flex flex-col items-start gap-4">
        <p className="text-body-large">
          {t('auth.invite.signedIn', { name: auth.status.account?.displayName ?? '' })}
        </p>
        <div aria-live="assertive" aria-atomic="true" className="text-body-medium text-error empty:hidden">
          {message}
        </div>
        <Button aria-disabled={signingOut || undefined} onClick={() => void leave()}>
          <LogOut aria-hidden="true" />
          {t('auth.invite.signOut')}
        </Button>
      </div>
    );
  } else {
    content = (
      <>
        <p className="text-body-large">{t('auth.invite.intro')}</p>
        {!supported && (
          <p role="note" className="rounded-large bg-error-container p-4 text-body-medium text-on-error-container">
            {t('auth.unsupported')}
          </p>
        )}
        <form noValidate onSubmit={(e) => void submit(e)} className="flex flex-col gap-4">
          <TextField
            label={t('auth.setup.nameLabel')}
            hint={t('auth.invite.nameHint')}
            error={nameError || undefined}
            name="display_name"
            autoComplete="nickname"
            maxLength={64}
            required
            value={name}
            onChange={(e) => setName(e.target.value)}
          />
          <div aria-live="assertive" aria-atomic="true" className="text-body-medium text-error empty:hidden">
            {message}
          </div>
          {/* Also announces the cancel button that appears next to the action. */}
          <p aria-live="polite" aria-atomic="true" className="text-body-medium text-on-surface-variant empty:hidden">
            {busy ? t('auth.followDevice') : ''}
          </p>
          <div className="flex flex-wrap gap-2">
            <Button ref={action} type="submit" disabled={!supported} aria-disabled={busy || undefined}>
              <KeyRound aria-hidden="true" />
              {t('auth.invite.submit')}
            </Button>
            {busy && (
              <Button
                type="button"
                variant="ghost"
                onClick={() => {
                  prompt.current?.abort();
                  action.current?.focus();
                }}
              >
                {t('auth.cancel')}
              </Button>
            )}
          </div>
          {providers.length > 0 && (
            <section aria-labelledby="invite-external-title" className="flex flex-col gap-3 border-t border-outline-variant pt-4">
              <h2 id="invite-external-title" className="text-title-medium">
                {t('auth.invite.externalTitle')}
              </h2>
              <p className="text-body-medium text-on-surface-variant">{t('auth.invite.externalIntro')}</p>
              <ExternalButtons
                providers={providers}
                label={(provider) => t('auth.invite.external', { name: provider })}
                busy={busy || leaving}
                onPick={(p) => void external(p)}
              />
            </section>
          )}
        </form>
      </>
    );
  }

  return <AuthLayout title={t('auth.invite.title')}>{content}</AuthLayout>;
}
