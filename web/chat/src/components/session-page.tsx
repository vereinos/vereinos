import { useEffect, useRef } from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from '@vereinos/ui/components/button';

/** Full page for "session expired" and "signed out", with a way back in. */
export function SessionPage({ kind }: { kind: 'expired' | 'signed-out' }) {
  const { t } = useTranslation();
  const heading = useRef<HTMLHeadingElement>(null);
  useEffect(() => heading.current?.focus(), [kind]);
  const expired = kind === 'expired';
  return (
    <main className="mx-auto flex max-w-xl flex-col items-start gap-4 px-4 py-12" data-session={kind}>
      <h1 ref={heading} tabIndex={-1} className="text-headline-small outline-none">
        {t(expired ? 'session.expiredTitle' : 'session.signedOutTitle')}
      </h1>
      <p className="text-body-large text-on-surface-variant">
        {t(expired ? 'session.expiredText' : 'session.signedOutText')}
      </p>
      <Button asChild>
        <a href="/login">{t(expired ? 'session.signIn' : 'session.signInAgain')}</a>
      </Button>
    </main>
  );
}
