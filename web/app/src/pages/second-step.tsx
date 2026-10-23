import { useEffect, useRef, useState, type FormEvent } from 'react';
import { useNavigate } from 'react-router';
import { useTranslation } from 'react-i18next';
import { KeyRound, RotateCcw } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { SIGN_IN_PATH } from '@/components/auth-gate';
import { AuthLayout } from '@/components/auth-layout';
import { Checking } from '@/components/checking';
import { TextField } from '@/components/text-field';
import { wrapButtonClass } from '@/components/wrap-button';
import { ApiError, errorKind, type AuthErrorKind } from '@/lib/auth';
import { useAuth } from '@/lib/auth-context';
import { secondBegin, secondFinishCode, secondFinishPasskey, type SecondStep as Step } from '@/lib/external';
import { useFragmentToken } from '@/lib/fragment-token';

type Load = { state: 'loading' } | { state: 'ready'; step: Step } | { state: 'ended'; kind: AuthErrorKind };

/**
 * Errors after which the ceremony is gone and only a new sign-in helps. The
 * core uses the ceremony up on a failed answer (login_failed); a passkey
 * prompt the person cancelled or the browser rejected (cancelled) never
 * reached the core, so that one can simply be tried again.
 */
const ENDING: readonly AuthErrorKind[] = ['expired', 'loginFailed', 'invalidInput', 'notFound'];

/**
 * The second step after an external provider for an account with an own
 * factor: one of its passkeys or a code of the authenticator app. The
 * ceremony comes in the fragment and leaves the address right away.
 */
export function SecondStep() {
  const { t } = useTranslation();
  const { refresh } = useAuth();
  const navigate = useNavigate();
  const ceremony = useFragmentToken();
  const [load, setLoad] = useState<Load>({ state: 'loading' });
  const [message, setMessage] = useState('');
  const [code, setCode] = useState('');
  const [codeError, setCodeError] = useState('');
  const [busy, setBusy] = useState<'passkey' | 'code' | null>(null);
  // busy reaches the handlers only after a render; a quick double click
  // must not send a second request in between.
  const inFlight = useRef(false);
  const prompt = useRef<AbortController | null>(null);

  useEffect(() => {
    let active = true;
    if (!ceremony) {
      setLoad({ state: 'ended', kind: 'expired' });
      return;
    }
    secondBegin(ceremony).then(
      (step) => active && setLoad({ state: 'ready', step }),
      (err: unknown) => active && setLoad({ state: 'ended', kind: errorKind(err) }),
    );
    return () => {
      active = false;
    };
  }, [ceremony]);

  useEffect(() => () => prompt.current?.abort(), []);

  /** The lock of the codes, with its length from Retry-After when the core sent it. */
  function lockedText(err: unknown, passkey: boolean): string {
    const seconds = err instanceof ApiError ? err.retryAfter : undefined;
    const wait = seconds
      ? t('auth.second.codeLockedFor', { count: Math.ceil(seconds / 60) })
      : t('auth.second.codeLocked');
    return passkey ? `${wait} ${t('auth.second.orPasskey')}` : wait;
  }

  async function finish(step: Step, way: 'passkey' | 'code', run: (signal: AbortSignal) => Promise<void>) {
    if (inFlight.current) return;
    inFlight.current = true;
    const controller = new AbortController();
    prompt.current = controller;
    setBusy(way);
    setMessage('');
    setCodeError('');
    try {
      await run(controller.signal);
      await refresh();
    } catch (err) {
      const kind = errorKind(err);
      if (ENDING.includes(kind)) {
        setLoad({ state: 'ended', kind });
      } else if (kind === 'codeLocked') {
        setCodeError(lockedText(err, Boolean(step.options)));
      } else if (kind === 'codeInvalid' || kind === 'codeUsed') {
        setCodeError(t(`auth.second.${kind}`));
      } else {
        setMessage(t(`auth.error.${kind}`));
      }
    } finally {
      if (prompt.current === controller) prompt.current = null;
      inFlight.current = false;
      setBusy(null);
    }
  }

  function submitCode(e: FormEvent, step: Step) {
    e.preventDefault();
    if (inFlight.current) return;
    if (!code.trim()) {
      setCodeError(t('auth.second.codeRequired'));
      return;
    }
    void finish(step, 'code', () => secondFinishCode(step.ceremony, code.trim()));
  }

  let content;
  if (load.state === 'loading') {
    content = (
      <p role="status" className="text-body-large">
        {t('auth.second.loading')}
      </p>
    );
  } else if (load.state === 'ended') {
    content = (
      <div className="flex flex-col items-start gap-4">
        <p role="alert" className="text-body-large">
          {load.kind === 'expired' ? t('auth.second.expired') : t(`auth.error.${load.kind}`)}
        </p>
        <Button className={wrapButtonClass} onClick={() => navigate(SIGN_IN_PATH, { replace: true })}>
          <RotateCcw aria-hidden="true" />
          {t('auth.second.again')}
        </Button>
      </div>
    );
  } else {
    const { step } = load;
    const passkeyOptions = step.options;
    content = (
      <>
        <p className="text-body-large">{t(step.totp && passkeyOptions ? 'auth.second.introBoth' : step.totp ? 'auth.second.introTotp' : 'auth.second.introPasskey')}</p>
        <div aria-live="assertive" aria-atomic="true" className="text-body-medium text-error empty:hidden">
          {message}
        </div>
        <div aria-live="polite" className="sr-only">
          {busy && t('auth.security.checking')}
        </div>
        {passkeyOptions && (
          <Button
            className={`self-start ${wrapButtonClass}`}
            aria-disabled={busy !== null || undefined}
            onClick={() => void finish(step, 'passkey', (signal) => secondFinishPasskey(step.ceremony, passkeyOptions, signal))}
          >
            {busy === 'passkey' ? (
              <Checking />
            ) : (
              <>
                <KeyRound aria-hidden="true" />
                {t('auth.second.passkey')}
              </>
            )}
          </Button>
        )}
        {step.totp && (
          <form
            noValidate
            onSubmit={(e) => submitCode(e, step)}
            className={passkeyOptions ? 'flex flex-col gap-3 border-t border-outline-variant pt-4' : 'flex flex-col gap-3'}
          >
            <TextField
              label={t('auth.second.codeLabel')}
              hint={t('auth.second.codeHint')}
              error={codeError || undefined}
              name="code"
              inputMode="numeric"
              autoComplete="one-time-code"
              maxLength={8}
              value={code}
              onChange={(e) => setCode(e.target.value)}
            />
            <div aria-live="assertive" aria-atomic="true" className="sr-only">
              {codeError}
            </div>
            <Button
              type="submit"
              variant={passkeyOptions ? 'outline' : 'default'}
              className={`self-start ${wrapButtonClass}`}
              aria-disabled={busy !== null || undefined}
            >
              {busy === 'code' ? <Checking /> : t('auth.second.confirmCode')}
            </Button>
          </form>
        )}
        <Button
          variant="ghost"
          className={`self-start ${wrapButtonClass}`}
          onClick={() => navigate(SIGN_IN_PATH, { replace: true })}
        >
          {t('auth.cancel')}
        </Button>
      </>
    );
  }

  return <AuthLayout title={t('auth.second.title')}>{content}</AuthLayout>;
}
