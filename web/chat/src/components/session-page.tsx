import { useEffect, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from '@vereinos/ui/components/button';
import { useChat } from '@/lib/context';

/**
 * Full page for "session expired" and "signed out", with a way back in.
 * After a failed POST /logout it says that the session may stay valid on
 * this device and offers to try again.
 */
export function SessionPage({ kind }: { kind: 'expired' | 'signed-out' }) {
  const { t } = useTranslation();
  const [state, store] = useChat();
  const [retrying, setRetrying] = useState(false);
  const heading = useRef<HTMLHeadingElement>(null);
  useEffect(() => heading.current?.focus(), [kind]);
  const expired = kind === 'expired';
  const retry = async () => {
    if (retrying) return;
    setRetrying(true);
    await store.retryLogout();
    setRetrying(false);
  };
  return (
    <main className="mx-auto flex max-w-xl flex-col items-start gap-4 px-4 py-12" data-session={kind}>
      <h1 ref={heading} tabIndex={-1} className="text-headline-small outline-none">
        {t(expired ? 'session.expiredTitle' : 'session.signedOutTitle')}
      </h1>
      <p className="text-body-large text-on-surface-variant">
        {t(expired ? 'session.expiredText' : 'session.signedOutText')}
      </p>
      {!expired && state.logoutFailed && (
        <div className="flex flex-col items-start gap-2" data-logout-failed>
          <p role="alert" className="text-error text-body-medium">
            {t('session.logoutFailed')}
          </p>
          {/* aria-disabled rather than disabled keeps the focus on the button. */}
          <Button
            type="button"
            variant="outline"
            aria-disabled={retrying}
            aria-busy={retrying}
            onClick={() => void retry()}
          >
            {t(retrying ? 'session.retryingLogout' : 'session.retryLogout')}
          </Button>
        </div>
      )}
      <Button asChild>
        <a href="/login">{t(expired ? 'session.signIn' : 'session.signInAgain')}</a>
      </Button>
    </main>
  );
}
