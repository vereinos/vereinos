import { useCallback, useRef, useState, type FormEvent, type ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { KeyRound } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { confirmWithCode, confirmWithPasskey, errorKind, needsReauth } from '@/lib/auth';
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
 * rendered by the caller.
 */
export function useReauth(totp: boolean): {
  withReauth: <T>(action: () => Promise<T>) => Promise<T>;
  dialog: ReactNode;
} {
  const [pending, setPending] = useState<Pending | null>(null);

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
  return { withReauth, dialog };
}

function ReauthDialog({
  open,
  totp,
  onConfirmed,
  onCancel,
}: {
  open: boolean;
  totp: boolean;
  onConfirmed: () => void;
  onCancel: () => void;
}) {
  const { t } = useTranslation();
  const [code, setCode] = useState('');
  const [message, setMessage] = useState('');
  const [busy, setBusy] = useState(false);
  const prompt = useRef<AbortController | null>(null);

  function close(confirmed: boolean) {
    prompt.current?.abort();
    setCode('');
    setMessage('');
    if (confirmed) onConfirmed();
    else onCancel();
  }

  async function run(confirm: (signal: AbortSignal) => Promise<void>) {
    if (busy) return;
    const controller = new AbortController();
    prompt.current = controller;
    setBusy(true);
    setMessage('');
    try {
      await confirm(controller.signal);
      close(true);
    } catch (err) {
      // Closing the dialog aborts the prompt; that needs no message.
      if (!controller.signal.aborted) setMessage(t(`auth.error.${errorKind(err)}`));
    } finally {
      if (prompt.current === controller) prompt.current = null;
      setBusy(false);
    }
  }

  function submitCode(e: FormEvent) {
    e.preventDefault();
    if (!code.trim()) {
      setMessage(t('auth.security.reauth.codeRequired'));
      return;
    }
    void run(() => confirmWithCode(code));
  }

  return (
    <Dialog open={open} title={t('auth.security.reauth.title')} onClose={() => close(false)}>
      <p className="text-body-medium">{t(totp ? 'auth.security.reauth.introTotp' : 'auth.security.reauth.intro')}</p>
      <p className="text-body-medium text-on-surface-variant">{t('auth.security.reauth.validity')}</p>
      <Button
        className="self-start"
        aria-disabled={busy || undefined}
        onClick={() => void run((signal) => confirmWithPasskey(signal))}
      >
        <KeyRound aria-hidden="true" />
        {t('auth.security.reauth.passkey')}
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
          <Button type="submit" variant="outline" className="self-start" aria-disabled={busy || undefined}>
            {t('auth.security.reauth.confirmCode')}
          </Button>
        </form>
      )}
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
