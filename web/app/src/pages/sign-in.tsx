import { useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { KeyRound } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { AuthLayout } from '@/components/auth-layout';
import { errorKind, passkeysSupported, signIn } from '@/lib/auth';
import { useAuth } from '@/lib/auth-context';

export function SignInPage() {
  const { t } = useTranslation();
  const { refresh } = useAuth();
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
