import { useRef, useState } from 'react';
import { useSearchParams } from 'react-router';
import { useTranslation } from 'react-i18next';
import { KeyRound } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { AuthLayout } from '@/components/auth-layout';
import { errorKind, passkeysSupported, signIn } from '@/lib/auth';
import { useAuth } from '@/lib/auth-context';
import { goTo } from '@/lib/reload';

/** Where a module's sign-in through the core (OIDC) continues. */
const OIDC_AUTHORIZE = '/oidc/authorize?';

/**
 * The path to follow after signing in, from the parameter `weiter`: only
 * the OIDC authorize endpoint on this origin, so the page is no open
 * redirect.
 */
export function continuePath(weiter: string | null): string | undefined {
  return weiter?.startsWith(OIDC_AUTHORIZE) ? weiter : undefined;
}

export function SignInPage() {
  const { t } = useTranslation();
  const { refresh } = useAuth();
  const [params] = useSearchParams();
  const next = continuePath(params.get('weiter'));
  const [message, setMessage] = useState('');
  const [busy, setBusy] = useState(false);
  const prompt = useRef<AbortController | null>(null);
  const action = useRef<HTMLButtonElement>(null);
  const supported = passkeysSupported();

  async function start() {
    // Not disabled while busy, so the button keeps the keyboard focus.
    if (busy) return;
    setBusy(true);
    setMessage('');
    try {
      prompt.current = new AbortController();
      await signIn(prompt.current.signal);
      if (next) {
        // Back to the module; the app itself is not shown first.
        goTo(next);
        return;
      }
      await refresh();
    } catch (err) {
      setMessage(t(`auth.error.${errorKind(err)}`));
    } finally {
      prompt.current = null;
      setBusy(false);
    }
  }

  return (
    <AuthLayout title={t('auth.signIn.title')}>
      <p className="text-body-large">{t('auth.signIn.intro')}</p>
      {!supported && (
        <p role="note" className="rounded-large bg-error-container p-4 text-body-medium text-on-error-container">
          {t('auth.unsupported')}
        </p>
      )}
      <div aria-live="assertive" aria-atomic="true" className="text-body-medium text-error empty:hidden">
        {message}
      </div>
      {/* Also announces the cancel button that appears next to the action. */}
      <p aria-live="polite" aria-atomic="true" className="text-body-medium text-on-surface-variant empty:hidden">
        {busy ? t('auth.followDevice') : ''}
      </p>
      <div className="flex flex-wrap gap-2">
        <Button
          ref={action}
          onClick={() => void start()}
          disabled={!supported}
          aria-disabled={busy || undefined}
        >
          <KeyRound aria-hidden="true" />
          {t('auth.signIn.submit')}
        </Button>
        {busy && (
          <Button
            variant="ghost"
            onClick={() => {
              prompt.current?.abort();
              // The cancel button disappears; keep the keyboard focus on the action.
              action.current?.focus();
            }}
          >
            {t('auth.cancel')}
          </Button>
        )}
      </div>
    </AuthLayout>
  );
}
