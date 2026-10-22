import { useEffect, useRef, useState, type FormEvent } from 'react';
import { useLocation, useNavigate } from 'react-router';
import { useTranslation } from 'react-i18next';
import { KeyRound } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { AuthLayout } from '@/components/auth-layout';
import { TextField } from '@/components/text-field';
import { ApiError, errorKind, passkeysSupported, recover } from '@/lib/auth';
import { useAuth } from '@/lib/auth-context';
import { SECURITY_PATH, type SecurityState } from './security';

export const RECOVER_PATH = '/wiederherstellen';

/**
 * Takes the token from the fragment once and removes it from the address,
 * so it stays out of the history and of bookmarks.
 */
function useFragmentToken(): string {
  const location = useLocation();
  const [token] = useState(() => (location.hash || window.location.hash).replace(/^#/, ''));
  useEffect(() => {
    if (window.location.hash) {
      window.history.replaceState(window.history.state, '', window.location.pathname + window.location.search);
    }
  }, []);
  return token;
}

/** Redeems a link of `vos-core recover`: a new passkey for the account. */
export function RecoverPage() {
  const { t } = useTranslation();
  const { refresh } = useAuth();
  const navigate = useNavigate();
  const token = useFragmentToken();
  const [name, setName] = useState('');
  const [invalid, setInvalid] = useState(token === '');
  const [message, setMessage] = useState('');
  const [nameError, setNameError] = useState('');
  const [busy, setBusy] = useState(false);
  const prompt = useRef<AbortController | null>(null);
  const action = useRef<HTMLButtonElement>(null);
  const supported = passkeysSupported();

  async function submit(e: FormEvent) {
    e.preventDefault();
    if (busy) return;
    setBusy(true);
    setMessage('');
    setNameError('');
    try {
      prompt.current = new AbortController();
      await recover(token, name.trim(), prompt.current.signal);
      await refresh();
      navigate(SECURITY_PATH, { replace: true, state: { recovered: true } satisfies SecurityState });
    } catch (err) {
      const kind = errorKind(err);
      if (kind === 'invalidLink') {
        setInvalid(true);
      } else if (kind === 'invalidInput' && err instanceof ApiError) {
        const reason = err.fields.name ?? 'invalid_chars';
        setNameError(t(`auth.security.passkeys.nameErrors.${reason}`, t('auth.security.passkeys.nameErrors.invalid_chars')));
        setMessage(t('auth.error.invalidInput'));
      } else {
        setMessage(t(`auth.error.${kind}`));
      }
    } finally {
      prompt.current = null;
      setBusy(false);
    }
  }

  return (
    <AuthLayout title={t('auth.recover.title')}>
      {invalid ? (
        <div role="alert" className="flex flex-col gap-3">
          <p className="text-body-large">{t('auth.recover.invalid')}</p>
          <pre className="overflow-x-auto rounded-medium bg-surface-container p-3 text-body-medium" translate="no">
            <code>vos-core recover</code>
          </pre>
          <p className="text-body-medium text-on-surface-variant">{t('auth.recover.invalidHint')}</p>
        </div>
      ) : (
        <>
          <p className="text-body-large">{t('auth.recover.intro')}</p>
          {!supported && (
            <p role="note" className="rounded-large bg-error-container p-4 text-body-medium text-on-error-container">
              {t('auth.unsupported')}
            </p>
          )}
          <form noValidate onSubmit={(e) => void submit(e)} className="flex flex-col gap-4">
            <TextField
              label={t('auth.security.passkeys.nameLabel')}
              hint={t('auth.security.passkeys.nameHint')}
              error={nameError || undefined}
              name="name"
              maxLength={64}
              value={name}
              onChange={(e) => setName(e.target.value)}
            />
            <p className="text-body-medium text-on-surface-variant">{t('auth.recover.sessionsEnd')}</p>
            <div aria-live="assertive" aria-atomic="true" className="text-body-medium text-error empty:hidden">
              {message}
            </div>
            <p aria-live="polite" aria-atomic="true" className="text-body-medium text-on-surface-variant empty:hidden">
              {busy ? t('auth.followDevice') : ''}
            </p>
            <div className="flex flex-wrap gap-2">
              <Button ref={action} type="submit" disabled={!supported} aria-disabled={busy || undefined}>
                <KeyRound aria-hidden="true" />
                {t('auth.recover.submit')}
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
          </form>
        </>
      )}
    </AuthLayout>
  );
}
