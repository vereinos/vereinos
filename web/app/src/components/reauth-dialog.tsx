import { useCallback, useRef, useState, type FormEvent, type ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { KeyRound } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import { confirmWithCode, confirmWithPasskey, errorKind, needsReauth } from '@/lib/auth';
import { Checking } from './checking';
import { Dialog } from './dialog';
import { TextField } from './text-field';

/** The person closed the confirmation dialog; the action did not run. */
export class ReauthCancelled extends Error {
  constructor() {
    super('confirmation cancelled');
    this.name = 'ReauthCancelled';
  }
}

interface Pending {
  resolve: () => void;
  reject: (e: Error) => void;
}

/**
 * Runs sensitive actions. When the core answers 403 reauth_required, it
 * asks for a confirmation with a passkey (or a code, if the account has an
 * authenticator app) and then repeats the action once. `dialog` must be
 * rendered by the caller. detail, if given, says in the dialog what is
 * about to happen. confirm asks at once, before a series of writes, so
 * that they run in one confirmation window; it rejects with
 * ReauthCancelled when the person closes the dialog.
 */
export function useReauth(
  totp: boolean,
  detail?: ReactNode,
): {
  withReauth: <T>(action: () => Promise<T>) => Promise<T>;
  confirm: () => Promise<void>;
  dialog: ReactNode;
} {
  const [pending, setPending] = useState<Pending | null>(null);

  const confirm = useCallback(() => new Promise<void>((resolve, reject) => setPending({ resolve, reject })), []);

  const withReauth = useCallback(async <T,>(action: () => Promise<T>): Promise<T> => {
    try {
      return await action();
    } catch (e) {
      if (!needsReauth(e)) throw e;
    }
    await new Promise<void>((resolve, reject) => setPending({ resolve, reject }));
    return action();
  }, []);

  const dialog = (
    <ReauthDialog
      open={pending !== null}
      totp={totp}
      detail={detail}
      onConfirmed={() => {
        pending?.resolve();
        setPending(null);
      }}
      onCancel={() => {
        pending?.reject(new ReauthCancelled());
        setPending(null);
      }}
    />
  );
  return { withReauth, confirm, dialog };
}

type Way = 'passkey' | 'code';

function ReauthDialog({
  open,
  totp,
  detail,
  onConfirmed,
  onCancel,
}: {
  open: boolean;
  totp: boolean;
  detail?: ReactNode;
  onConfirmed: () => void;
  onCancel: () => void;
}) {
  const { t } = useTranslation();
  const [code, setCode] = useState('');
  const [message, setMessage] = useState('');
  // Which way of confirming is being checked right now, if any.
  const [busy, setBusy] = useState<Way | null>(null);
  // The state above reaches the handlers only after a render; a quick
  // double click must not send a second request in between.
  const inFlight = useRef(false);
  const prompt = useRef<AbortController | null>(null);

  function close(confirmed: boolean) {
    prompt.current?.abort();
    setCode('');
    setMessage('');
    if (confirmed) onConfirmed();
    else onCancel();
  }

  async function run(way: Way, confirm: (signal: AbortSignal) => Promise<void>) {
    if (inFlight.current) return;
    inFlight.current = true;
    const controller = new AbortController();
    prompt.current = controller;
    setBusy(way);
    setMessage('');
    try {
      await confirm(controller.signal);
      close(true);
    } catch (err) {
      // Closing the dialog aborts the prompt; that needs no message.
      if (!controller.signal.aborted) setMessage(t(`auth.error.${errorKind(err)}`));
    } finally {
      if (prompt.current === controller) prompt.current = null;
      inFlight.current = false;
      setBusy(null);
    }
  }

  function submitCode(e: FormEvent) {
    e.preventDefault();
    if (inFlight.current) return;
    if (!code.trim()) {
      setMessage(t('auth.security.reauth.codeRequired'));
      return;
    }
    void run('code', () => confirmWithCode(code));
  }

  return (
    <Dialog open={open} title={t('auth.security.reauth.title')} onClose={() => close(false)}>
      {detail && (
        <p className="text-body-medium" data-reauth-detail="">
          {detail}
        </p>
      )}
      <p className="text-body-medium">{t(totp ? 'auth.security.reauth.introTotp' : 'auth.security.reauth.intro')}</p>
      <p className="text-body-medium text-on-surface-variant">{t('auth.security.reauth.validity')}</p>
      {/* aria-disabled instead of disabled: the button keeps the focus while checking. */}
      <Button
        className={cn('self-start', busy === 'code' && 'opacity-38')}
        aria-disabled={busy !== null || undefined}
        onClick={() => void run('passkey', (signal) => confirmWithPasskey(signal))}
      >
        {busy === 'passkey' ? <Checking /> : (
          <>
            <KeyRound aria-hidden="true" />
            {t('auth.security.reauth.passkey')}
          </>
        )}
      </Button>
      {totp && (
        <form noValidate onSubmit={submitCode} className="flex flex-col gap-3 border-t border-outline-variant pt-4">
          <TextField
            label={t('auth.security.reauth.codeLabel')}
            name="code"
            inputMode="numeric"
            autoComplete="one-time-code"
            maxLength={8}
            value={code}
            onChange={(e) => setCode(e.target.value)}
          />
          <Button
            type="submit"
            variant="outline"
            className={cn('self-start', busy === 'passkey' && 'opacity-38')}
            aria-disabled={busy !== null || undefined}
          >
            {busy === 'code' ? <Checking /> : t('auth.security.reauth.confirmCode')}
          </Button>
        </form>
      )}
      <div aria-live="polite" className="sr-only">
        {busy && t('auth.security.checking')}
      </div>
      <div aria-live="assertive" aria-atomic="true" className="text-body-medium text-error empty:hidden">
        {message}
      </div>
      <div className="flex justify-end">
        <Button variant="ghost" onClick={() => close(false)}>
          {t('auth.cancel')}
        </Button>
      </div>
    </Dialog>
  );
}
