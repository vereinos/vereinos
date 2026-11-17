import { useRef, useState, type FormEvent } from 'react';
import { useTranslation } from 'react-i18next';
import { KeyRound } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { Dialog } from './dialog';
import { TextField } from './text-field';

/**
 * Asks for an optional name and creates a passkey. onAdd reports errors
 * through report and resolves true when the passkey was added. As an
 * assistant (the offer after a guest link) it has its own title and text
 * and "Later" and "Not now" (choices) instead of "Cancel".
 */
export function AddPasskeyDialog({
  open,
  onClose,
  onAdd,
  title,
  intro,
  choices,
}: {
  open: boolean;
  onClose: () => void;
  onAdd: (name: string, signal: AbortSignal, report: (msg: string) => void) => Promise<boolean>;
  title?: string;
  intro?: string;
  choices?: { onLater: () => void; onNotNow: () => void };
}) {
  const { t } = useTranslation();
  const [name, setName] = useState('');
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const prompt = useRef<AbortController | null>(null);

  function reset() {
    prompt.current?.abort();
    setName('');
    setError('');
  }

  function close() {
    reset();
    onClose();
  }

  async function submit(e: FormEvent) {
    e.preventDefault();
    if (busy) return;
    const controller = new AbortController();
    prompt.current = controller;
    setBusy(true);
    try {
      // Closing the dialog aborts the prompt; that needs no message.
      const report = (msg: string) => !controller.signal.aborted && setError(msg);
      if (await onAdd(name.trim(), controller.signal, report)) setName('');
    } finally {
      prompt.current = null;
      setBusy(false);
    }
  }

  return (
    <Dialog open={open} title={title ?? t('auth.security.passkeys.addTitle')} onClose={close}>
      <form noValidate onSubmit={(e) => void submit(e)} className="flex flex-col gap-4">
        <p className="text-body-medium">{intro ?? t('auth.security.passkeys.addIntro')}</p>
        <TextField
          label={t('auth.security.passkeys.nameLabel')}
          hint={t('auth.security.passkeys.nameHint')}
          name="name"
          maxLength={64}
          value={name}
          onChange={(e) => setName(e.target.value)}
        />
        <div aria-live="assertive" aria-atomic="true" className="text-body-medium text-error empty:hidden">
          {error}
        </div>
        <p aria-live="polite" aria-atomic="true" className="text-body-medium text-on-surface-variant empty:hidden">
          {busy ? t('auth.followDevice') : ''}
        </p>
        <div className="flex flex-wrap justify-end gap-2">
          {choices ? (
            <>
              <Button
                type="button"
                variant="ghost"
                onClick={() => {
                  reset();
                  choices.onNotNow();
                }}
              >
                {t('guests.passkey.notNow')}
              </Button>
              <Button
                type="button"
                variant="ghost"
                onClick={() => {
                  reset();
                  choices.onLater();
                }}
              >
                {t('guests.passkey.later')}
              </Button>
            </>
          ) : (
            <Button type="button" variant="ghost" onClick={close}>
              {t('auth.cancel')}
            </Button>
          )}
          <Button type="submit" aria-disabled={busy || undefined}>
            <KeyRound aria-hidden="true" />
            {t('auth.security.passkeys.create')}
          </Button>
        </div>
      </form>
    </Dialog>
  );
}
