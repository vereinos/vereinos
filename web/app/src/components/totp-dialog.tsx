import { useId, useRef, useState, type FormEvent } from 'react';
import { useTranslation } from 'react-i18next';
import { Copy } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { errorKind, finishTOTP, type TOTPSetup } from '@/lib/auth';
import { Checking } from './checking';
import { Dialog } from './dialog';
import { QRCode } from './qr-code';
import { TextField } from './text-field';

/** The secret in groups of four, easier to type into an app. */
export function groupSecret(secret: string): string {
  return secret.match(/.{1,4}/g)?.join(' ') ?? secret;
}

/**
 * Sets up an authenticator app in two steps: scan the QR code (or type the
 * secret), then enter a code to show that it works. Only then the core
 * stores the secret. Cancel is possible at every step.
 */
export function TOTPDialog({
  setup,
  onClose,
  onDone,
}: {
  /** null while closed */
  setup: TOTPSetup | null;
  onClose: () => void;
  onDone: () => void;
}) {
  const { t } = useTranslation();
  const [step, setStep] = useState<1 | 2>(1);
  const [code, setCode] = useState('');
  const [error, setError] = useState('');
  const [copied, setCopied] = useState('');
  const [busy, setBusy] = useState(false);
  // busy reaches the handler only after a render; a quick double click
  // must not send the code twice in between.
  const inFlight = useRef(false);
  const secretId = useId();
  const next = useRef<HTMLButtonElement>(null);

  function close() {
    setStep(1);
    setCode('');
    setError('');
    setCopied('');
    onClose();
  }

  async function copy() {
    if (!setup) return;
    try {
      await navigator.clipboard.writeText(setup.secret);
      setCopied(t('auth.security.totp.copied'));
    } catch {
      setCopied(t('auth.security.totp.copyFailed'));
    }
  }

  async function submit(e: FormEvent) {
    e.preventDefault();
    if (!setup || inFlight.current) return;
    if (!code.trim()) {
      setError(t('auth.security.totp.codeRequired'));
      return;
    }
    inFlight.current = true;
    setBusy(true);
    setError('');
    try {
      await finishTOTP(setup.ceremony, code);
      setStep(1);
      setCode('');
      onDone();
    } catch (err) {
      const kind = errorKind(err);
      if (kind === 'codeInvalid') setError(t('auth.security.totp.codeWrong'));
      // During setup no passkey helps, and the setup expires while waiting.
      else if (kind === 'codeLocked') setError(t('auth.security.totp.codeLocked'));
      else setError(t(`auth.error.${kind}`));
    } finally {
      inFlight.current = false;
      setBusy(false);
    }
  }

  return (
    <Dialog open={setup !== null} title={t('auth.security.totp.title')} onClose={close}>
      {setup && step === 1 && (
        <>
          <p className="text-body-medium">{t('auth.security.totp.scan')}</p>
          <div className="flex justify-center">
            <QRCode size={setup.qr.size} modules={setup.qr.modules} label={t('auth.security.totp.qrLabel')} />
          </div>
          <details className="rounded-medium bg-surface-container p-3">
            <summary className="min-h-12 cursor-pointer content-center rounded-small px-1 text-label-large text-primary focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-ring">
              {t('auth.security.totp.cannotScan')}
            </summary>
            <div className="mt-2 flex flex-col gap-2">
              <p id={secretId} className="text-body-medium text-on-surface-variant">
                {t('auth.security.totp.secretHint')}
              </p>
              <p aria-describedby={secretId} className="font-mono text-title-medium break-all select-all" translate="no">
                {groupSecret(setup.secret)}
              </p>
              <Button variant="outline" className="self-start" onClick={() => void copy()}>
                <Copy aria-hidden="true" />
                {t('auth.security.totp.copy')}
              </Button>
              <p aria-live="polite" className="text-body-small text-on-surface-variant empty:hidden">
                {copied}
              </p>
            </div>
          </details>
          <div className="flex flex-wrap justify-end gap-2">
            <Button variant="ghost" onClick={close}>
              {t('auth.cancel')}
            </Button>
            <Button ref={next} onClick={() => setStep(2)}>
              {t('auth.security.totp.next')}
            </Button>
          </div>
        </>
      )}
      {setup && step === 2 && (
        <form noValidate onSubmit={(e) => void submit(e)} className="flex flex-col gap-4">
          <p className="text-body-medium">{t('auth.security.totp.enterCode')}</p>
          <TextField
            label={t('auth.security.totp.codeLabel')}
            name="code"
            inputMode="numeric"
            autoComplete="one-time-code"
            maxLength={8}
            // The step's only field; the button that led here is gone.
            autoFocus
            error={error || undefined}
            value={code}
            onChange={(e) => setCode(e.target.value)}
          />
          <div aria-live="assertive" aria-atomic="true" className="sr-only">
            {error}
          </div>
          <div aria-live="polite" className="sr-only">
            {busy && t('auth.security.checking')}
          </div>
          <div className="flex flex-wrap justify-end gap-2">
            <Button
              type="button"
              variant="ghost"
              onClick={() => {
                setStep(1);
                setError('');
                requestAnimationFrame(() => next.current?.focus());
              }}
            >
              {t('auth.security.totp.back')}
            </Button>
            <Button type="button" variant="ghost" onClick={close}>
              {t('auth.cancel')}
            </Button>
            {/* aria-disabled instead of disabled: the button keeps the focus while checking. */}
            <Button type="submit" aria-disabled={busy || undefined}>
              {busy ? <Checking /> : t('auth.security.totp.confirm')}
            </Button>
          </div>
        </form>
      )}
    </Dialog>
  );
}
