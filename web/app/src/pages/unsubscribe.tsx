import { useEffect, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from '@vereinos/ui/components/button';
import { AuthLayout } from '@/components/auth-layout';
import { ApiError } from '@/lib/auth';
import { unsubscribe } from '@/lib/broadcast';
import { getClub } from '@/lib/club';
import { useFragmentToken } from '@/lib/fragment-token';

type State = 'ask' | 'busy' | 'done' | 'error' | 'rateLimited';

/**
 * /abmelden#<token>, the link in every club mail: no sign-in, the club's
 * name and one button. Nothing is recorded before the click, because link
 * scanners of mail providers open links on their own. The core answers
 * the same for every token, so the page cannot tell a wrong link either.
 */
export function UnsubscribePage() {
  const { t } = useTranslation();
  const token = useFragmentToken();
  const [club, setClub] = useState('');
  const [state, setState] = useState<State>('ask');
  const result = useRef<HTMLParagraphElement>(null);

  useEffect(() => {
    const controller = new AbortController();
    getClub(controller.signal).then(
      (c) => !controller.signal.aborted && setClub(c.name),
      () => undefined,
    );
    return () => controller.abort();
  }, []);

  useEffect(() => {
    if (state === 'done' || state === 'error' || state === 'rateLimited') result.current?.focus();
  }, [state]);

  async function confirm() {
    if (state === 'busy') return;
    setState('busy');
    try {
      await unsubscribe(token);
      setState('done');
    } catch (err) {
      setState(err instanceof ApiError && err.status === 429 ? 'rateLimited' : 'error');
    }
  }

  return (
    <AuthLayout title={t('unsubscribe.title')}>
      {token === '' ? (
        <p className="text-body-large" data-no-token>
          {t('unsubscribe.noToken')}
        </p>
      ) : state === 'done' ? (
        <p ref={result} tabIndex={-1} role="status" className="text-body-large focus:outline-hidden" data-done>
          {t(club ? 'unsubscribe.done' : 'unsubscribe.doneNoClub', { club })}
        </p>
      ) : (
        <>
          <p className="text-body-large">{t(club ? 'unsubscribe.text' : 'unsubscribe.textNoClub', { club })}</p>
          <p className="text-body-medium text-on-surface-variant">{t('unsubscribe.note')}</p>
          <Button className="self-start" onClick={() => void confirm()} aria-disabled={state === 'busy' || undefined}>
            {t('unsubscribe.confirm')}
          </Button>
          {(state === 'error' || state === 'rateLimited') && (
            <p ref={result} tabIndex={-1} role="alert" className="text-body-medium text-error focus:outline-hidden">
              {t(state === 'rateLimited' ? 'unsubscribe.rateLimited' : 'unsubscribe.error')}
            </p>
          )}
        </>
      )}
    </AuthLayout>
  );
}
